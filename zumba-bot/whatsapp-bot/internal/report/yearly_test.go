package report

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/cards"
	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

var jahr2026 = store.Season{Label: "2026", Period: domain.Period{
	Start: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
	End:   time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
}}

var abschluss = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC) // letzter Donnerstag

func jahresRows() []store.Stat {
	return []store.Stat{
		{Name: "Anna", Attendance: 41, Away: 2, Percent: 95.35, Streak: 12},
		{Name: "Börni", Attendance: 22, Away: 21, Percent: 51.16, Streak: -1}, // öfter da: nichts
		{Name: "Chris", Attendance: 21, Away: 21, Percent: 50, Streak: 0},     // Gleichstand: nichts
		{Name: "Maximilian-Josef", Attendance: 20, Away: 23, Percent: 46.51, Streak: -4},
		{Name: "Nele", Attendance: 12, Away: 31, Percent: 27.91, Streak: -9},
	}
}

func TestBuildYearlyText(t *testing.T) {
	strafen := StrafenBlock([]penalty.Entry{
		{Name: "Nele", Betrag: 45, Tage: 9, Art: penalty.ArtFehltage, Status: penalty.StatusOffen},
	}, abschluss)
	text := BuildYearly(jahr2026, jahresRows(), strafen, abschluss, nil)
	for _, want := range []string{
		"🎆 *JAHRESBERICHT 2026* 🎆",
		"01.12.2025 – 30.11.2026",
		"📊 *43* Stammtische",
		"🥇 *Anna* ▰▰▰▰▰▰ 41-2 (95.35%) ❤️‍🔥+12",
		"── 💶 *NACHZAHLUNG* ──",
		"2 € je Absage über den Anwesenheiten (gefehlt − da)",
		"💶 *Nele* – 38 € (31x gefehlt, 12x da → 19 zu viel)",
		"💶 *Maximilian-Josef* – 6 € (23x gefehlt, 20x da → 3 zu viel)",
		"*Summe:* 44 € für die Kasse",
		"⚠️ *Nele* – 45€ (9x in Folge gefehlt)",
		"🤖🍺 *Automatisch erstellt vom Zumba-Bot*",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Text enthält %q nicht:\n%s", want, text)
		}
	}
	for _, nicht := range []string{"*Börni* –", "*Chris* –", "Zwischenstand"} {
		if strings.Contains(text, nicht) {
			t.Errorf("Text enthält %q:\n%s", nicht, text)
		}
	}
	// Höchster Betrag zuerst.
	if strings.Index(text, "*Nele* – 38") > strings.Index(text, "*Maximilian-Josef* – 6") {
		t.Error("Nachzahler nicht nach Betrag sortiert")
	}
}

// Mitten im Jahr (Bot-Test) ist es derselbe Bericht mit den Daten bis zum
// Stichtag – ohne eigenen Hinweis.
func TestBuildYearlyNiemandZahltUndMittenImJahr(t *testing.T) {
	rows := []store.Stat{{Name: "Anna", Attendance: 30, Away: 1, Percent: 96.77, Streak: 3}}
	text := BuildYearly(jahr2026, rows, "", time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC), nil)
	if !strings.Contains(text, "_Niemand muss nachzahlen_ 🎉") {
		t.Errorf("Niemand-Zeile fehlt:\n%s", text)
	}
	if !strings.Contains(text, "🎆 *JAHRESBERICHT 2026* 🎆") || strings.Contains(text, "Zwischenstand") {
		t.Errorf("Kopf mitten im Jahr:\n%s", text)
	}
	if leer := BuildYearly(jahr2026, nil, "", abschluss, nil); !strings.Contains(leer, "_Keine Daten._") {
		t.Errorf("Leer-Text:\n%s", leer)
	}
}

// Jedes Jahres-Design zeigt je Mitglied alle Infos – Rang, Name, Quote,
// da/weg, Serie mit Zahl und die Nachzahlung – sowie Emblem und Bot.
func TestAlleJahresDesignsZeigenAlles(t *testing.T) {
	entries := []penalty.Entry{
		{Name: "Nele", Betrag: 45, Tage: 9, Art: penalty.ArtFehltage, Status: penalty.StatusOffen},
	}
	for _, s := range YearlyCardStyles() {
		html, err := BuildYearlyCardHTML(s.ID, jahr2026, jahresRows(), entries, abschluss, nil)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		for _, r := range jahresRows() {
			for _, want := range []string{r.Name, fmtNum(r.Percent), fmt.Sprint(r.Attendance), fmt.Sprint(r.Away)} {
				if !strings.Contains(html, want) {
					t.Errorf("%s: %q fehlt", s.ID, want)
				}
			}
		}
		// Nachzahlung je Mitglied nur für den Überhang (Nele 19 zu viel →
		// 38 €, Maximilian-Josef 3 → 6 €); der Geschäftsbericht schreibt
		// "38,00 €".
		for _, betrag := range []string{"38", "6"} {
			if !strings.Contains(html, ">"+betrag+" €") && !strings.Contains(html, " "+betrag+" €") && !strings.Contains(html, ">"+betrag+",00 €") {
				t.Errorf("%s: Nachzahlung %s € fehlt", s.ID, betrag)
			}
		}
		for _, verboten := range []string{">62 €", ">46 €", ">62,00 €"} {
			if strings.Contains(html, verboten) {
				t.Errorf("%s: alte Rechnung (alle Absagen) %q", s.ID, verboten)
			}
		}
		for _, want := range []string{
			"2026", "44", "19", // Jahr, Summe der Nachzahlungen, Überhang
			"12", "9", // Serien mit Zahl
			"45", "9x in Folge gefehlt", // Strafe
			"data:image/png;base64,", "data:image/jpeg;base64,", // Emblem, Bot
			"Automatischer Jahresbericht",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: %q fehlt", s.ID, want)
			}
		}
		mitten, err := BuildYearlyCardHTML(s.ID, jahr2026, jahresRows(), nil, time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC), nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(mitten, "Zwischenstand") || strings.Contains(mitten, "Vorläufige") || !strings.Contains(mitten, "Stand 02.07.2026") {
			t.Errorf("%s: mitten im Jahr ohne Zwischenstand-Hinweis, mit Stichtag", s.ID)
		}

		leer, err := BuildYearlyCardHTML(s.ID, jahr2026, nil, nil, abschluss, nil)
		if err != nil {
			t.Fatalf("%s (leer): %v", s.ID, err)
		}
		for _, want := range []string{"Keine Daten", "Keine offenen Strafen"} {
			if !strings.Contains(leer, want) {
				t.Errorf("%s (leer): %q fehlt", s.ID, want)
			}
		}
	}
}

func TestJahresDesignUnbekanntNimmtStandard(t *testing.T) {
	a, err := BuildYearlyCardHTML("arena", jahr2026, jahresRows(), nil, abschluss, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := BuildYearlyCardHTML(cards.YearlyDefault, jahr2026, jahresRows(), nil, abschluss, nil)
	if a != b {
		t.Error("ein Wochen-Design muss beim Jahresbericht das Standard-Design liefern")
	}
}

// Katalog (Admin-UI) und Templates müssen deckungsgleich sein.
func TestJahresKatalogPasstZuDenTemplates(t *testing.T) {
	katalog := cards.YearlyCatalog()
	styles := YearlyCardStyles()
	if len(katalog) != len(styles) {
		t.Fatalf("Katalog %d Designs, Templates %d", len(katalog), len(styles))
	}
	for i, s := range styles {
		if katalog[i].ID != s.ID || katalog[i].Label != s.Label {
			t.Errorf("Position %d: Katalog %+v, Template %s/%s", i, katalog[i], s.ID, s.Label)
		}
	}
}

func TestKonfettiDeterministisch(t *testing.T) {
	a, b := konfetti("2026", 10), konfetti("2026", 10)
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("Konfetti muss für dasselbe Jahr gleich liegen")
		}
		if a[i].X < 0 || a[i].X >= 100 || a[i].Y < 0 || a[i].Y >= 100 {
			t.Errorf("Schnipsel außerhalb: %+v", a[i])
		}
	}
}
