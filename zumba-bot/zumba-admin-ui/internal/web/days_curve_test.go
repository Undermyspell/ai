package web

import (
	"strings"
	"testing"

	"github.com/michael/zumba-admin-ui/web/templates/days"
)

func curveTile(iso string, present, total int) days.Tile {
	return days.Tile{ISO: iso, Present: present, Total: total, Title: iso}
}

// Sperrtage unterbrechen die Linie, kommende Donnerstage zeichnen nichts; der
// Saison-Schnitt zählt nur gelaufene Donnerstage.
func TestDayCurve(t *testing.T) {
	months := []days.Month{
		{Label: "Nov", Tiles: []days.Tile{
			curveTile("2026-11-05", 12, 15),
			curveTile("2026-11-12", 10, 15),
			{ISO: "2026-11-19", Excluded: true, Title: "gesperrt"},
			curveTile("2026-11-26", 9, 15),
		}},
		{Label: "Dez", Tiles: []days.Tile{
			curveTile("2026-12-03", 15, 15),
			{ISO: "2026-12-10", Future: true},
		}},
	}
	c := dayCurve(months)

	if got := len(c.Points); got != 4 {
		t.Fatalf("Punkte = %d, want 4 (nur gelaufene, nicht gesperrte)", got)
	}
	if got := len(c.Lines); got != 2 {
		t.Fatalf("Linienstücke = %d, want 2 (Sperrtag bricht die Linie)", got)
	}
	if len(c.Areas) != len(c.Lines) {
		t.Errorf("Flächen = %d, Linien = %d – je Stück eine Fläche", len(c.Areas), len(c.Lines))
	}
	if len(c.Gaps) != 1 {
		t.Errorf("Sperrtag-Marken = %d, want 1", len(c.Gaps))
	}
	if c.Label != "Saison-Ø 11,5" {
		t.Errorf("Label = %q, want Saison-Ø 11,5 ((12+10+9+15)/4)", c.Label)
	}
	if c.Max != "15" || c.MaxY != "10.00" {
		t.Errorf("Max = %q bei y=%q, want 15 bei 10.00", c.Max, c.MaxY)
	}
	// Volles Haus liegt auf der oberen Rasterlinie.
	if !strings.Contains(c.Points[3].Style, "--y:10.00") {
		t.Errorf("15/15 nicht auf y=10: %q", c.Points[3].Style)
	}
	// Erster Punkt am linken Rand: Tooltip links bündig. Letzter gelaufener
	// liegt in der Mitte der zweiten Spalte (x=62,5) – kein Randfall.
	if c.Points[0].Edge != "start" || c.Points[3].Edge != "" {
		t.Errorf("Edge = %q/%q, want start/leer", c.Points[0].Edge, c.Points[3].Edge)
	}
	if len(c.Bounds) != 1 || c.Bounds[0] != "50.00" {
		t.Errorf("Monatsgrenzen = %v, want [50.00]", c.Bounds)
	}
}

func TestDayCurveLeer(t *testing.T) {
	c := dayCurve([]days.Month{{Label: "Dez", Tiles: []days.Tile{{ISO: "2026-12-10", Future: true}}}})
	if len(c.Points) != 0 || len(c.Lines) != 0 {
		t.Errorf("ohne gelaufene Donnerstage keine Kurve: %+v", c)
	}
}
