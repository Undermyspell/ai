package serien

import (
	"testing"
	"time"

	"github.com/michael/zumba-shared/penalty"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// Donnerstage ab 04.12.2025 (Jahresstart 01.12.2025).
func dos(n int) []time.Time {
	out := make([]time.Time, n)
	for i := range out {
		out[i] = d("2025-12-04").AddDate(0, 0, 7*i)
	}
	return out
}

func TestFindeRekordeMitZeitraum(t *testing.T) {
	t0 := dos(12) // 04.12.25 … 19.02.26; t0[4] = 01.01.26 ist Sperrtag
	in := penalty.Input{
		Users: []penalty.UserData{
			// Anna: 4 da, (Sperrtag), 2 weg, 5 da bis zum Stichtag.
			{UserID: "a", Name: "Anna", EffectiveStart: d("2025-12-01"), Absences: []time.Time{t0[5], t0[6]}},
			// Börni: 3 da, 3 weg über den Sperrtag hinweg, 5 da.
			{UserID: "b", Name: "Börni", EffectiveStart: d("2025-12-01"), Absences: []time.Time{t0[3], t0[5], t0[6]}},
			// Chris: erst ab Februar dabei (erster Donnerstag 05.02.), immer weg.
			{UserID: "c", Name: "Chris", EffectiveStart: d("2026-02-01"), Absences: t0[9:12]},
		},
		Excluded: []time.Time{d("2026-01-01")},
	}
	r := Finde(in, t0[11])

	// Gleichstand: beide 5x da seit 22.01. – je mit eigenem Zeitraum.
	if len(r.Da) != 2 || r.Da[0].Laenge != 5 || r.Da[1].Laenge != 5 {
		t.Fatalf("Da-Rekord: %+v", r.Da)
	}
	for _, l := range r.Da {
		if got := l.Zeitraum(); got != "seit 22.1.26" {
			t.Errorf("%s Zeitraum = %q", l.Name, got)
		}
	}
	// Gleichstand 3x weg: Börni (über den Sperrtag) vor Chris (chronologisch).
	if len(r.Weg) != 2 || r.Weg[0].Name != "Börni" || r.Weg[1].Name != "Chris" || r.Weg[0].Laenge != 3 {
		t.Fatalf("Weg-Rekord: %+v", r.Weg)
	}
	if got := r.Weg[0].Zeitraum(); got != "25.12.25–15.1.26" {
		t.Errorf("Börni Pause = %q", got)
	}
	if got := r.Weg[1].Zeitraum(); got != "seit 5.2.26" {
		t.Errorf("Chris Pause = %q", got)
	}

	// Je Mitglied die eigene längste Serie in beide Richtungen; der Sperrtag
	// unterbricht Börnis Pause nicht, Chris war nie da.
	for id, want := range map[string]Bestwerte{"a": {Da: 5, Weg: 2}, "b": {Da: 5, Weg: 3}, "c": {Da: 0, Weg: 3}} {
		if got := r.JeMitglied[id]; got != want {
			t.Errorf("JeMitglied[%s] = %+v, will %+v", id, got, want)
		}
	}
}

// Der Stichtag schneidet ab: später gibt es nichts.
func TestFindeBisStichtag(t *testing.T) {
	t0 := dos(10)
	in := penalty.Input{Users: []penalty.UserData{{UserID: "a", Name: "Anna", EffectiveStart: d("2025-12-01")}}}
	r := Finde(in, t0[3])
	if len(r.Da) != 1 || r.Da[0].Laenge != 4 || !r.Da[0].Laeuft || len(r.Weg) != 0 {
		t.Fatalf("Rekorde = %+v", r)
	}
	if r := Finde(penalty.Input{}, t0[3]); len(r.Da)+len(r.Weg) != 0 {
		t.Errorf("ohne Mitglieder: %+v", r)
	}
}

func TestZeitraum(t *testing.T) {
	for _, c := range []struct {
		l    Lauf
		want string
	}{
		{Lauf{Laenge: 14, Von: d("2026-03-12"), Bis: d("2026-06-11")}, "12.3.–11.6.26"},
		{Lauf{Laenge: 6, Von: d("2025-12-04"), Bis: d("2026-01-08")}, "4.12.25–8.1.26"},
		{Lauf{Laenge: 3, Von: d("2026-11-26"), Bis: d("2026-12-10"), Laeuft: true}, "seit 26.11.26"},
		{Lauf{Laenge: 1, Von: d("2026-05-07"), Bis: d("2026-05-07")}, "7.5.26"},
	} {
		if got := c.l.Zeitraum(); got != c.want {
			t.Errorf("Zeitraum(%+v) = %q, will %q", c.l, got, c.want)
		}
	}
}
