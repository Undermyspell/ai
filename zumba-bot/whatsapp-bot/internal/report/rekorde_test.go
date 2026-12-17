package report

import (
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/serien"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

func tag(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// Rekorde des Jahres: Anna die beste Serie (vorbei), Börni und Chris
// gleichauf die längste Pause (Chris' läuft noch). Die laufenden Serien der
// Tabelle (Streak) sind bewusst andere Zahlen.
func testRekorde() *Rekorde {
	return &Rekorde{
		Da: []serien.Lauf{{Name: "Anna", Laenge: 14, Von: tag("2026-03-12"), Bis: tag("2026-06-11")}},
		Weg: []serien.Lauf{
			{Name: "Börni", Laenge: 6, Von: tag("2025-12-04"), Bis: tag("2026-01-08")},
			{Name: "Chris", Laenge: 6, Von: tag("2026-10-01"), Bis: tag("2026-11-05"), Laeuft: true},
		},
	}
}

func rekordRows() []store.Stat {
	return []store.Stat{
		{Name: "Anna", Attendance: 30, Away: 5, Percent: 85.71, Streak: 2},
		{Name: "Börni", Attendance: 20, Away: 15, Percent: 57.14, Streak: 3},
		{Name: "Chris", Attendance: 10, Away: 25, Percent: 28.57, Streak: -6},
	}
}

func TestTextZeigtRekordeDesJahres(t *testing.T) {
	text := BuildWithStrafen(rekordRows(), "", testRekorde())
	for _, want := range []string{
		"❤️‍🔥 *Beste Serie des Jahres:* Anna (12.3.–11.6.26) – 14x",
		"🧊 *Längste Pause des Jahres:* Börni (4.12.25–8.1.26), Chris (seit 1.10.26) – je 6x",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Text enthält %q nicht:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Heißeste Serie") {
		t.Errorf("mit Rekorden keine laufende Serie als Highlight:\n%s", text)
	}
	jahr := BuildYearly(jahr2026, rekordRows(), "", abschluss, testRekorde())
	if !strings.Contains(jahr, "*Beste Serie des Jahres:* Anna (12.3.–11.6.26) – 14x") {
		t.Errorf("Jahresbericht ohne Rekord:\n%s", jahr)
	}
	// Ohne Rekorde (DB-Fehler) wie früher die laufenden Serien.
	if alt := BuildWithStrafen(rekordRows(), "", nil); !strings.Contains(alt, "🔥 *Heißeste Serie:* Börni (3x)") {
		t.Errorf("Fallback:\n%s", alt)
	}
}

// Jedes Design – 15 Wochen-, 5 Jahres-Designs – zeigt beide Rekorde mit
// Namen, Länge und Zeitraum.
func TestAlleDesignsZeigenRekordeMitZeitraum(t *testing.T) {
	asOf := tag("2026-11-26")
	wants := []string{"Anna", "14", "12.3.–11.6.26", "Börni", "Chris", "Börni 4.12.25–8.1.26 · Chris seit 1.10.26"}
	pruefe := func(id, html string) {
		for _, want := range wants {
			if !strings.Contains(html, want) {
				t.Errorf("%s: %q fehlt", id, want)
			}
		}
	}
	for _, s := range CardStyles() {
		html, err := BuildCardHTMLByStyle(s.ID, rekordRows(), nil, asOf, "2026", true, testRekorde(), nil)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		pruefe(s.ID, html)
	}
	for _, s := range YearlyCardStyles() {
		html, err := BuildYearlyCardHTML(s.ID, jahr2026, rekordRows(), nil, asOf, testRekorde())
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		if strings.HasPrefix(s.ID, "gala") {
			// Die Gala-Jahresstatistik (alle Farbvarianten) zeigt bewusst keine Sonderpreise
			// (Rekord-Serien) – die kommen im Wrapped.
			if strings.Contains(html, "12.3.–11.6.26") {
				t.Errorf("jahr-%s: Rekord-Serie mit Zeitraum soll fehlen", s.ID)
			}
			continue
		}
		pruefe("jahr-"+s.ID, html)
	}
}

// Die Gala-Tafel (beide Farben) zeigt je Mitglied neben der laufenden Serie
// die beste Serie und die längste Pause des Jahres – nur mit Rekorden.
func TestGalaZeigtBestwerteJeMitglied(t *testing.T) {
	asOf := tag("2026-11-26")
	rows := rekordRows()
	for i, id := range []string{"a", "b", "c"} {
		rows[i].UserID = id
	}
	rek := testRekorde()
	rek.JeMitglied = map[string]serien.Bestwerte{
		"a": {Da: 14},        // nie in Folge weg: "–"
		"c": {Da: 3, Weg: 4}, // die laufende Pause (−6) ist länger: zählt
		// "b" fehlt: nur die laufende Serie (+3)
	}
	for _, style := range []string{"gala", "gala-bordeaux"} {
		html, err := BuildYearlyCardHTML(style, jahr2026, rows, nil, asOf, rek)
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		for _, want := range []string{
			"<span>Serie</span><span>Beste</span><span>Pause</span>",
			`<span class="r beste">+14</span><span class="r pause">–</span>`,
			`<span class="r beste">+3</span><span class="r pause">–</span>`,
			`<span class="r beste">+3</span><span class="r pause">−6</span>`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: %q fehlt", style, want)
			}
		}

		// Ohne Bestwerte (keine Rekorde oder alte Rekorde) wie bisher.
		for _, r := range []*Rekorde{nil, testRekorde()} {
			html, err := BuildYearlyCardHTML(style, jahr2026, rows, nil, asOf, r)
			if err != nil {
				t.Fatalf("%s: %v", style, err)
			}
			if strings.Contains(html, "<span>Beste</span>") || strings.Contains(html, `class="r beste"`) {
				t.Errorf("%s ohne Bestwerte: Spalten sollen fehlen", style)
			}
		}
	}
}
