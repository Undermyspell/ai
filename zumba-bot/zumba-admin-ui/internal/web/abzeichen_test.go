package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/achievements"
	"github.com/michael/zumba-shared/domain"

	"github.com/michael/zumba-admin-ui/internal/store"
)

// abzMock ist der Mock-Store mit Testdaten (15 Mitglieder, Absagen,
// Sperrtage) für ein laufendes Jahr rund um heute plus ein abgeschlossenes
// Vorjahr – der Spy-Store kennt keine Rangliste.
func abzMock() (*store.Mock, store.Season, store.Season) {
	today := domain.DateOnly(time.Now())
	cur := store.Season{ID: 2, Label: "lauf", Period: domain.Period{Start: today.AddDate(0, -8, 0), End: today.AddDate(0, 4, 0)}}
	prev := store.Season{ID: 1, Label: "vorjahr", Period: domain.Period{Start: cur.Start.AddDate(-1, 0, 0), End: cur.Start.AddDate(0, 0, -1)}}
	return store.NewMock(cur, []store.Season{cur, prev}), cur, prev
}

func abzPage(t *testing.T, path string) (string, int) {
	t.Helper()
	m, _, _ := abzMock()
	rec := httptest.NewRecorder()
	New(m, testCfg(), true).Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Body.String(), rec.Code
}

func okPage(t *testing.T, path string) string {
	t.Helper()
	body, code := abzPage(t, path)
	if code != http.StatusOK {
		t.Fatalf("%s: code = %d, want 200", path, code)
	}
	return body
}

func TestAbzeichenOverview(t *testing.T) {
	body := okPage(t, "/abzeichen")
	for _, want := range []string{"badge-svg", "Alle Abzeichen erklärt", `href="/abzeichen/u01"`} {
		if !strings.Contains(body, want) {
			t.Errorf("Übersicht ohne %q", want)
		}
	}
	// Reiter der Runde: Abzeichen ist aktiv, erklärt daneben.
	if !strings.Contains(body, `href="/abzeichen/erklaert"`) {
		t.Error("Reiter „Abzeichen erklärt“ fehlt")
	}
}

func TestAbzeichenMember(t *testing.T) {
	body := okPage(t, "/abzeichen/u01")
	if got := strings.Count(body, `<article class="abz-item`); got != len(achievements.Catalog) {
		t.Errorf("%d Abzeichen-Karten, erwartet %d", got, len(achievements.Catalog))
	}
	if !strings.Contains(body, "/members/u01") {
		t.Error("Link zur Mitgliederseite fehlt")
	}
	// Jede Karte braucht eindeutige SVG-IDs – sonst greifen Clip und Filter
	// der falschen Karte.
	if strings.Count(body, `id="bc-u01-strichliste"`) != 1 {
		t.Error("Clip-ID nicht eindeutig")
	}
}

func TestAbzeichenUnknownMember(t *testing.T) {
	if _, code := abzPage(t, "/abzeichen/gibtsnicht"); code != http.StatusNotFound {
		t.Fatalf("code = %d, erwartet 404", code)
	}
}

func TestAbzeichenErklaert(t *testing.T) {
	body := okPage(t, "/abzeichen/erklaert")
	for _, d := range achievements.Catalog {
		if !strings.Contains(body, d.Name) && !strings.Contains(body, strings.ReplaceAll(d.Name, "’", "&#39;")) {
			t.Errorf("Erklärung ohne %q", d.Name)
		}
	}
	for _, want := range []string{"am Jahresende", "sofort", "Lorbeerkranz"} {
		if !strings.Contains(body, want) {
			t.Errorf("Erklärung ohne %q", want)
		}
	}
}

// Der Jahres-Umschalter wirkt: ?jahr= wählt das Jahr, Links behalten es,
// und ein abgeschlossenes Jahr vergibt auch die Jahresend-Abzeichen.
func TestAbzeichenSeasonSwitch(t *testing.T) {
	running := okPage(t, "/abzeichen/u01")
	if !strings.Contains(running, "Wertung am Jahresende") {
		t.Error("laufendes Jahr ohne Hinweis auf die Jahreswertung")
	}
	body := okPage(t, "/abzeichen/u01?jahr=vorjahr")
	if strings.Contains(body, "Wertung am Jahresende") {
		t.Error("abgeschlossenes Jahr wartet noch auf die Jahreswertung")
	}
	if !strings.Contains(body, "/abzeichen?jahr=vorjahr") {
		t.Error("Rückweg ohne ?jahr=")
	}
}

// Ansicht „Nach Abzeichen“: alle Abzeichen mit Trägern, Links zum Mitglied,
// Jahr bleibt erhalten; Karten der Mitgliederseite verlinken dorthin.
func TestAbzeichenByBadge(t *testing.T) {
	body := okPage(t, "/abzeichen?jahr=vorjahr&ansicht=abzeichen")
	if got := strings.Count(body, `<article class="card abz-badge-row"`); got != len(achievements.Catalog) {
		t.Errorf("%d Abzeichen-Zeilen, erwartet %d", got, len(achievements.Catalog))
	}
	if !strings.Contains(body, `class="abz-holder`) || !strings.Contains(body, `href="/abzeichen/u01?jahr=vorjahr"`) {
		t.Error("keine Träger mit Link zum Mitglied (inkl. Jahr)")
	}
	if !strings.Contains(body, `id="abz-strichliste"`) {
		t.Error("Sprungmarke je Abzeichen fehlt")
	}
	member := okPage(t, "/abzeichen/u01?jahr=vorjahr")
	if !strings.Contains(member, `/abzeichen?jahr=vorjahr&amp;ansicht=abzeichen#abz-strichliste`) {
		t.Error("Mitgliederkarte verlinkt nicht auf die Abzeichen-Ansicht")
	}
}

// Das Vorjahr kommt an: im laufenden Jahr vergleichen Titelverteidiger und
// Urgestein mit dem Vorjahr, im ältesten Jahr gibt es keins.
func TestAbzeichenUsesPreviousSeason(t *testing.T) {
	cur := okPage(t, "/abzeichen/u01")
	if !strings.Contains(cur, "Vorjahr Platz") {
		t.Error("laufendes Jahr ohne Vorjahres-Vergleich")
	}
	old := okPage(t, "/abzeichen/u01?jahr=vorjahr")
	if !strings.Contains(old, "im Vorjahr nicht dabei") {
		t.Error("ältestes Jahr kennt ein Vorjahr")
	}
}
