package beitrag

import "testing"

func TestNachzahlung(t *testing.T) {
	for _, c := range []struct {
		da, weg, want int
	}{
		{30, 13, 0}, // öfter da als weg
		{20, 20, 0}, // Gleichstand: nichts
		{20, 21, 42},
		{0, 43, 86},
		{0, 0, 0}, // erst neu dabei
		{1, 2, 4},
	} {
		if got := Nachzahlung(c.da, c.weg); got != c.want {
			t.Errorf("Nachzahlung(%d da, %d weg) = %d, will %d", c.da, c.weg, got, c.want)
		}
	}
}
