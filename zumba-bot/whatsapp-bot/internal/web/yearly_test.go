package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/domain"
	sharedstore "github.com/michael/zumba-shared/store"
	"github.com/michael/zumba-whatsapp-bot/internal/classifier"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

// season2026 wie in seasons gepflegt: letzter Donnerstag ist der 26.11.2026.
var season2026 = store.Season{ID: 2, Label: "2026", Period: domain.Period{
	Start: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
	End:   time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
}}

var (
	letzterDonnerstag    = time.Date(2026, 11, 26, 21, 0, 0, 0, time.UTC)
	vorletzterDonnerstag = time.Date(2026, 11, 19, 21, 0, 0, 0, time.UTC)
)

// Börni fehlte öfter als er da war: 3 Absagen zu viel → 6 €.
var jahresStats = []store.Stat{
	{Name: "Anna", Attendance: 40, Away: 3, Percent: 93.02, Streak: 6},
	{Name: "Börni", Attendance: 20, Away: 23, Percent: 46.51, Streak: -2},
}

func newYearlyServer(now time.Time) (*Server, *fakeStore, *fakeSender, *fakeCardSettings) {
	s, st, snd := newTestServer(classifier.Invalid, now)
	season := season2026
	st.season = &season
	st.stats = jahresStats
	st.penaltyInput = penaltyFixture()
	cs := &fakeCardSettings{cs: sharedstore.CardSettings{RotationGesetzt: true, Rotation: []string{"arena", "zeitung"}}}
	s.CardSettings = cs
	s.Renderer = &fakeRenderer{}
	s.PreviewJID = "49123@s.whatsapp.net"
	return s, st, snd, cs
}

func postJSON(t *testing.T, s *Server, url string) (int, Outcome, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, httptest.NewRequest("POST", url, nil))
	var out Outcome
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("Antwort kein Outcome: %v\n%s", err, rec.Body.String())
		}
	}
	return rec.Code, out, rec.Body.String()
}

// Derselbe CronJob: am letzten Donnerstag des Jahres geht der Jahresbericht
// raus – standardmäßig als Bild im Feuerwerk-Design, auch wenn der
// Wochenreport als Text läuft. Die Wochen-Warteschlange rückt nicht weiter.
func TestWeeklyAmLetztenDonnerstagSendetJahresbericht(t *testing.T) {
	s, st, snd, cs := newYearlyServer(letzterDonnerstag)
	r := s.Renderer.(*fakeRenderer)

	code, out, body := postJSON(t, s, "/weekly-report")
	if code != http.StatusOK {
		t.Fatalf("code = %d: %s", code, body)
	}
	if out.Report != "jahresbericht" || out.Style != "feuerwerk" || out.Season != "2026" {
		t.Errorf("Outcome = %+v", out)
	}
	if !snd.imageCalled || snd.imageNumber != testGroup || !strings.Contains(snd.imageCaption, "Jahresbericht 2026") {
		t.Errorf("Bild an Gruppe erwartet: %+v", snd)
	}
	if !strings.Contains(r.html, "JAHRESBERICHT") || !strings.Contains(r.html, "3 zu viel") {
		t.Error("gerendert wurde nicht die Jahresbericht-Karte mit Nachzahlung")
	}
	if len(cs.advanced) != 0 {
		t.Errorf("Wochen-Warteschlange darf nicht weiterrücken: %v", cs.advanced)
	}
	if len(st.autoStrafen) != 1 {
		t.Errorf("echter Lauf muss Strafen-Marker festhalten: %v", st.autoStrafen)
	}
	if !strings.Contains(out.Message, "*Börni* – 6 € (23x gefehlt, 20x da → 3 zu viel)") {
		t.Errorf("Text ohne Nachzahlung:\n%s", out.Message)
	}
}

func TestWeeklyVorletzterDonnerstagBleibtWochenreport(t *testing.T) {
	s, _, snd, cs := newYearlyServer(vorletzterDonnerstag)
	code, out, body := postJSON(t, s, "/weekly-report?format=image")
	if code != http.StatusOK {
		t.Fatalf("code = %d: %s", code, body)
	}
	if out.Report != "wochenreport" || out.Style != "arena" {
		t.Errorf("Outcome = %+v", out)
	}
	if strings.Contains(snd.imageCaption, "Jahresbericht") {
		t.Errorf("Jahresbericht am vorletzten Donnerstag: %q", snd.imageCaption)
	}
	if len(cs.advanced) != 1 {
		t.Errorf("Wochenreport rückt die Schlange weiter: %v", cs.advanced)
	}
}

// Design und Format kommen aus dem Admin-UI.
func TestWeeklyJahresberichtNachEinstellung(t *testing.T) {
	s, _, snd, cs := newYearlyServer(letzterDonnerstag)
	cs.cs.YearlyStyle, cs.cs.YearlyFormat = "gala", "text"

	code, out, _ := postJSON(t, s, "/weekly-report?format=image")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if snd.imageCalled || !snd.called || !strings.Contains(snd.text, "JAHRESBERICHT 2026") {
		t.Errorf("Text-Jahresbericht erwartet: %+v", snd)
	}
	if out.Style != "" || out.ImageBase64 != "" {
		t.Errorf("Text-Format darf kein Bild liefern: %+v", out)
	}

	cs.cs.YearlyFormat = ""
	*snd = fakeSender{}
	if _, out, _ := postJSON(t, s, "/weekly-report?dryRun=true"); out.Style != "gala" {
		t.Errorf("gewähltes Design nicht genommen: %+v", out)
	}
	if snd.called || snd.imageCalled {
		t.Error("Dry-Run darf nicht senden")
	}
}

// Simulierter Stichtag im Bot-Test: der letzte Donnerstag zeigt, was dann
// rausginge – ohne zu senden oder zu schreiben.
func TestWeeklyMitDatumLetzterDonnerstagIstDryRunJahresbericht(t *testing.T) {
	s, st, snd, _ := newYearlyServer(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC))
	code, out, _ := postJSON(t, s, "/weekly-report?date=2026-11-26&format=image&cardStyle=arena")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if out.Report != "jahresbericht" || !out.DryRun || out.Style != "feuerwerk" {
		t.Errorf("Outcome = %+v (ein Wochen-Design darf den Jahresbericht nicht ändern)", out)
	}
	if snd.called || snd.imageCalled || len(st.autoStrafen) != 0 {
		t.Errorf("simulierter Stichtag hat gesendet/geschrieben: %+v / %v", snd, st.autoStrafen)
	}
}

// /yearly-report ist nur ein Testweg: ohne Parameter Dry-Run, nie die Gruppe.
func TestYearlyEndpointDryRun(t *testing.T) {
	s, st, snd, _ := newYearlyServer(letzterDonnerstag)
	code, out, body := postJSON(t, s, "/yearly-report")
	if code != http.StatusOK {
		t.Fatalf("code = %d: %s", code, body)
	}
	if !out.DryRun || out.Report != "jahresbericht" || out.ImageBase64 == "" {
		t.Errorf("Outcome = %+v", out)
	}
	if snd.called || snd.imageCalled {
		t.Error("/yearly-report darf ohne Vorschau nichts senden")
	}
	if len(st.autoStrafen) != 0 {
		t.Errorf("Testweg darf keine Marker schreiben: %v", st.autoStrafen)
	}
}

func TestYearlyEndpointVorschau(t *testing.T) {
	s, st, snd, _ := newYearlyServer(letzterDonnerstag)
	code, out, _ := postJSON(t, s, "/yearly-report?preview=true&cardStyle=konfetti")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if !snd.imageCalled || snd.imageNumber != s.PreviewJID || out.PreviewTo != s.PreviewJID || out.Style != "konfetti" {
		t.Errorf("Vorschau an eigene Nummer erwartet: %+v / %+v", snd, out)
	}
	if len(st.autoStrafen) != 0 {
		t.Errorf("Vorschau darf keine Marker schreiben: %v", st.autoStrafen)
	}

	*snd = fakeSender{}
	s.PreviewGroupJID = "120363@g.us"
	if _, out, _ := postJSON(t, s, "/yearly-report?preview=true&previewTarget=group&format=text"); out.PreviewTo != "120363@g.us" || snd.number != "120363@g.us" {
		t.Errorf("Vorschau in die Testgruppe erwartet: %+v / %+v", snd, out)
	}
}

// Ein Stichtag nach heute rechnet mit den Daten bis heute, keine
// zukünftigen Donnerstage.
func TestYearlyEndpointZukunftWirdHeute(t *testing.T) {
	heute := time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
	s, st, _, _ := newYearlyServer(heute)
	code, out, _ := postJSON(t, s, "/yearly-report?date=2026-11-26&format=text")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if got := st.statsAsOf.Format("2006-01-02"); got != "2026-10-08" {
		t.Errorf("Stichtag = %s, will heute", got)
	}
	if out.Date != "2026-10-08" || !strings.Contains(out.Message, "JAHRESBERICHT 2026") {
		t.Errorf("Outcome: date %s\n%s", out.Date, out.Message)
	}
	if code, _, _ := postJSON(t, s, "/yearly-report?date=26.11.2026"); code != http.StatusBadRequest {
		t.Errorf("ungültiges Datum: code %d", code)
	}
}

// Ohne Renderer: der reine Dry-Run zeigt den Fehler, die echte Sendung
// fällt auf Text zurück.
func TestYearlyRenderFehler(t *testing.T) {
	s, _, snd, _ := newYearlyServer(letzterDonnerstag)
	s.Renderer = &fakeRenderer{err: errors.New("chromium weg")}
	if code, _, _ := postJSON(t, s, "/yearly-report"); code != http.StatusBadGateway {
		t.Errorf("Dry-Run mit Render-Fehler: code %d, will 502", code)
	}
	if code, _, _ := postJSON(t, s, "/weekly-report"); code != http.StatusOK {
		t.Fatalf("echter Lauf: code %d", code)
	}
	if !snd.called || !strings.Contains(snd.text, "JAHRESBERICHT") {
		t.Errorf("Text-Fallback an die Gruppe erwartet: %+v", snd)
	}
}

// Wochenreport und Jahresbericht nennen die Rekord-Serien des Jahres samt
// Zeitraum – gerechnet aus denselben Daten wie die Strafen.
func TestBerichteZeigenRekordserien(t *testing.T) {
	s, st, _ := newTestServer(classifier.Invalid, time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	st.penaltyInput = penaltyFixture() // Tester: 5x weg seit 04.12.2025
	code, out, body := postJSON(t, s, "/weekly-report?dryRun=true")
	if code != http.StatusOK {
		t.Fatalf("code = %d: %s", code, body)
	}
	if !strings.Contains(out.Message, "🧊 *Längste Pause des Jahres:* Tester (seit 4.12.25) – 5x") {
		t.Errorf("Wochenreport ohne Rekord-Pause:\n%s", out.Message)
	}

	ys, yst, _, _ := newYearlyServer(letzterDonnerstag)
	yst.penaltyInput = penaltyFixture()
	if _, out, _ := postJSON(t, ys, "/yearly-report?format=text"); !strings.Contains(out.Message, "*Längste Pause des Jahres:* Tester (4.12.25–1.1.26) – 5x") {
		t.Errorf("Jahresbericht ohne Rekord-Pause:\n%s", out.Message)
	}
}
