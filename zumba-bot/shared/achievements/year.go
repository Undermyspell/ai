package achievements

import (
	"fmt"
	"slices"
	"time"

	"github.com/michael/zumba-shared/domain"
)

// Standing ist der Endstand eines Mitglieds in einem (früheren) Jahr.
type Standing struct {
	Rank      int
	Quote     float64
	Thursdays int
}

// Member sind die Daten eines Mitglieds für EvaluateYear.
type Member struct {
	ID             string
	Start          time.Time
	Absences       []time.Time
	Rank           int
	Penalties      int
	Prev           *Standing
	EarlierPresent int
	AbsenceTimes   []time.Time
	ChangedMind    []time.Time
}

// Year sind die Daten aller Mitglieder eines Stammtischjahres.
type Year struct {
	Season    domain.Season
	AsOf      time.Time
	Thursdays []time.Time // gezählte Donnerstage (ohne Sperrtage)
	Excluded  []time.Time // Sperrtage
	Members   []Member
}

// Group ist die Lage der ganzen Runde je Donnerstag: wie viele da waren,
// wie viele dabei waren, wer die laufende Rangliste anführte und welches die
// schwächsten Donnerstage sind.
type Group struct {
	present, members map[string]int
	leaders          map[string]map[string]bool
	weakest          []time.Time
	weakestPresent   int
}

// LeaderFrom: ab diesem Donnerstag (1-basiert) zählt die Tabellenführung –
// vorher ist die Rangliste zu zufällig.
const LeaderFrom = 10

// EvaluateYear bewertet alle Mitglieder eines Jahres – mit Gruppenlage, also
// auch die Abzeichen, die von den anderen abhängen. Schlüssel: Member.ID.
func EvaluateYear(y Year) map[string][]Result {
	inputs := make([]Input, len(y.Members))
	facts := make([]facts, len(y.Members))
	for i, m := range y.Members {
		inputs[i] = Input{
			Season: y.Season, AsOf: y.AsOf, Thursdays: y.Thursdays, Excluded: y.Excluded,
			Start: m.Start, Absences: m.Absences, Rank: m.Rank, Penalties: m.Penalties,
			UserID: m.ID, Prev: m.Prev, EarlierPresent: m.EarlierPresent,
			AbsenceTimes: m.AbsenceTimes, ChangedMind: m.ChangedMind,
		}
		facts[i] = newFacts(inputs[i])
	}
	g := buildGroup(facts)
	out := make(map[string][]Result, len(y.Members))
	for i, m := range y.Members {
		inputs[i].Group = g
		out[m.ID] = Evaluate(inputs[i])
	}
	return out
}

func buildGroup(fs []facts) *Group {
	g := &Group{present: map[string]int{}, members: map[string]int{}, leaders: map[string]map[string]bool{}}
	if len(fs) == 0 {
		return g
	}
	type state struct {
		at        map[string]bool // ISO -> anwesend
		cnt, seen int
	}
	st := make([]state, len(fs))
	for i, f := range fs {
		st[i].at = map[string]bool{}
		for k, d := range f.days {
			st[i].at[iso(d)] = f.here[k]
		}
	}
	for n, d := range fs[0].season {
		k := iso(d)
		for i := range fs {
			here, ok := st[i].at[k]
			if !ok {
				continue
			}
			g.members[k]++
			st[i].seen++
			if here {
				g.present[k]++
				st[i].cnt++
			}
		}
		if n+1 < LeaderFrom {
			continue
		}
		// Platz 1 wie in der Rangliste: mehr Anwesenheiten, dann höhere Quote.
		best, bestQ := -1, -1.0
		for i := range fs {
			if st[i].seen == 0 {
				continue
			}
			q := float64(st[i].cnt) / float64(st[i].seen)
			if st[i].cnt > best || st[i].cnt == best && q > bestQ {
				best, bestQ = st[i].cnt, q
			}
		}
		g.leaders[k] = map[string]bool{}
		for i, f := range fs {
			if st[i].seen > 0 && st[i].cnt == best && float64(st[i].cnt)/float64(st[i].seen) == bestQ {
				g.leaders[k][f.in.UserID] = true
			}
		}
	}
	// Schwächster Donnerstag: nur Tage, an denen überhaupt jemand kam – ein
	// Tag ohne jeden ist eher ein vergessener Sperrtag.
	g.weakestPresent = -1
	for _, d := range fs[0].season {
		p := g.present[iso(d)]
		if p == 0 {
			continue
		}
		switch {
		case g.weakestPresent < 0 || p < g.weakestPresent:
			g.weakestPresent, g.weakest = p, []time.Time{d}
		case p == g.weakestPresent:
			g.weakest = append(g.weakest, d)
		}
	}
	return g
}

// quarterNames: die Jahreszeiten sind die Quartale ab Jahresbeginn.
var quarterNames = map[string]int{"eisbaer": 0, "fruehling": 1, "herbst": 3}

func (f facts) rateMore(r *Result) {
	switch r.ID {
	case "eisbaer", "fruehling", "herbst":
		f.wholeQuarter(r, quarterNames[r.ID])
	case "vierGewinnt":
		f.fourSeasons(r)
	case "pendler":
		f.alternating(r, 6)
	case "pause":
		f.afterBreak(r, 3)
	case "hundertschaft":
		f.career(r, 100)
	case "retter":
		f.rescuer(r, 10)
	case "mohikaner":
		f.lastStanding(r)
	case "tabellenfuehrer":
		f.leader(r, 5)
	case "dochDabei":
		f.changedMind(r)
	case "fruehaufsteher":
		f.earlyBird(r, 3, 8)
	case "titelverteidiger":
		r.Target = 2
		now := f.in.Rank >= 1 && f.in.Rank <= 3
		before := f.in.Prev != nil && f.in.Prev.Rank >= 1 && f.in.Prev.Rank <= 3
		r.OnTrack = now && before
		r.Current = btoi(now) + btoi(before)
		switch {
		case f.in.Prev == nil:
			r.Progress = "im Vorjahr nicht dabei"
		default:
			r.Progress = fmt.Sprintf("Vorjahr Platz %d · jetzt Platz %d", f.in.Prev.Rank, f.in.Rank)
		}
	case "urgestein":
		r.Target = 65
		q := f.quote()
		now := len(f.days) >= MinThursdaysForQuote && q >= 65
		before := f.in.Prev != nil && f.in.Prev.Thursdays >= MinThursdaysForQuote && f.in.Prev.Quote >= 65
		r.OnTrack = now && before
		r.Current = pct(q)
		if f.in.Prev == nil {
			r.Progress = fmt.Sprintf("im Vorjahr nicht dabei · jetzt %d %%", pct(q))
		} else {
			r.Progress = fmt.Sprintf("Vorjahr %d %% · jetzt %d %%", pct(f.in.Prev.Quote), pct(q))
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// wholeQuarter: die ganze Jahreszeit q dabei (vom ersten Donnerstag an),
// höchstens eine Absage, und die Jahreszeit ist vorbei.
func (f facts) wholeQuarter(r *Result, q int) {
	all := 0
	for _, d := range f.season {
		if f.quarter(d) == q {
			all++
		}
	}
	mine, away := 0, 0
	var last time.Time
	for i, d := range f.days {
		if f.quarter(d) != q {
			continue
		}
		mine++
		last = d
		if !f.here[i] {
			away++
		}
	}
	over := f.final || f.quarterEnd(q).Before(f.asOf)
	r.Target, r.Current = 1, 0
	switch {
	case all == 0:
		r.Progress = "kommt noch"
	case mine < all:
		r.Progress = "nicht die ganze Jahreszeit dabei"
	case away > 1:
		r.Progress = fmt.Sprintf("%d Absagen", away)
	case !over:
		r.Progress = fmt.Sprintf("läuft – bisher %d Absage(n)", away)
	default:
		r.Earned, r.EarnedOn, r.Current = true, last, 1
		r.Progress = fmt.Sprintf("%d Absage(n)", away)
	}
}

// fourSeasons: in jedem der vier Quartale ein voller Monat.
func (f facts) fourSeasons(r *Result) {
	got := map[int]time.Time{}
	for _, m := range f.fullMonths() {
		q := f.quarter(m)
		if _, ok := got[q]; !ok && q >= 0 {
			got[q] = m
		}
	}
	r.Current, r.Target = len(got), 4
	r.Progress = fmt.Sprintf("%d von 4 Jahreszeiten mit vollem Monat", len(got))
	if len(got) == 4 {
		var last time.Time
		for _, d := range got {
			if d.After(last) {
				last = d
			}
		}
		r.Earned, r.EarnedOn = true, last
	}
}

func (f facts) alternating(r *Result, n int) {
	best, run := 0, 0
	var on time.Time
	for i, h := range f.here {
		if i > 0 && h != f.here[i-1] {
			run++
		} else {
			run = 1
		}
		best = max(best, run)
		if run == n && on.IsZero() {
			on = f.days[i]
		}
	}
	r.Current, r.Target = min(best, n), n
	if !on.IsZero() {
		r.Earned, r.EarnedOn = true, on
	}
	r.Progress = fmt.Sprintf("längstes Hin und Her: %d", best)
}

// afterBreak: da am ersten Donnerstag nach einem Sperrtag.
func (f facts) afterBreak(r *Result, n int) {
	ex := map[string]bool{}
	for _, d := range f.in.Excluded {
		ex[iso(domain.DateOnly(d))] = true
	}
	c, total := 0, 0
	var on time.Time
	for i, d := range f.days {
		if !ex[iso(d.AddDate(0, 0, -7))] {
			continue
		}
		total++
		if f.here[i] {
			c++
			if c == n {
				on = d
			}
		}
	}
	r.Current, r.Target = min(c, n), n
	if !on.IsZero() {
		r.Earned, r.EarnedOn = true, on
	}
	r.Progress = fmt.Sprintf("%d von %d Donnerstagen nach einem Sperrtag da", c, total)
}

func (f facts) career(r *Result, n int) {
	need := n - f.in.EarlierPresent
	total := f.in.EarlierPresent + f.presentCount()
	r.Current, r.Target = min(total, n), n
	switch {
	case need <= 0:
		r.Earned = true
		r.Progress = fmt.Sprintf("%d Donnerstage – schon in einem früheren Jahr", total)
		return
	default:
		if _, on := f.presentNth(need); !on.IsZero() {
			r.Earned, r.EarnedOn = true, on
		}
	}
	r.Progress = fmt.Sprintf("%d von %d Donnerstagen über alle Jahre", min(total, n), n)
}

func (f facts) rescuer(r *Result, n int) {
	r.Target = n
	g := f.in.Group
	if g == nil {
		r.Progress = "braucht die Daten der ganzen Runde"
		return
	}
	c := 0
	for i, d := range f.days {
		k := iso(d)
		if f.here[i] && g.present[k]*2 < g.members[k] {
			c++
			if c == n {
				r.Earned, r.EarnedOn = true, d
			}
		}
	}
	r.Current = min(c, n)
	r.Progress = fmt.Sprintf("%d× da, als weniger als die Hälfte kam", c)
}

func (f facts) lastStanding(r *Result) {
	r.Target = 1
	g := f.in.Group
	if g == nil || len(g.weakest) == 0 {
		r.Progress = "noch kein Donnerstag"
		return
	}
	at := map[string]bool{}
	for i, d := range f.days {
		at[iso(d)] = f.here[i]
	}
	for _, d := range g.weakest {
		if at[iso(d)] {
			r.OnTrack, r.Current = true, 1
		}
	}
	verb := "nicht da"
	if r.OnTrack {
		verb = "da"
	}
	r.Progress = fmt.Sprintf("schwächster Do.: %s (%d da) – %s", g.weakest[0].Format("02.01."), g.weakestPresent, verb)
}

func (f facts) leader(r *Result, n int) {
	r.Target = n
	g := f.in.Group
	if g == nil {
		r.Progress = "braucht die Daten der ganzen Runde"
		return
	}
	run, best := 0, 0
	for _, d := range f.season {
		lead, counted := g.leaders[iso(d)]
		if !counted {
			continue
		}
		if lead[f.in.UserID] {
			run++
			best = max(best, run)
			if run == n && !r.Earned {
				r.Earned, r.EarnedOn = true, d
			}
		} else {
			run = 0
		}
	}
	r.Current = min(best, n)
	if best == 0 {
		r.Progress = fmt.Sprintf("noch nie Platz 1 (zählt ab dem %d. Donnerstag)", LeaderFrom)
	} else {
		r.Progress = fmt.Sprintf("längste Führung: %d Wochen", best)
	}
}

// changedMind: an einem gezählten Donnerstag erst abgesagt, dann doch
// zugesagt – und tatsächlich da gewesen.
func (f facts) changedMind(r *Result) {
	r.Target = 1
	days := map[string]bool{}
	for _, d := range f.in.ChangedMind {
		days[iso(domain.DateOnly(d))] = true
	}
	n := 0
	for i, d := range f.days {
		if days[iso(d)] && f.here[i] {
			n++
			if n == 1 {
				r.Earned, r.EarnedOn, r.Current = true, d, 1
			}
		}
	}
	if n == 0 {
		r.Progress = "noch nie umentschieden"
	} else {
		r.Progress = fmt.Sprintf("%d× doch gekommen", n)
	}
}

// earlyBird: n Absagen vor hour Uhr an gezählten Donnerstagen.
func (f facts) earlyBird(r *Result, n, hour int) {
	r.Target = n
	away := map[string]bool{}
	for i, d := range f.days {
		if !f.here[i] {
			away[iso(d)] = true
		}
	}
	var early []time.Time
	for _, ts := range f.in.AbsenceTimes {
		d := domain.DateOnly(ts)
		if ts.Hour() < hour && away[iso(d)] {
			early = append(early, d)
		}
	}
	slices.SortFunc(early, func(a, b time.Time) int { return a.Compare(b) })
	r.Current = min(len(early), n)
	if len(early) >= n {
		r.Earned, r.EarnedOn = true, early[n-1]
	}
	r.Progress = fmt.Sprintf("%d× vor %d Uhr abgesagt", len(early), hour)
}
