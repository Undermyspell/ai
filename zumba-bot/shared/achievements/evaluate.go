package achievements

import (
	"fmt"
	"slices"
	"time"

	"github.com/michael/zumba-shared/domain"
)

// Input sind die Daten eines Mitglieds in einem Stammtischjahr.
type Input struct {
	Season domain.Season
	// AsOf ist der Stichtag (heute); er wird auf das Jahr begrenzt. Liegt er
	// am oder nach dem Jahresende, ist das Jahr abgeschlossen und die
	// YearEnd-Abzeichen werden vergeben.
	AsOf time.Time
	// Thursdays sind die gezählten Donnerstage des Jahres (ohne Sperrtage),
	// unabhängig vom Einstieg des Mitglieds; Reihenfolge egal. Nach AsOf
	// liegende werden ignoriert.
	Thursdays []time.Time
	// Start ist der effektive Einstieg (domain.Season.ClampStart).
	Start time.Time
	// Absences sind die Absagen des Mitglieds (Sperrtage und Nicht-
	// Donnerstage stören nicht, sie werden ignoriert).
	Absences []time.Time
	// Rank ist der Platz in der Rangliste des Jahres (Wettkampf-Rangfolge,
	// 0 = unbekannt). Zählt nur am Jahresende.
	Rank int
	// Penalties ist die Zahl der Strafen des Mitglieds in diesem Jahr (ohne
	// gelöschte).
	Penalties int

	// UserID ordnet das Mitglied der Gruppenlage zu.
	UserID string
	// Excluded sind die Sperrtage (für „Nach der Pause“).
	Excluded []time.Time
	// Group ist die Lage der ganzen Runde (EvaluateYear füllt sie). nil: die
	// Gruppen-Abzeichen bleiben offen.
	Group *Group
	// Prev ist der Endstand im Vorjahr (nil = kein Vorjahr oder nicht dabei).
	Prev *Standing
	// EarlierPresent zählt die Anwesenheiten aller früheren Jahre.
	EarlierPresent int
	// AbsenceTimes: Zeitpunkt jeder Absage (Ortszeit) – für den
	// Frühaufsteher. ChangedMind: Tage, an denen erst ab- und dann zugesagt
	// wurde – für „Doch dabei!“. Beide erst ab 2026 erfasst.
	AbsenceTimes []time.Time
	ChangedMind  []time.Time
}

// Result ist ein bewertetes Abzeichen.
type Result struct {
	Def
	Earned bool
	// EarnedOn ist der Donnerstag, an dem die Bedingung erfüllt war; null bei
	// YearEnd-Abzeichen (die gelten ab dem Jahresende).
	EarnedOn time.Time
	// OnTrack: YearEnd-Abzeichen, dessen Bedingung zum Stichtag erfüllt ist
	// (vergeben wird es erst am Jahresende).
	OnTrack bool
	// Current/Target ergeben den Fortschrittsbalken; Progress beschreibt ihn.
	Current, Target int
	Progress        string
}

// Fraction ist der Füllstand des Fortschrittsbalkens (0–1).
func (r Result) Fraction() float64 {
	if r.Earned {
		return 1
	}
	if r.Target <= 0 {
		return 0
	}
	return min(max(float64(r.Current)/float64(r.Target), 0), 1)
}

// facts sind die aufbereiteten Daten eines Mitglieds.
type facts struct {
	in     Input
	asOf   time.Time
	final  bool
	season []time.Time // gezählte Donnerstage des Jahres bis AsOf
	days   []time.Time // davon ab dem Einstieg des Mitglieds
	here   []bool      // here[i]: am days[i] anwesend
}

func iso(t time.Time) string { return t.Format("2006-01-02") }

func newFacts(in Input) facts {
	end := domain.DateOnly(in.Season.End)
	asOf := domain.DateOnly(in.AsOf)
	if asOf.After(end) {
		asOf = end
	}
	f := facts{in: in, asOf: asOf, final: !asOf.Before(end)}
	start := domain.DateOnly(in.Start)
	absent := map[string]bool{}
	for _, a := range in.Absences {
		absent[iso(a)] = true
	}
	seen := map[string]bool{}
	for _, t := range in.Thursdays {
		d := domain.DateOnly(t)
		if d.After(asOf) || d.Before(domain.DateOnly(in.Season.Start)) || seen[iso(d)] {
			continue
		}
		seen[iso(d)] = true
		f.season = append(f.season, d)
	}
	slices.SortFunc(f.season, func(a, b time.Time) int { return a.Compare(b) })
	for _, d := range f.season {
		if d.Before(start) {
			continue
		}
		f.days = append(f.days, d)
		f.here = append(f.here, !absent[iso(d)])
	}
	return f
}

// presentNth: Tag der n-ten Anwesenheit (nil-Zeit, wenn nie erreicht).
func (f facts) presentNth(n int) (int, time.Time) {
	c := 0
	for i, h := range f.here {
		if h {
			c++
			if c == n {
				return c, f.days[i]
			}
		}
	}
	return c, time.Time{}
}

// streak: längste Anwesenheits-Serie und der Tag, an dem sie n erreichte.
func (f facts) streak(n int) (best int, reached time.Time) {
	run := 0
	for i, h := range f.here {
		if !h {
			run = 0
			continue
		}
		run++
		if run > best {
			best = run
		}
		if run == n && reached.IsZero() {
			reached = f.days[i]
		}
	}
	return best, reached
}

func (f facts) presentCount() int {
	c := 0
	for _, h := range f.here {
		if h {
			c++
		}
	}
	return c
}

// quote in Prozent (0, wenn noch kein Donnerstag gezählt hat).
func (f facts) quote() float64 {
	if len(f.days) == 0 {
		return 0
	}
	return float64(f.presentCount()) / float64(len(f.days)) * 100
}

// fullMonths: Kalendermonate (mit mindestens zwei gezählten Donnerstagen),
// die vorbei sind und an deren Donnerstagen das Mitglied immer da war – in
// zeitlicher Reihenfolge, je Monat sein letzter Donnerstag.
func (f facts) fullMonths() []time.Time {
	type month struct {
		last  time.Time
		n     int
		clean bool
	}
	var order []string
	ms := map[string]*month{}
	for i, d := range f.days {
		k := d.Format("2006-01")
		m, ok := ms[k]
		if !ok {
			m = &month{clean: true}
			ms[k] = m
			order = append(order, k)
		}
		m.n++
		m.last = d
		m.clean = m.clean && f.here[i]
	}
	var out []time.Time
	for _, k := range order {
		m := ms[k]
		monthEnd := time.Date(m.last.Year(), m.last.Month()+1, 0, 0, 0, 0, 0, m.last.Location())
		over := f.final || monthEnd.Before(f.asOf)
		if over && m.clean && m.n >= 2 {
			out = append(out, m.last)
		}
	}
	return out
}

// summer: Donnerstage im Juli/August ab dem Einstieg – anwesend, gezählt,
// Tag der n-ten Anwesenheit und ob der Sommer vorbei ist.
func (f facts) summer(n int) (present, total int, nth time.Time, over bool) {
	var lastSummer time.Time
	for i, d := range f.days {
		if d.Month() != time.July && d.Month() != time.August {
			continue
		}
		total++
		lastSummer = d
		if f.here[i] {
			present++
			if present == n {
				nth = d
			}
		}
	}
	over = f.final
	if !lastSummer.IsZero() {
		aug31 := time.Date(lastSummer.Year(), time.August, 31, 0, 0, 0, 0, lastSummer.Location())
		over = over || aug31.Before(f.asOf)
	}
	return present, total, nth, over
}

// quarter ordnet einen Tag dem Quartal des Jahres zu (0–3; ab dem 13. Monat
// eines langen Jahres -1).
func (f facts) quarter(d time.Time) int {
	s := f.in.Season.Start
	months := (d.Year()-s.Year())*12 + int(d.Month()) - int(s.Month())
	q := months / 3
	if q > 3 {
		return -1
	}
	return q
}

// quarterEnd ist der letzte Tag des Quartals q.
func (f facts) quarterEnd(q int) time.Time {
	s := f.in.Season.Start
	return time.Date(s.Year(), s.Month()+time.Month(3*(q+1)), 0, 0, 0, 0, 0, s.Location())
}

// quarters: Anwesenheit je vorbeiem Quartal (Prozent), -1 = noch offen oder
// ohne Donnerstag des Mitglieds.
func (f facts) quarters() [4]float64 {
	var present, total [4]int
	for i, d := range f.days {
		q := f.quarter(d)
		if q < 0 {
			continue
		}
		total[q]++
		if f.here[i] {
			present[q]++
		}
	}
	var out [4]float64
	for q := range 4 {
		over := f.final || f.quarterEnd(q).Before(f.asOf)
		if !over || total[q] == 0 {
			out[q] = -1
			continue
		}
		out[q] = float64(present[q]) / float64(total[q]) * 100
	}
	return out
}

// halves: Quote der ersten und zweiten Jahreshälfte (-1 ohne Donnerstag).
func (f facts) halves() (first, second float64) {
	s, e := domain.DateOnly(f.in.Season.Start), domain.DateOnly(f.in.Season.End)
	mid := s.Add(e.Sub(s) / 2)
	var p, t [2]int
	for i, d := range f.days {
		h := 0
		if d.After(mid) {
			h = 1
		}
		t[h]++
		if f.here[i] {
			p[h]++
		}
	}
	pct := func(h int) float64 {
		if t[h] == 0 {
			return -1
		}
		return float64(p[h]) / float64(t[h]) * 100
	}
	return pct(0), pct(1)
}

// lowestRunningQuote: tiefster Stand der laufenden Quote ab dem 5.
// Donnerstag (100, solange es keine fünf gibt).
func (f facts) lowestRunningQuote() float64 {
	low, c := 100.0, 0
	for i, h := range f.here {
		if h {
			c++
		}
		if i >= 4 {
			low = min(low, float64(c)/float64(i+1)*100)
		}
	}
	return low
}

// comeback: Tag der Rückkehr nach mindestens n Absagen in Folge und die
// längste Absage-Serie.
func (f facts) comeback(n int) (longest int, back time.Time) {
	run := 0
	for i, h := range f.here {
		if !h {
			run++
			longest = max(longest, run)
			continue
		}
		if run >= n && back.IsZero() {
			back = f.days[i]
		}
		run = 0
	}
	return longest, back
}

func pct(v float64) int { return int(v + 0.5) }

// Evaluate bewertet alle Abzeichen des Katalogs.
func Evaluate(in Input) []Result {
	f := newFacts(in)
	out := make([]Result, 0, len(Catalog))
	for _, d := range Catalog {
		r := Result{Def: d}
		f.rate(&r)
		if d.Judged == YearEnd {
			r.Earned = f.final && r.OnTrack
			r.EarnedOn = time.Time{}
		}
		out = append(out, r)
	}
	return out
}

func (f facts) count(r *Result, n int) {
	_, on := f.presentNth(n)
	c := min(f.presentCount(), n)
	if !on.IsZero() {
		r.Earned, r.EarnedOn = true, on
	}
	r.Current, r.Target = c, n
	r.Progress = fmt.Sprintf("%d von %d Donnerstagen", c, n)
}

func (f facts) inARow(r *Result, n int) {
	best, on := f.streak(n)
	r.Current, r.Target = min(best, n), n
	if !on.IsZero() {
		r.Earned, r.EarnedOn = true, on
	}
	if best >= n {
		r.Progress = fmt.Sprintf("beste Serie: %d in Folge", best)
	} else {
		r.Progress = fmt.Sprintf("beste Serie %d von %d in Folge", best, n)
	}
}

func (f facts) quoteAtLeast(r *Result, minPct int) {
	q := f.quote()
	r.Current, r.Target = pct(q), minPct
	r.OnTrack = len(f.days) >= MinThursdaysForQuote && q >= float64(minPct)
	r.Progress = fmt.Sprintf("Quote %d %% (Ziel %d %%)", pct(q), minPct)
	if len(f.days) < MinThursdaysForQuote {
		r.Progress += fmt.Sprintf(" · zählt ab %d Donnerstagen", MinThursdaysForQuote)
	}
}

func (f facts) months(r *Result, n int) {
	ms := f.fullMonths()
	r.Current, r.Target = min(len(ms), n), n
	if len(ms) >= n {
		r.Earned, r.EarnedOn = true, ms[n-1]
	}
	switch {
	case len(ms) >= n && len(ms) == 1:
		r.Progress = "1 Monat ohne Lücke"
	case len(ms) >= n:
		r.Progress = fmt.Sprintf("%d Monate ohne Lücke", len(ms))
	default:
		r.Progress = fmt.Sprintf("%d von %d Monaten ohne Lücke", len(ms), n)
	}
}

func (f facts) rate(r *Result) {
	switch r.ID {
	case "strichliste":
		f.count(r, 20)
	case "vollerDeckel":
		f.count(r, 30)
	case "goldenerDeckel":
		f.count(r, 40)

	case "viererbande":
		f.inARow(r, 4)
	case "stammplatz":
		f.inARow(r, 10)
	case "inventar":
		f.inARow(r, 15)
	case "denkmal":
		f.inARow(r, 20)

	case "sitzfleisch":
		f.quoteAtLeast(r, 40)
	case "halbe":
		f.quoteAtLeast(r, 50)
	case "gutEingeschenkt":
		f.quoteAtLeast(r, 60)
	case "randvoll":
		f.quoteAtLeast(r, 75)
	case "schaumkrone":
		f.quoteAtLeast(r, 85)

	case "vollmond":
		f.months(r, 1)
	case "mondsuechtig":
		f.months(r, 3)
	case "nachtschwaermer":
		f.months(r, 6)

	case "weste":
		r.OnTrack = f.in.Penalties == 0
		r.Target = 1
		if r.OnTrack {
			r.Current = 1
			r.Progress = "bisher ohne Strafe"
		} else {
			r.Progress = fmt.Sprintf("%d Strafe(n) in diesem Jahr", f.in.Penalties)
		}

	case "ozapft", "letzteRunde", "zapfenstreich":
		f.firstLast(r)

	case "totgeglaubte":
		longest, back := f.comeback(5)
		r.Current, r.Target = min(longest, 5), 5
		switch {
		case !back.IsZero():
			r.Earned, r.EarnedOn = true, back
			r.Progress = "zurück am " + back.Format("02.01.")
		case longest >= 5:
			r.Progress = fmt.Sprintf("%d Absagen in Folge – fehlt nur noch die Rückkehr", longest)
		default:
			r.Progress = fmt.Sprintf("längste Absage-Serie %d (zum Glück)", longest)
		}

	case "biergarten":
		present, _, nth, _ := f.summer(6)
		r.Current, r.Target = min(present, 6), 6
		if !nth.IsZero() {
			r.Earned, r.EarnedOn = true, nth
		}
		if present >= 6 {
			r.Progress = fmt.Sprintf("%d Sommer-Donnerstage da", present)
		} else {
			r.Progress = fmt.Sprintf("%d von 6 Sommer-Donnerstagen", present)
		}

	case "sommermaerchen":
		present, total, _, over := f.summer(0)
		r.Current, r.Target = present, max(total, 1)
		if over && total > 0 && present == total {
			last := time.Time{}
			for _, d := range f.days {
				if d.Month() == time.July || d.Month() == time.August {
					last = d
				}
			}
			r.Earned, r.EarnedOn = true, last
		}
		switch {
		case total == 0:
			r.Progress = "Sommer kommt noch"
		case !over:
			r.Progress = fmt.Sprintf("%d von %d Sommer-Donnerstagen bisher", present, total)
		default:
			r.Progress = fmt.Sprintf("%d von %d Sommer-Donnerstagen", present, total)
		}

	case "hochsaison":
		qs := f.quarters()
		best, at := -1.0, -1
		for q, v := range qs {
			if v > best {
				best, at = v, q
			}
		}
		r.Target = 75
		if best >= 0 {
			r.Current = pct(best)
			r.Progress = fmt.Sprintf("bestes Quartal %d %%", pct(best))
		} else {
			r.Progress = "noch kein Quartal vorbei"
		}
		if best >= 75 {
			r.Earned, r.EarnedOn = true, f.lastDayIn(at)
		}

	case "vierJahreszeiten":
		qs := f.quarters()
		ok, done := 0, 0
		for _, v := range qs {
			if v >= 0 {
				done++
				if v >= 50 {
					ok++
				}
			}
		}
		r.Current, r.Target = ok, 4
		r.OnTrack = ok == done && done > 0
		if f.final {
			r.OnTrack = ok == 4
		}
		r.Progress = fmt.Sprintf("%d von 4 Quartalen mit mindestens 50 %%", ok)

	case "zweiteLuft":
		first, second := f.halves()
		r.Target = 20
		if first < 0 || second < 0 {
			r.Progress = "zweite Jahreshälfte läuft noch nicht"
			break
		}
		diff := pct(second) - pct(first)
		r.Current = max(diff, 0)
		r.OnTrack = diff >= 20
		r.Progress = fmt.Sprintf("1. Hälfte %d %%, 2. Hälfte %d %% (%+d Punkte)", pct(first), pct(second), diff)

	case "nieImKeller":
		low := f.lowestRunningQuote()
		r.Current, r.Target = pct(low), 50
		r.OnTrack = len(f.days) >= 5 && low >= 50
		if len(f.days) < 5 {
			r.Progress = "zählt ab dem 5. Donnerstag"
		} else {
			r.Progress = fmt.Sprintf("tiefster Stand %d %%", pct(low))
		}

	default:
		f.rateMore(r)

	case "stockerl":
		r.Target = 3
		r.OnTrack = f.in.Rank >= 1 && f.in.Rank <= 3
		if f.in.Rank > 0 {
			r.Current = max(4-f.in.Rank, 0)
			r.Progress = fmt.Sprintf("derzeit Platz %d", f.in.Rank)
		}
	}
}

// lastDayIn ist der letzte Donnerstag des Mitglieds im Quartal q.
func (f facts) lastDayIn(q int) time.Time {
	var last time.Time
	for _, d := range f.days {
		if f.quarter(d) == q {
			last = d
		}
	}
	return last
}

// firstLast bewertet erster, letzter und beide Donnerstage des Jahres.
func (f facts) firstLast(r *Result) {
	var firstOK, lastOK bool
	var firstDay, lastDay time.Time
	if len(f.season) > 0 {
		firstDay = f.season[0]
		for i, d := range f.days {
			if d.Equal(firstDay) {
				firstOK = f.here[i]
			}
		}
	}
	if f.final && len(f.season) > 0 {
		lastDay = f.season[len(f.season)-1]
		for i, d := range f.days {
			if d.Equal(lastDay) {
				lastOK = f.here[i]
			}
		}
	}
	firstText := "nicht da"
	if firstOK {
		firstText = "da"
	} else if len(f.season) == 0 {
		firstText = "kommt noch"
	}
	lastText := "kommt noch"
	if f.final {
		lastText = "nicht da"
		if lastOK {
			lastText = "da"
		}
	}
	switch r.ID {
	case "ozapft":
		r.Target = 1
		if firstOK {
			r.Earned, r.EarnedOn, r.Current = true, firstDay, 1
		}
		r.Progress = "erster Donnerstag: " + firstText
	case "letzteRunde":
		r.Target = 1
		if lastOK {
			r.Earned, r.EarnedOn, r.Current = true, lastDay, 1
		}
		r.Progress = "letzter Donnerstag: " + lastText
	case "zapfenstreich":
		r.Target = 2
		if firstOK {
			r.Current++
		}
		if lastOK {
			r.Current++
		}
		if firstOK && lastOK {
			r.Earned, r.EarnedOn = true, lastDay
		}
		r.Progress = "erster: " + firstText + " · letzter: " + lastText
	}
}
