package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/domain"
	sharedstore "github.com/michael/zumba-shared/store"

	"github.com/michael/zumba-admin-ui/internal/config"
	"github.com/michael/zumba-admin-ui/internal/store"
)

// Stammtischjahre wie gepflegt: 2026 endet am 30.11.2026 (letzter Donnerstag
// 26.11.), 2027 am 30.11.2027 (letzter Donnerstag 25.11.).
var (
	jahr2026 = store.Season{ID: 2, Label: "2026", Period: domain.Period{Start: mustDate("2025-12-01"), End: mustDate("2026-11-30")}}
	jahr2027 = store.Season{ID: 3, Label: "2027", Period: domain.Period{Start: mustDate("2026-12-01"), End: mustDate("2027-11-30")}}
)

func jahresSpy() *spyStore {
	spy := newSpyStore()
	spy.seasons = []store.Season{jahr2027, jahr2026}
	spy.cards = sharedstore.CardSettings{RotationGesetzt: true, Rotation: []string{"arena", "zeitung"}}
	return spy
}

func stelleKartenUhr(t *testing.T, now time.Time) {
	t.Helper()
	alt := kartenNow
	kartenNow = func() time.Time { return now }
	t.Cleanup(func() { kartenNow = alt })
}

func getBody(t *testing.T, spy *spyStore, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	New(spy, testCfg(), false).Routes().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: code %d", path, rec.Code)
	}
	return rec.Body.String()
}

// Die Karte nennt den Termin aus den gepflegten Stammtischjahren und das
// Standard-Design, solange nichts gewählt ist.
func TestBildDesignsJahresberichtKarte(t *testing.T) {
	stelleKartenUhr(t, time.Date(2026, 10, 12, 9, 0, 0, 0, time.Local))
	body := getBody(t, jahresSpy(), "/bild-designs")
	for _, want := range []string{
		"<h2>Jahresbericht</h2>",
		"Do., 26. November 2026 · 21:00 · letzter Donnerstag des Stammtischjahres 2026",
		`data-jahr="feuerwerk"`,
		`value="geschaeftsbericht"`,
		"Noch nichts gewählt – es kommt Feuerwerk als Bild.",
		`href="/bot-test?szenario=jahresbericht"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Seite enthält %q nicht", want)
		}
	}
}

// Nach dem letzten Donnerstag (aber noch im alten Jahr) gilt schon der
// Termin des nächsten Jahres.
func TestBildDesignsJahresberichtNaechstesJahr(t *testing.T) {
	stelleKartenUhr(t, time.Date(2026, 11, 27, 9, 0, 0, 0, time.Local))
	body := getBody(t, jahresSpy(), "/bild-designs")
	if !strings.Contains(body, "Do., 25. November 2027 · 21:00 · letzter Donnerstag des Stammtischjahres 2027") {
		t.Error("Termin des Folgejahres fehlt")
	}
}

// In der Woche des Jahresberichts: Vorschau und Warteschlange überspringen
// den Tag, die Einmal-Auswahl ist für ihn gesperrt.
func TestBildDesignsWocheDesJahresberichts(t *testing.T) {
	stelleKartenUhr(t, time.Date(2026, 11, 23, 9, 0, 0, 0, time.Local))
	spy := jahresSpy()
	spy.cards.YearlyStyle = "gala"
	body := getBody(t, spy, "/bild-designs")
	for _, want := range []string{
		`data-kommt="gala"`, "Jahresbericht · Gala",
		"statt des Wochenreports kommt der Jahresbericht",
		`class="queue-date is-next">03.12.`, `>10.12.</span>`, // arena, zeitung nach dem Jahresbericht
		`<span class="badge badge-green">Jahr</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Seite enthält %q nicht", want)
		}
	}
	if strings.Contains(body, `hx-post="/bild-designs/naechster"`) {
		t.Error("Einmal-Auswahl darf am Jahresbericht-Termin nicht angeboten werden")
	}

	rec := postKarten(t, spy, "/bild-designs/naechster", url.Values{"style": {"kassenbon"}})
	if rec.Code != http.StatusConflict || spy.cards.Naechster != nil {
		t.Errorf("Einmal-Auswahl am Jahresbericht-Termin: code %d, %+v", rec.Code, spy.cards.Naechster)
	}
}

func TestBildDesignsJahresberichtSpeichern(t *testing.T) {
	stelleKartenUhr(t, time.Date(2026, 10, 12, 9, 0, 0, 0, time.Local))
	spy := jahresSpy()
	rec := postKarten(t, spy, "/bild-designs/jahresbericht", url.Values{"style": {"konfetti"}, "format": {"text"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d: %s", rec.Code, rec.Body.String())
	}
	if spy.cards.YearlyStyle != "konfetti" || spy.cards.YearlyFormat != "text" {
		t.Errorf("gespeichert: %+v", spy.cards)
	}
	if !strings.Contains(rec.Body.String(), `data-jahr="konfetti"`) || !strings.Contains(rec.Body.String(), "· als Text") {
		t.Error("Region zeigt die neue Wahl nicht")
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "Jahresbericht") {
		t.Errorf("Toast fehlt: %q", rec.Header().Get("HX-Trigger"))
	}

	for _, form := range []url.Values{
		{"style": {"arena"}, "format": {"image"}}, // Wochen-Design
		{"style": {"gala"}, "format": {"pdf"}},
	} {
		spy.cards.YearlyStyle = "konfetti"
		if rec := postKarten(t, spy, "/bild-designs/jahresbericht", form); rec.Code != http.StatusUnprocessableEntity || spy.cards.YearlyStyle != "konfetti" {
			t.Errorf("%v: code %d, gespeichert %+v", form, rec.Code, spy.cards)
		}
	}
}

func TestBotTestSeiteHatDasJahresberichtSzenario(t *testing.T) {
	alt := botTestNow
	botTestNow = func() time.Time { return time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local) }
	t.Cleanup(func() { botTestNow = alt })

	body := getBody(t, jahresSpy(), "/bot-test?szenario=jahresbericht")
	for _, want := range []string{
		`id="sz-jahresbericht"`, `data-for="jahresbericht"`, `name="jahrStyle"`, `value="raketen"`,
		`<option value="2026" selected>2026 · 01.12.2025 – 30.11.2026</option>`,
		`<option value="2027">2027 · 01.12.2026 – 30.11.2027</option>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Seite enthält %q nicht", want)
		}
	}
}

// Das Szenario ruft /yearly-report mit dem letzten Donnerstag des gewählten
// Jahres auf; unbekannte Jahre und Wochen-Designs gehen nicht mit.
func TestBotTestJahresberichtRuftYearlyReport(t *testing.T) {
	var calls []string
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path+"?"+r.URL.RawQuery)
		_, _ = w.Write([]byte(`{"path":"statistik","report":"jahresbericht","style":"gala","season":"2026","date":"2026-11-26","message":"🎆 *JAHRESBERICHT 2026* 🎆","recipient":"1234@g.us","dryRun":true}`))
	}))
	t.Cleanup(bot.Close)
	h := New(jahresSpy(), config.Config{BotURL: bot.URL}, false).Routes()

	body := runBotTest(h, url.Values{"szenario": {"jahresbericht"}, "mode": {"dryrun"}, "format": {"image"}, "jahrStyle": {"gala"}, "jahr": {"2026"}, "date": {"2026-01-01"}, "cardStyle": {"arena"}})
	if len(calls) != 1 || calls[0] != "/yearly-report?dryRun=true&format=image&cardStyle=gala&date=2026-11-26" {
		t.Fatalf("Aufruf = %v", calls)
	}
	for _, want := range []string{"Letzter Donnerstag des Stammtischjahres", "Abschlusstabelle, Nachzahlung, Strafen", "Gala", "nicht gesendet"} {
		if !strings.Contains(body, want) {
			t.Errorf("Antwort enthält %q nicht:\n%s", want, body)
		}
	}

	calls = nil
	runBotTest(h, url.Values{"szenario": {"jahresbericht"}, "mode": {"group"}, "format": {"text"}, "jahrStyle": {"arena"}, "jahr": {"1999&preview=false"}})
	if len(calls) != 1 || calls[0] != "/yearly-report?preview=true&previewTarget=group&format=text" {
		t.Fatalf("Aufruf = %v", calls)
	}
}
