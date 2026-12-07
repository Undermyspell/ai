package report

import (
	"fmt"
	"strings"

	"github.com/michael/zumba-shared/serien"
)

// rekorde.go: die Highlights „beste Serie“ und „längste Pause“. Gezeigt wird
// der Rekord des ganzen Stammtischjahres mit wem und wann (shared/serien) –
// die laufende Serie steht je Mitglied ohnehin in der Tabelle.

// Rekorde sind die Rekord-Serien des Stammtischjahres (shared/serien).
type Rekorde = serien.Rekorde

// highlight ist ein Serien-Highlight, fertig für Text und Karten.
type highlight struct {
	Laenge int    // Donnerstage in Folge (0 = kein Highlight)
	Namen  string // "Tobi" bzw. "Tobi, Flo"
	// Zeit ist der Zeitraum: "12.3.–11.6.26"; bei mehreren Rekordhaltern je
	// mit Namen, "Tobi 12.3.–11.6.26 · Flo seit 2.7.26". Leer ohne Rekorde.
	Zeit string
	// Text ist die Zeile für WhatsApp: "Tobi (12.3.–11.6.26)" bzw.
	// "Tobi (12.3.–11.6.26), Flo (seit 2.7.26)".
	Text string
	// Mehrere: mehr als ein Rekordhalter ("je 14x").
	Mehrere bool
}

// highlights liefert beste Serie und längste Pause: aus den Rekorden des
// Jahres, ohne Rekorde (nil, etwa wenn die DB nicht antwortet) wie früher
// aus den laufenden Serien – dann ohne Zeitraum.
func highlights(rek *Rekorde, a analysis) (heiss, kalt highlight) {
	if rek != nil {
		return ausLaeufen(rek.Da), ausLaeufen(rek.Weg)
	}
	namen := func(streak int) []string {
		var out []string
		for _, u := range a.users {
			if u.Streak == streak {
				out = append(out, u.Name)
			}
		}
		return out
	}
	if s := a.hottest.Streak; s > 0 {
		n := namen(s)
		heiss = highlight{Laenge: s, Namen: strings.Join(n, ", "), Text: strings.Join(n, ", "), Mehrere: len(n) > 1}
	}
	if s := a.coldest.Streak; s < 0 {
		n := namen(s)
		kalt = highlight{Laenge: -s, Namen: strings.Join(n, ", "), Text: strings.Join(n, ", "), Mehrere: len(n) > 1}
	}
	return heiss, kalt
}

func ausLaeufen(l []serien.Lauf) highlight {
	if len(l) == 0 {
		return highlight{}
	}
	h := highlight{Laenge: l[0].Laenge, Mehrere: len(l) > 1}
	var namen, zeit, text []string
	for _, x := range l {
		namen = append(namen, x.Name)
		zeit = append(zeit, x.Name+" "+x.Zeitraum())
		text = append(text, fmt.Sprintf("%s (%s)", x.Name, x.Zeitraum()))
	}
	h.Namen = strings.Join(namen, ", ")
	h.Text = strings.Join(text, ", ")
	if h.Mehrere {
		h.Zeit = strings.Join(zeit, " · ")
	} else {
		h.Zeit = l[0].Zeitraum()
	}
	return h
}

// serienZeilen sind die Highlight-Zeilen des WhatsApp-Texts. Mit Rekorden
// „… des Jahres“ samt Zeitraum, ohne wie früher die laufenden Serien.
func serienZeilen(rek *Rekorde, heiss, kalt highlight) string {
	var b strings.Builder
	je := func(h highlight) string {
		if h.Mehrere {
			return "je "
		}
		return ""
	}
	if heiss.Laenge > 0 {
		if rek != nil {
			b.WriteString(fmt.Sprintf("%s *Beste Serie des Jahres:* %s – %s%dx\n", hotEmoji(heiss.Laenge), heiss.Text, je(heiss), heiss.Laenge))
		} else {
			b.WriteString(fmt.Sprintf("%s *Heißeste Serie:* %s (%dx)\n", hotEmoji(heiss.Laenge), heiss.Text, heiss.Laenge))
		}
	}
	if kalt.Laenge > 0 {
		if rek != nil {
			b.WriteString(fmt.Sprintf("%s *Längste Pause des Jahres:* %s – %s%dx\n", coldEmoji(-kalt.Laenge), kalt.Text, je(kalt), kalt.Laenge))
		} else {
			b.WriteString(fmt.Sprintf("%s *Längste Pause:* %s (%dx)\n", coldEmoji(-kalt.Laenge), kalt.Text, kalt.Laenge))
		}
	}
	return b.String()
}
