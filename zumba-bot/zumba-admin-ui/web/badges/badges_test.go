package badges

import (
	"os"
	"strings"
	"testing"

	"github.com/michael/zumba-shared/achievements"
)

// Jedes Abzeichen des Katalogs braucht Motiv und Farben – sonst stünde dort
// still der Platzhalter-Kreis.
func TestEveryAchievementHasArt(t *testing.T) {
	for _, d := range achievements.Catalog {
		if _, ok := motifs[d.ID]; !ok {
			t.Errorf("%s: kein Motiv", d.ID)
		}
		if _, ok := palettes[d.ID]; !ok {
			t.Errorf("%s: keine Farben", d.ID)
		}
	}
	if len(motifs) != len(achievements.Catalog) || len(palettes) != len(achievements.Catalog) {
		t.Errorf("Motive/Farben ohne Abzeichen: %d/%d bei %d Abzeichen", len(motifs), len(palettes), len(achievements.Catalog))
	}
}

func TestStarsAndLaurelFollowTier(t *testing.T) {
	bronze := SVG("strichliste", achievements.Bronze, "a", 100)
	legend := SVG("strichliste", achievements.Legendary, "b", 100)
	if strings.Contains(bronze, `fill="#d9a520" stroke="#8a6a14"`) {
		t.Error("Bronze hat Lorbeer")
	}
	if !strings.Contains(legend, `fill="#d9a520" stroke="#8a6a14"`) {
		t.Error("Legendär ohne Lorbeer")
	}
	if got := strings.Count(stars(4), "M"); got != 4 {
		t.Errorf("4 Sterne erwartet, %d", got)
	}
}

func TestUIDIsSanitized(t *testing.T) {
	svg := SVG("halbe", achievements.Silver, safeUID(`x"><script>`), 80)
	if strings.Contains(svg, "<script") {
		t.Fatal("uid nicht bereinigt")
	}
}

// Mit BADGE_SHEET=<datei> schreibt der Test einen Vorschaubogen aller
// Abzeichen in allen Stufen (zum Ansehen im Browser).
func TestWriteSheet(t *testing.T) {
	path := os.Getenv("BADGE_SHEET")
	if path == "" {
		t.Skip("BADGE_SHEET nicht gesetzt")
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><body style="margin:0;background:#F3EFED;display:grid;grid-template-columns:repeat(9,130px);gap:8px;padding:12px;font:11px sans-serif">`)
	for i, d := range achievements.Catalog {
		b.WriteString(`<div style="text-align:center">` + SVG(d.ID, d.Tier, d.ID+"s", 120) + `<div>` + d.Name + `</div></div>`)
		_ = i
	}
	for _, tier := range achievements.Tiers {
		b.WriteString(`<div style="text-align:center;filter:grayscale(1);opacity:.5">` + SVG("stockerl", tier, "l"+tier.Label(), 120) + `<div>gesperrt ` + tier.Label() + `</div></div>`)
	}
	b.WriteString(`</body>`)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
