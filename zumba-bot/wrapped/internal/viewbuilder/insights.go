package viewbuilder

// insights.go: vier Auswertungen mit eigener Slide – der Serien-Zeitstrahl,
// der Kassensturz (Strafen + Nachzahlung), „Wer zieht wen mit“ und die
// Unzertrennlichen. Wie social.go leitet alles nur aus EvalData ab, damit
// Mock- und DB-Pfad dieselbe Rechnung haben.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/michael/zumba-shared/beitrag"

	"github.com/michael/stammtisch-wrapped/pkg/models"
	"github.com/michael/stammtisch-wrapped/web/templates/years/2026/viewmodels"
)

var monatKurz = [...]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"}

// buildTimeline legt je Mitglied die längste Anwesenheits- und Absage-Serie
// auf eine gemeinsame Jahresachse (erster bis letzter ausgewerteter
// Donnerstag). Sortiert nach der längsten Anwesenheits-Serie.
func buildTimeline(users []models.UserStats, thursdays []models.ThursdayStat) viewmodels.TimelineView {
	var tv viewmodels.TimelineView
	if len(thursdays) == 0 {
		return tv
	}
	first, last := thursdays[0].Date, thursdays[0].Date
	for _, t := range thursdays {
		if t.Date.Before(first) {
			first = t.Date
		}
		if t.Date.After(last) {
			last = t.Date
		}
	}
	span := last.Sub(first).Hours() / 24
	if span <= 0 {
		span = 1
	}
	pos := func(t time.Time) float64 {
		p := t.Sub(first).Hours() / 24 / span * 100
		return math.Max(0, math.Min(100, p))
	}
	// Eine Woche als Mindestbreite, damit auch eine 1er-Serie sichtbar ist.
	woche := math.Max(7/span*100, 1.2)
	run := func(n int, von, bis time.Time) viewmodels.TimelineRun {
		if n <= 0 || von.IsZero() {
			return viewmodels.TimelineRun{}
		}
		left := pos(von)
		w := math.Max(pos(bis)-left+woche, woche)
		if left+w > 100 {
			w = 100 - left
		}
		return viewmodels.TimelineRun{Len: n, Left: round1(left), Width: round1(w), Range: formatDateRange(von, bis)}
	}

	for m := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, first.Location()); !m.After(last); m = m.AddDate(0, 1, 0) {
		left := pos(m)
		if m.Before(first) {
			left = 0
		}
		tv.Months = append(tv.Months, viewmodels.TimelineMonth{Label: monatKurz[m.Month()-1], Left: round1(left)})
	}

	sorted := make([]models.UserStats, 0, len(users))
	for _, u := range users {
		if u.MaxAttendanceStreak > 0 || u.MaxCancellationStreak > 0 {
			sorted = append(sorted, u)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].MaxAttendanceStreak != sorted[j].MaxAttendanceStreak {
			return sorted[i].MaxAttendanceStreak > sorted[j].MaxAttendanceStreak
		}
		return sorted[i].Name < sorted[j].Name
	})
	for i, u := range sorted {
		tv.Rows = append(tv.Rows, viewmodels.TimelineRow{
			Name: u.Name, Emoji: u.Emoji,
			Da:         run(u.MaxAttendanceStreak, u.MaxAttendanceStreakStart, u.MaxAttendanceStreakEnd),
			Weg:        run(u.MaxCancellationStreak, u.MaxCancellationStreakStart, u.MaxCancellationStreakEnd),
			DelayClass: fmt.Sprintf("delay-%d", min(i*80+300, 3000)),
		})
	}
	return tv
}

// buildKassensturz zählt Strafen und Nachzahlung (shared/beitrag) zusammen –
// gesamt und je Mitglied (Top 5 nach Gesamtbetrag).
func buildKassensturz(strafen models.StrafenStats, users []models.UserStats) viewmodels.KassensturzView {
	kv := viewmodels.KassensturzView{Strafen: strafen.TotalSum, Beitrag: beitrag.ProStammtisch}
	strafeVon := make(map[string]int, len(strafen.UserTotals))
	for _, ut := range strafen.UserTotals {
		strafeVon[ut.UserName] = ut.Total
	}
	var liste []viewmodels.KassenEintrag
	for _, u := range users {
		nach := beitrag.Nachzahlung(u.AttendanceCount, u.CancellationCount)
		kv.Nachzahlung += nach
		if g := strafeVon[u.Name] + nach; g > 0 {
			liste = append(liste, viewmodels.KassenEintrag{Name: u.Name, Emoji: u.Emoji, Strafen: strafeVon[u.Name], Nachzahlung: nach, Gesamt: g})
		}
	}
	kv.Gesamt = kv.Strafen + kv.Nachzahlung
	kv.Mass = kv.Gesamt / euroPerMass
	if kv.Gesamt > 0 {
		kv.StrafenPct = round1(float64(kv.Strafen) / float64(kv.Gesamt) * 100)
	}
	sort.SliceStable(liste, func(i, j int) bool { return liste[i].Gesamt > liste[j].Gesamt })
	if len(liste) > 5 {
		liste = liste[:5]
	}
	for i := range liste {
		top := float64(liste[0].Gesamt)
		liste[i].StrafenW = round1(float64(liste[i].Strafen) / top * 100)
		liste[i].NachW = round1(float64(liste[i].Nachzahlung) / top * 100)
		liste[i].DelayClass = fmt.Sprintf("delay-%d", i*150+700)
	}
	kv.Top = liste
	return kv
}

// zugkraftMin: so oft muss jemand da UND weg gewesen sein, damit der
// Vergleich etwas aussagt.
const zugkraftMin = 3

// buildZugkraft vergleicht je Mitglied, wie viele andere im Schnitt am Tisch
// saßen, wenn es da war, mit den Donnerstagen, an denen es fehlte. Gezählt
// werden nur Donnerstage ab seinem Eintritt.
func buildZugkraft(p presenceData, thursdays []models.ThursdayStat) viewmodels.ZugkraftView {
	var zv viewmodels.ZugkraftView
	attendees := make(map[string]int, len(thursdays))
	for _, t := range thursdays {
		attendees[t.Date.Format("2006-01-02")] = t.Attendees
	}
	type zug struct {
		name          string
		mit, ohne, dl float64
	}
	var zuege []zug
	for _, n := range p.names {
		var sumMit, sumOhne float64
		var nMit, nOhne int
		for _, d := range p.thursdays {
			if d < p.since[n] {
				continue
			}
			if p.absent[n][d] {
				sumOhne += float64(attendees[d])
				nOhne++
			} else {
				sumMit += float64(attendees[d] - 1) // ohne ihn selbst
				nMit++
			}
		}
		if nMit < zugkraftMin || nOhne < zugkraftMin {
			continue
		}
		mit, ohne := sumMit/float64(nMit), sumOhne/float64(nOhne)
		zuege = append(zuege, zug{n, mit, ohne, mit - ohne})
	}
	if len(zuege) == 0 {
		return zv
	}
	sort.SliceStable(zuege, func(i, j int) bool { return zuege[i].dl > zuege[j].dl })
	// Der Balken zeigt den Abstand zum Schnitt aller: in Ferienwochen fehlen
	// viele gemeinsam, deshalb ist das rohe Delta fast immer positiv – wer
	// überdurchschnittlich mitzieht, sagt erst der Vergleich.
	schnitt := 0.0
	for _, z := range zuege {
		schnitt += z.dl
	}
	schnitt /= float64(len(zuege))
	maxAbs := 0.0
	for _, z := range zuege {
		maxAbs = math.Max(maxAbs, math.Abs(z.dl-schnitt))
	}
	if maxAbs == 0 {
		maxAbs = 1
	}
	zv.Schnitt = vorzeichen(schnitt)
	for i, z := range zuege {
		zv.Rows = append(zv.Rows, viewmodels.ZugkraftRow{
			Name: z.name, Emoji: p.emoji[z.name],
			Mit: dezimal(z.mit), Ohne: dezimal(z.ohne), Delta: vorzeichen(z.dl),
			Positiv:    z.dl >= schnitt,
			BarW:       round1(math.Abs(z.dl-schnitt) / maxAbs * 100),
			DelayClass: fmt.Sprintf("delay-%d", min(i*80+400, 3000)),
		})
	}
	if top := zuege[0]; top.dl > 0 {
		zv.Headline = fmt.Sprintf("Kommt %s, kommen %s mehr.", top.name, strings.TrimPrefix(dezimal(top.dl), "+"))
	}
	return zv
}

// buildUnzertrennliche sind die fünf Paare, die am häufigsten gemeinsam am
// Tisch saßen – dazu der Anteil an den Donnerstagen, an denen beide schon
// dabei sein konnten.
func buildUnzertrennliche(p presenceData) []viewmodels.DuoRow {
	type paar struct {
		a, b            string
		zusammen, beide int
	}
	var paare []paar
	for i := 0; i < len(p.names); i++ {
		for j := i + 1; j < len(p.names); j++ {
			a, b := p.names[i], p.names[j]
			ab := max(p.since[a], p.since[b])
			pr := paar{a: a, b: b}
			for _, d := range p.thursdays {
				if d < ab {
					continue
				}
				pr.beide++
				if !p.absent[a][d] && !p.absent[b][d] {
					pr.zusammen++
				}
			}
			if pr.zusammen > 0 {
				paare = append(paare, pr)
			}
		}
	}
	sort.SliceStable(paare, func(i, j int) bool {
		if paare[i].zusammen != paare[j].zusammen {
			return paare[i].zusammen > paare[j].zusammen
		}
		return paare[i].a+paare[i].b < paare[j].a+paare[j].b
	})
	if len(paare) > 5 {
		paare = paare[:5]
	}
	out := make([]viewmodels.DuoRow, 0, len(paare))
	for i, pr := range paare {
		out = append(out, viewmodels.DuoRow{
			A: pr.a, B: pr.b, EmojiA: p.emoji[pr.a], EmojiB: p.emoji[pr.b],
			Zusammen:   pr.zusammen,
			Quote:      int(math.Round(float64(pr.zusammen) / float64(max(pr.beide, 1)) * 100)),
			BarW:       round1(float64(pr.zusammen) / float64(paare[0].zusammen) * 100),
			DelayClass: fmt.Sprintf("delay-%d", i*150+400),
		})
	}
	return out
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// dezimal: eine Nachkommastelle, deutsches Komma ("7,1").
func dezimal(f float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", f), ".", ",", 1)
}

// vorzeichen: "+1,8" / "−0,4" (echtes Minus).
func vorzeichen(f float64) string {
	if f < 0 {
		return "−" + dezimal(-f)
	}
	return "+" + dezimal(f)
}
