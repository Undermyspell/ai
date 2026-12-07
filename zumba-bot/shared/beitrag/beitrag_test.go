package beitrag

import "testing"

// Nur der Überhang zählt: 23 da, 25 gefehlt → 2 Absagen zu viel → 4 €.
func TestNachzahlung(t *testing.T) {
	for _, c := range []struct {
		da, weg, ueber, want int
	}{
		{23, 25, 2, 4}, // Beispiel aus der Anforderung
		{30, 13, 0, 0}, // öfter da als weg
		{20, 20, 0, 0}, // Gleichstand: nichts
		{23, 24, 1, 2},
		{15, 32, 17, 34},
		{0, 43, 43, 86},
		{0, 0, 0, 0}, // erst neu dabei
	} {
		if got := Ueberhang(c.da, c.weg); got != c.ueber {
			t.Errorf("Ueberhang(%d da, %d weg) = %d, will %d", c.da, c.weg, got, c.ueber)
		}
		if got := Nachzahlung(c.da, c.weg); got != c.want {
			t.Errorf("Nachzahlung(%d da, %d weg) = %d, will %d", c.da, c.weg, got, c.want)
		}
	}
}
