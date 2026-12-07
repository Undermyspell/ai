package viewbuilder

import (
	"testing"

	"github.com/michael/stammtisch-wrapped/pkg/models"
)

// wochen liefert n aufeinanderfolgende Donnerstage ab 04.12.2025 (3 Aktive).
func wochen(n int) []models.ThursdayStat {
	out := make([]models.ThursdayStat, n)
	for i := range out {
		out[i] = models.ThursdayStat{Date: do("2025-12-04").AddDate(0, 0, 7*i), Attendees: 3, Total: 3}
	}
	return out
}

func drei() []models.UserStats {
	return []models.UserStats{{User: models.User{Name: "Anna"}}, {User: models.User{Name: "Börni"}}, {User: models.User{Name: "Chris"}}}
}

// Anfang des Monats volle Runde, ab dem 22. nur noch einer von drei.
func TestMonatsvergleichMonatsende(t *testing.T) {
	th := wochen(30)
	var canc []models.Cancellation
	for i, d := range th {
		if d.Date.Day() >= 22 {
			th[i].Attendees = 1
			canc = append(canc, absage("Anna", i), absage("Börni", i))
		}
	}
	zv := buildMonatsvergleich(buildPresence(canc, drei(), th), th)
	if len(zv.Abschnitte) != 4 {
		t.Fatalf("Abschnitte = %+v", zv.Abschnitte)
	}
	if zv.Abschnitte[0].Quote != 100 || zv.Abschnitte[3].Quote != 33 || !zv.Abschnitte[0].Bester {
		t.Errorf("Quoten = %+v", zv.Abschnitte)
	}
	if zv.Headline != "Am Monatsende wird gespart" {
		t.Errorf("Headline = %q", zv.Headline)
	}
	if len(zv.Personen) != 1 || zv.Personen[0].Titel != "Der Monatsend-Sparer" || zv.Personen[0].Detail != "Anfang 100 % · Ende 0 %" {
		t.Errorf("Personen = %+v", zv.Personen)
	}
}
