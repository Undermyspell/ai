package viewbuilder

// kalender.go: Monatsanfang gegen Monatsende – welche Woche im Monat am
// besten besucht ist. Wie insights.go nur aus
// EvalData abgeleitet: Quoten aus ThursdayStats (Anwesende / Aktive), je
// Mitglied aus der Anwesenheitsmatrix, jeweils erst ab Eintritt.

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/michael/stammtisch-wrapped/pkg/models"
	"github.com/michael/stammtisch-wrapped/web/templates/years/2026/viewmodels"
)

// kalenderMin: so viele Donnerstage braucht ein Mitglied auf beiden Seiten
// eines Vergleichs, kalenderAbstand so viele Prozentpunkte Unterschied, damit
// es als Ausreißer genannt wird – sonst bleibt der Platz leer statt an einen
// Zufallssieger zu gehen.
const (
	kalenderMin     = 3
	kalenderAbstand = 15
)

// quoteVon zählt die Anwesenheit eines Mitglieds an den Donnerstagen, die
// drin() erfüllen – nur ab seinem Eintritt.
func (p presenceData) quoteVon(name string, drin func(d string) bool) (da, moeglich int) {
	for _, d := range p.thursdays {
		if d < p.since[name] || !drin(d) {
			continue
		}
		moeglich++
		if !p.absent[name][d] {
			da++
		}
	}
	return da, moeglich
}

// gruppenQuote: Anwesende / Aktive über die Donnerstage, die drin() erfüllen,
// dazu der Schnitt am Tisch und die Zahl der Donnerstage.
func gruppenQuote(thursdays []models.ThursdayStat, drin func(t time.Time) bool) (quote int, schnitt float64, n int) {
	var da, aktiv int
	for _, t := range thursdays {
		if !drin(t.Date) {
			continue
		}
		n++
		da += t.Attendees
		aktiv += t.Total
	}
	if n == 0 || aktiv == 0 {
		return 0, 0, n
	}
	return int(math.Round(float64(da) / float64(aktiv) * 100)), float64(da) / float64(n), n
}

func prozent(da, moeglich int) int {
	if moeglich == 0 {
		return 0
	}
	return int(math.Round(float64(da) / float64(moeglich) * 100))
}

// ausreisser sucht je Mitglied die Quote in A und in B und nennt den größten
// Unterschied in beide Richtungen (A − B), wenn er groß genug ist.
type ausreisser struct {
	name  string
	a, b  int
	delta int
}

func findeAusreisser(p presenceData, inA, inB func(d string) bool) (plus, minus *ausreisser) {
	var alle []ausreisser
	for _, n := range p.names {
		daA, mA := p.quoteVon(n, inA)
		daB, mB := p.quoteVon(n, inB)
		if mA < kalenderMin || mB < kalenderMin {
			continue
		}
		qa, qb := prozent(daA, mA), prozent(daB, mB)
		alle = append(alle, ausreisser{name: n, a: qa, b: qb, delta: qa - qb})
	}
	sort.SliceStable(alle, func(i, j int) bool {
		if alle[i].delta != alle[j].delta {
			return alle[i].delta > alle[j].delta
		}
		return alle[i].name < alle[j].name
	})
	if len(alle) > 0 && alle[0].delta >= kalenderAbstand {
		plus = &alle[0]
	}
	if last := len(alle) - 1; last >= 0 && alle[last].delta <= -kalenderAbstand {
		minus = &alle[last]
	}
	return plus, minus
}

// monatsAbschnitte: die vier Abschnitte eines Monats für den Monatsvergleich.
var monatsAbschnitte = []struct {
	label    string
	von, bis int // Tag im Monat, inklusive
}{
	{"1.–7.", 1, 7}, {"8.–14.", 8, 14}, {"15.–21.", 15, 21}, {"ab 22.", 22, 31},
}

// buildMonatsvergleich zeigt die Quote je Abschnitt des Monats: kommt am Monatsende,
// wenn das Geld knapp wird, weniger? Dazu wer am Monatsende am stärksten
// nachlässt und wer dann erst richtig aufdreht (erste gegen letzte Woche).
func buildMonatsvergleich(p presenceData, thursdays []models.ThursdayStat) viewmodels.MonatsvergleichView {
	var zv viewmodels.MonatsvergleichView
	quoten := make([]int, len(monatsAbschnitte))
	for i, a := range monatsAbschnitte {
		q, schnitt, n := gruppenQuote(thursdays, func(t time.Time) bool { return t.Day() >= a.von && t.Day() <= a.bis })
		if n == 0 {
			return viewmodels.MonatsvergleichView{}
		}
		quoten[i] = q
		zv.Abschnitte = append(zv.Abschnitte, viewmodels.MonatsAbschnitt{
			Label: a.label, Quote: q, Schnitt: dezimal(schnitt), Donnerstage: n,
			DelayClass: fmt.Sprintf("delay-%d", i*150+300),
		})
	}
	best := 0
	for i, q := range quoten {
		if q > quoten[best] {
			best = i
		}
	}
	zv.Abschnitte[best].Bester = true

	anfang, ende := quoten[0], quoten[len(quoten)-1]
	switch d := ende - anfang; {
	case d <= -3:
		zv.Headline = "Am Monatsende wird gespart"
		zv.Lede = fmt.Sprintf("In der ersten Woche %d %%, ab dem 22. nur noch %d %%. Das Konto regelt.", anfang, ende)
	case d >= 3:
		zv.Headline = "Am Monatsende erst recht"
		zv.Lede = fmt.Sprintf("In der ersten Woche %d %%, ab dem 22. sogar %d %%. Pleite ist kein Grund.", anfang, ende)
	default:
		zv.Headline = "Anfang oder Ende, kein Unterschied"
		zv.Lede = fmt.Sprintf("Erste Woche %d %%, Monatsende %d %% – der Stammtisch kommt, egal was das Konto sagt.", anfang, ende)
	}

	tagIn := func(von, bis int) func(d string) bool {
		return func(d string) bool {
			t, _ := time.Parse("2006-01-02", d)
			return t.Day() >= von && t.Day() <= bis
		}
	}
	erste, letzte := monatsAbschnitte[0], monatsAbschnitte[len(monatsAbschnitte)-1]
	plus, minus := findeAusreisser(p, tagIn(letzte.von, letzte.bis), tagIn(erste.von, erste.bis))
	if minus != nil {
		zv.Personen = append(zv.Personen, viewmodels.KalenderPerson{
			Symbol: "💸", Titel: "Der Monatsend-Sparer", Name: minus.name,
			Detail: fmt.Sprintf("Anfang %d %% · Ende %d %%", minus.b, minus.a),
		})
	}
	if plus != nil {
		zv.Personen = append(zv.Personen, viewmodels.KalenderPerson{
			Symbol: "🤑", Titel: "Der Monatsend-Spezl", Name: plus.name,
			Detail: fmt.Sprintf("Anfang %d %% · Ende %d %%", plus.b, plus.a),
		})
	}
	for i := range zv.Personen {
		zv.Personen[i].DelayClass = fmt.Sprintf("delay-%d", i*200+1000)
	}
	return zv
}
