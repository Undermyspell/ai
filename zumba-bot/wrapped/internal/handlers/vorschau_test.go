package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/michael/stammtisch-wrapped/internal/vorschau"
)

// Hinter dem Tunnel (https, öffentlicher Host) zeigen die Open-Graph-Tags
// absolute Adressen dieses Hosts – daraus baut WhatsApp die Vorschau.
func TestOpenGraphMitOeffentlicherAdresse(t *testing.T) {
	h := NewWrappedHandler(nil) // Mock-Daten
	for _, pfad := range []string{"/", "/2026"} {
		req := httptest.NewRequest("GET", pfad, nil)
		req.Host = "abc.ngrok-free.app"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		if pfad == "/" {
			h.HandleIndex(rec, req)
		} else {
			h.Handle2026(rec, req)
		}
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code %d", pfad, rec.Code)
		}
		for _, want := range []string{
			`property="og:title" content="Stammtisch Wrapped 2026`,
			`property="og:url" content="https://abc.ngrok-free.app/2026"`,
			`property="og:image" content="https://abc.ngrok-free.app/2026/vorschau.jpg?v=2026-`,
			`name="twitter:card" content="summary_large_image"`,
			`property="og:description" content="`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: %q fehlt", pfad, want)
			}
		}
	}
}

// Ohne Renderer gibt es kein gezeichnetes Bild – dann das Emblem.
func TestVorschauOhneRendererZeigtEmblem(t *testing.T) {
	h := NewWrappedHandler(nil)
	h.Vorschau = vorschau.New("", nil)
	rec := httptest.NewRecorder()
	h.HandleVorschau(rec, httptest.NewRequest("GET", "/2026/vorschau.jpg", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/static/img/logo.png" {
		t.Errorf("code %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVorschauKarteHTML(t *testing.T) {
	html, err := vorschau.HTML(vorschau.Daten{Year: "2026", Donnerstage: 48, Besuche: 395, Kasse: 304}, []byte{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{">2026<", ">48<", ">395<", ">304 €<", "data:font/woff2;base64,", "data:image/png;base64,", "Die Goldene Halbe"} {
		if !strings.Contains(html, want) {
			t.Errorf("Karte: %q fehlt", want)
		}
	}
}
