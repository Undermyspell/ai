package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/penalty"
)

// faelligSpy: Max hat die letzten vier Donnerstage abgesagt und für den
// nächsten schon wieder – dort wird die 5. Absage in Folge zur Strafe.
func faelligSpy() (*spyStore, time.Time) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	last := today
	for last.Weekday() != time.Thursday {
		last = last.AddDate(0, 0, -1)
	}
	spy := newSpyStore()
	for i := 3; i >= 0; i-- {
		_ = spy.InsertAbsence(context.TODO(), "u01", last.AddDate(0, 0, -7*i), nil)
	}
	next := penalty.NextThursday(today)
	_ = spy.InsertAbsence(context.TODO(), "u01", next, nil)
	return spy, next
}

func getPage(t *testing.T, spy *spyStore, path string) string {
	t.Helper()
	srv := New(spy, testCfg(), false).Routes()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: code = %d, want 200", path, rec.Code)
	}
	return rec.Body.String()
}

// Die Kasse zeigt, was am nächsten Donnerstag aus schon eingetragenen
// Absagen fällig wird – ohne es vorab zu persistieren.
func TestStrafenFaelligAmDonnerstag(t *testing.T) {
	spy, _ := faelligSpy()
	body := getPage(t, spy, "/strafen")
	for _, want := range []string{"Am Donnerstag fällig", "5. Absage in Folge", "25 €"} {
		if !strings.Contains(body, want) {
			t.Errorf("Kasse enthält %q nicht", want)
		}
	}
	if len(spy.strafen) != 0 {
		t.Errorf("Vorschau darf nichts anlegen: %+v", spy.strafen)
	}
}

// Ohne Absagen ist am Donnerstag nichts fällig.
func TestStrafenNichtsFaellig(t *testing.T) {
	body := getPage(t, newSpyStore(), "/strafen")
	if !strings.Contains(body, "erreicht keine Serie die Strafgrenze") {
		t.Error("Hinweis „nichts fällig“ fehlt")
	}
}

// Die Übersicht begrüßt, zeigt den nächsten Donnerstag mit Absage-Knopf und
// – wenn die Vorschau genau diesen Donnerstag meint – die fällige Strafe.
func TestDashboardNaechsterDonnerstag(t *testing.T) {
	spy, _ := faelligSpy()
	body := getPage(t, spy, "/dashboard")
	for _, want := range []string{"<h1>Servus</h1>", "Absage eintragen", "1 abgemeldet: Max"} {
		if time.Now().Weekday() == time.Thursday && want == "1 abgemeldet: Max" {
			continue // heute ist Stammtisch: abgesagt ist für nächste Woche
		}
		if !strings.Contains(body, want) {
			t.Errorf("Übersicht enthält %q nicht", want)
		}
	}
	if time.Now().Weekday() != time.Thursday && !strings.Contains(body, "5. Absage in Folge → 25 € am Donnerstag") {
		t.Error("fällige Strafe fehlt im Banner")
	}
}
