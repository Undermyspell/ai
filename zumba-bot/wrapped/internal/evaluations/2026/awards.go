package eval2026

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/michael/stammtisch-wrapped/pkg/models"
)

// calculateAwards determines award winners based on user stats
func (e *Evaluator) calculateAwards(userStats []models.UserStats, strafen models.StrafenStats) []models.Award {
	return CalculateAwards(userStats, e.rawData.Thursdays, strafen)
}

// CalculateAwards vergibt Ehren- und Schmähpreise. Reine Funktion über die
// User-Statistiken, damit Mock und echte Auswertung dieselben Regeln nutzen.
// Gleichstand teilt sich den Award – wie bei den Plätzen (1-2-2-4).
func CalculateAwards(users []models.UserStats, thursdays []time.Time, strafen models.StrafenStats) []models.Award {
	if len(users) == 0 {
		return nil
	}
	sorted := make([]time.Time, len(thursdays))
	copy(sorted, thursdays)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })

	var awards []models.Award
	add := func(a models.Award, winners []models.UserStats, value int) {
		if len(winners) == 0 {
			return
		}
		a.Winners, a.Value = winners, value
		awards = append(awards, a)
	}

	// ── Ehrenpreise ──
	var kings []models.UserStats
	for _, u := range users {
		if u.Rank == 1 {
			kings = append(kings, u)
		}
	}
	if len(kings) > 0 {
		add(models.Award{ID: "koenig", Emoji: "👑", Title: "Stammtisch-König", Subtitle: "Höchste Anwesenheitsquote", Tone: "amber"},
			kings, kings[0].AttendanceRate)
	}

	w, v := best(users, 1, func(u models.UserStats) (int, bool) { return u.MaxAttendanceStreak, true })
	add(models.Award{ID: "streak", Emoji: "🔥", Title: "Streak-Meister", Subtitle: "Längste Anwesenheitsserie", Tone: "red"}, w, v)

	// Phantom vorab: wer den Schmähpreis für die längste Absage-Serie
	// bekommt, ist für dieselbe Serie nicht auch noch das Comeback.
	phantoms, phantomLen := best(users, 3, func(u models.UserStats) (int, bool) { return u.MaxCancellationStreak, true })
	isPhantom := make(map[int]bool, len(phantoms))
	for _, u := range phantoms {
		isPhantom[u.ID] = true
	}

	if len(sorted) > 0 {
		last := sorted[len(sorted)-1]
		w, v = best(users, 3, func(u models.UserStats) (int, bool) {
			returned := !u.MaxCancellationStreakEnd.IsZero() && u.MaxCancellationStreakEnd.Before(last)
			return u.MaxCancellationStreak, returned && !isPhantom[u.ID]
		})
		add(models.Award{ID: "comeback", Emoji: "🦅", Title: "Comeback des Jahres", Subtitle: "Lange weg – und wieder da", Tone: "green"}, w, v)
	}

	deltas := halfYearDeltas(users, sorted)
	w, v = best(users, 10, func(u models.UserStats) (int, bool) { d, ok := deltas[u.ID]; return d, ok })
	add(models.Award{ID: "rising", Emoji: "🌟", Title: "Rising Star", Subtitle: "Beste Entwicklung im Jahresverlauf", Tone: "cyan"}, w, v)

	perfekt := perfekteMonate(users, sorted)
	w, v = best(users, perfektMinMonate, func(u models.UserStats) (int, bool) { return perfekt[u.ID], true })
	add(models.Award{ID: "perfekt", Emoji: "💯", Title: "Der Perfektionist", Subtitle: "Die meisten Monate ohne eine Absage", Tone: "green"}, w, v)

	winter := winterQuoten(users, sorted)
	w, v = best(users, winterMinQuote, func(u models.UserStats) (int, bool) { q, ok := winter[u.ID]; return q, ok })
	add(models.Award{ID: "winter", Emoji: "❄️", Title: "Der Wintersoldat", Subtitle: "Beste Quote von Dezember bis Februar", Tone: "cyan"}, w, v)

	// ── Schmähpreise ──
	add(models.Award{ID: "phantom", Emoji: "👻", Title: "Phantom des Jahres", Subtitle: "Längste Absage-Serie", Tone: "neutral", Shame: true},
		phantoms, phantomLen)

	w, v = strafenChamps(users, strafen)
	add(models.Award{ID: "strafen", Emoji: "💸", Title: "Strafen-Champ", Subtitle: "Bester Kunde der Kasse", Tone: "red", Shame: true}, w, v)

	w, v = best(users, 10, func(u models.UserStats) (int, bool) { d, ok := deltas[u.ID]; return -d, ok })
	add(models.Award{ID: "absturz", Emoji: "📉", Title: "Absturz des Jahres", Subtitle: "Größter Einbruch im zweiten Halbjahr", Tone: "amber", Shame: true}, w, v)

	runs := absenceRuns(users, sorted)
	w, v = best(users, 3, func(u models.UserStats) (int, bool) { return runs[u.ID], true })
	add(models.Award{ID: "wackel", Emoji: "🎢", Title: "Der Unberechenbare", Subtitle: "Am öftesten zwischendurch weg", Tone: "blue", Shame: true}, w, v)

	spielverderber := einzigeLuecke(users, sorted)
	w, v = best(users, 1, func(u models.UserStats) (int, bool) { return spielverderber[u.ID], true })
	add(models.Award{ID: "spielverderber", Emoji: "🧨", Title: "Der Spielverderber", Subtitle: "Fehlte, als sonst alle da waren", Tone: "red", Shame: true}, w, v)

	endspurt := endspurtFehltage(users, sorted)
	w, v = best(users, endspurtMinWeg, func(u models.UserStats) (int, bool) { n, ok := endspurt[u.ID]; return n, ok })
	add(models.Award{ID: "endspurt", Emoji: "🏁", Title: "Der Endspurt-Verweigerer", Subtitle: fmt.Sprintf("Die schwächsten letzten %d Donnerstage", EndspurtTage), Tone: "neutral", Shame: true}, w, v)

	fomo := fomoFehltage(users, sorted)
	w, v = best(users, fomoMinWeg, func(u models.UserStats) (int, bool) { return fomo[u.ID], true })
	add(models.Award{ID: "fomo", Emoji: "🍾", Title: "Der FOMO-Kandidat", Subtitle: "Verpasst ausgerechnet die besten Abende", Tone: "amber", Shame: true}, w, v)

	return awards
}

// FOMO: die FomoAbende vollsten Donnerstage des Jahres (bei Gleichstand an
// der Grenze zählt das frühere Datum, damit es immer genau so viele sind).
// Den Preis gibt es ab fomoMinWeg verpassten.
const (
	FomoAbende = 10
	fomoMinWeg = 3
)

// fomoFehltage zählt je User, wie viele der vollsten Abende er verpasst hat
// (nur Abende ab seinem Eintritt).
func fomoFehltage(users []models.UserStats, thursdays []time.Time) map[int]int {
	weg := make(map[int]map[string]bool, len(users))
	for _, u := range users {
		weg[u.ID] = absentDays(u)
	}
	type abend struct {
		t  time.Time
		da int
	}
	abende := make([]abend, 0, len(thursdays))
	for _, t := range thursdays {
		a := abend{t: t}
		for _, u := range users {
			if !t.Before(u.Since) && !weg[u.ID][t.Format(time.DateOnly)] {
				a.da++
			}
		}
		abende = append(abende, a)
	}
	sort.SliceStable(abende, func(i, j int) bool {
		if abende[i].da != abende[j].da {
			return abende[i].da > abende[j].da
		}
		return abende[i].t.Before(abende[j].t)
	})
	if len(abende) > FomoAbende {
		abende = abende[:FomoAbende]
	}
	out := make(map[int]int, len(users))
	for _, a := range abende {
		for _, u := range users {
			if !a.t.Before(u.Since) && weg[u.ID][a.t.Format(time.DateOnly)] {
				out[u.ID]++
			}
		}
	}
	return out
}

// einzigeLuecke zählt je User die Donnerstage, an denen von allen, die schon
// dabei waren (ab Eintritt), genau er fehlte – ohne ihn wäre volle Hütte
// gewesen.
func einzigeLuecke(users []models.UserStats, thursdays []time.Time) map[int]int {
	weg := make(map[int]map[string]bool, len(users))
	for _, u := range users {
		weg[u.ID] = absentDays(u)
	}
	out := make(map[int]int, len(users))
	for _, t := range thursdays {
		tag := t.Format(time.DateOnly)
		aktiv, fehlend := 0, -1
		for _, u := range users {
			if t.Before(u.Since) {
				continue
			}
			aktiv++
			if weg[u.ID][tag] {
				if fehlend != -1 {
					fehlend = -2 // mehr als einer fehlte
				} else {
					fehlend = u.ID
				}
			}
		}
		if aktiv >= 2 && fehlend >= 0 {
			out[fehlend]++
		}
	}
	return out
}

// Endspurt: die letzten EndspurtTage gezählten Donnerstage des Jahres. Im
// Rennen ist, wer an allen schon dabei war; den Preis gibt es ab
// endspurtMinWeg Absagen darin.
const (
	EndspurtTage   = 8
	endspurtMinWeg = 4
)

// endspurtFehltage zählt je User die Absagen im Endspurt.
func endspurtFehltage(users []models.UserStats, thursdays []time.Time) map[int]int {
	out := make(map[int]int, len(users))
	if len(thursdays) < EndspurtTage {
		return out
	}
	letzte := thursdays[len(thursdays)-EndspurtTage:]
	for _, u := range users {
		if letzte[0].Before(u.Since) {
			continue
		}
		weg := absentDays(u)
		n := 0
		for _, t := range letzte {
			if weg[t.Format(time.DateOnly)] {
				n++
			}
		}
		out[u.ID] = n
	}
	return out
}

// best liefert alle User mit dem höchsten Wert (Gleichstand teilt sich den
// Award) und den Wert selbst. Wer ok=false liefert, ist nicht im Rennen;
// unter min gibt es keinen Gewinner.
func best(users []models.UserStats, min int, value func(models.UserStats) (int, bool)) ([]models.UserStats, int) {
	var winners []models.UserStats
	top := min - 1
	for _, u := range users {
		v, ok := value(u)
		if !ok || v < min {
			continue
		}
		switch {
		case v > top:
			top = v
			winners = []models.UserStats{u}
		case v == top:
			winners = append(winners, u)
		}
	}
	return winners, top
}

// Perfektionist: ein Monat zählt, wenn jemand an jedem gezählten Donnerstag
// ab Eintritt da war und es davon mindestens perfektMinTage gab – ein
// angebrochener Monat (Eintritt, laufender Monat) zählt nicht. Den Preis gibt
// es ab perfektMinMonate solchen Monaten.
const (
	perfektMinTage   = 3
	perfektMinMonate = 2
)

// perfekteMonate zählt je User die Kalendermonate ganz ohne Absage.
func perfekteMonate(users []models.UserStats, thursdays []time.Time) map[int]int {
	out := make(map[int]int, len(users))
	for _, u := range users {
		weg := absentDays(u)
		type monat struct {
			tage    int
			gefehlt bool
		}
		monate := make(map[string]*monat)
		for _, t := range thursdays {
			if t.Before(u.Since) {
				continue
			}
			m := monate[t.Format("2006-01")]
			if m == nil {
				m = &monat{}
				monate[t.Format("2006-01")] = m
			}
			m.tage++
			if weg[t.Format(time.DateOnly)] {
				m.gefehlt = true
			}
		}
		for _, m := range monate {
			if m.tage >= perfektMinTage && !m.gefehlt {
				out[u.ID]++
			}
		}
	}
	return out
}

// Wintersoldat: Quote über die Donnerstage von Dezember bis Februar ab
// Eintritt; mindestens winterMinTage davon, den Preis gibt es ab
// winterMinQuote Prozent.
const (
	winterMinTage  = 6
	winterMinQuote = 50
)

func istWinter(t time.Time) bool {
	m := t.Month()
	return m == time.December || m == time.January || m == time.February
}

// winterQuoten liefert je User die Winter-Quote in Prozent (nur wer genug
// Winter-Donnerstage hatte).
func winterQuoten(users []models.UserStats, thursdays []time.Time) map[int]int {
	out := make(map[int]int, len(users))
	for _, u := range users {
		weg := absentDays(u)
		var tage, da int
		for _, t := range thursdays {
			if !istWinter(t) || t.Before(u.Since) {
				continue
			}
			tage++
			if !weg[t.Format(time.DateOnly)] {
				da++
			}
		}
		if tage >= winterMinTage {
			out[u.ID] = int(math.Round(float64(da) / float64(tage) * 100))
		}
	}
	return out
}

// absentDays: die Absage-Tage eines Users als ISO-Datum.
func absentDays(u models.UserStats) map[string]bool {
	weg := make(map[string]bool, len(u.Cancellations))
	for _, c := range u.Cancellations {
		weg[c.Date.Format(time.DateOnly)] = true
	}
	return weg
}

// minHalfThursdays ist die Mindestzahl gezählter Donnerstage je Halbjahr –
// darunter ist eine Quote zu wackelig für einen Vergleich.
const minHalfThursdays = 4

// halfYearDeltas liefert je User die Änderung der Quote vom ersten zum
// zweiten Halbjahr in Prozentpunkten. Gezählt werden nur Donnerstage ab dem
// Eintritt – sonst sähe ein Späteinsteiger im ersten Halbjahr wie 100 % aus.
func halfYearDeltas(users []models.UserStats, thursdays []time.Time) map[int]int {
	if len(thursdays) < 2*minHalfThursdays {
		return nil
	}
	half := len(thursdays) / 2
	deltas := make(map[int]int, len(users))
	for _, u := range users {
		absent := make(map[string]bool, len(u.Cancellations))
		for _, c := range u.Cancellations {
			absent[c.Date.Format(time.DateOnly)] = true
		}
		var n, miss [2]int
		for i, t := range thursdays {
			if t.Before(u.Since) {
				continue
			}
			h := 0
			if i >= half {
				h = 1
			}
			n[h]++
			if absent[t.Format(time.DateOnly)] {
				miss[h]++
			}
		}
		if n[0] < minHalfThursdays || n[1] < minHalfThursdays {
			continue
		}
		rate := func(h int) int { return (n[h] - miss[h]) * 100 / n[h] }
		deltas[u.ID] = rate(1) - rate(0)
	}
	return deltas
}

// absenceRuns zählt je User, wie oft er abgetaucht ist: zusammenhängende
// Absage-Blöcke über die gezählten Donnerstage.
func absenceRuns(users []models.UserStats, thursdays []time.Time) map[int]int {
	index := make(map[string]int, len(thursdays))
	for i, t := range thursdays {
		index[t.Format(time.DateOnly)] = i
	}
	runs := make(map[int]int, len(users))
	for _, u := range users {
		absent := make(map[int]bool, len(u.Cancellations))
		for _, c := range u.Cancellations {
			if i, ok := index[c.Date.Format(time.DateOnly)]; ok {
				absent[i] = true
			}
		}
		for i := range absent {
			if !absent[i-1] {
				runs[u.ID]++
			}
		}
	}
	return runs
}

// strafenChamps liefert die User mit der höchsten Strafensumme (in Euro).
// Die Strafen kennen nur den Namen – darüber kommt der User dazu.
func strafenChamps(users []models.UserStats, strafen models.StrafenStats) ([]models.UserStats, int) {
	byName := make(map[string]models.UserStats, len(users))
	for _, u := range users {
		byName[u.Name] = u
	}
	var winners []models.UserStats
	top := 0
	for _, t := range strafen.UserTotals {
		if t.Total <= 0 || t.Total < top {
			continue
		}
		u, ok := byName[t.UserName]
		if !ok {
			u = models.UserStats{User: models.User{Name: t.UserName}}
		}
		if t.Total > top {
			top = t.Total
			winners = nil
		}
		winners = append(winners, u)
	}
	return winners, top
}
