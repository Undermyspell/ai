// Package vorschau baut das Vorschaubild für Link-Vorschauen (Open Graph):
// teilt jemand den Wrapped-Link in WhatsApp, zeigt die App daraus eine
// Karte mit Bild, Titel und Beschreibung – wie bei Spotify Wrapped. Das
// Bild (1200×630, Gala-Stil) zeichnet der renderer-service aus HTML; hier
// wird es als JPEG gespeichert, damit es klein bleibt (WhatsApp lädt große
// Vorschaubilder nicht).
package vorschau

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Breite und Höhe der Karte – das übliche Open-Graph-Format.
const (
	Breite = 1200
	Hoehe  = 630
)

//go:embed karte.tmpl
var karteSrc string

//go:embed assets/anton-latin.woff2
var antonWoff2 []byte

//go:embed assets/playfair-latin.woff2
var playfairWoff2 []byte

var karte = template.Must(template.New("karte").Parse(karteSrc))

// Daten sind die Zahlen auf der Karte. Namen kommen bewusst nicht drauf –
// die Vorschau soll neugierig machen, die Auflösung steht im Wrapped.
type Daten struct {
	Year        string
	Donnerstage int
	Besuche     int
	Kasse       int
}

// Generator rendert die Karte über den renderer-service und hält das
// Ergebnis, bis sich die Daten ändern.
type Generator struct {
	rendererURL string
	logo        []byte // PNG des Emblems
	http        *http.Client

	mu      sync.Mutex
	key     Daten
	jpeg    []byte
	hatBild bool
}

// New liefert einen Generator; ohne rendererURL gibt es kein Bild (Fehler).
func New(rendererURL string, logoPNG []byte) *Generator {
	return &Generator{
		rendererURL: strings.TrimRight(rendererURL, "/"),
		logo:        logoPNG,
		http:        &http.Client{Timeout: 45 * time.Second},
	}
}

// ErrKeinRenderer: RENDERER_URL ist nicht gesetzt.
var ErrKeinRenderer = errors.New("kein renderer-service konfiguriert (RENDERER_URL)")

// JPEG liefert das Vorschaubild zu d – aus dem Cache, solange d gleich bleibt.
func (g *Generator) JPEG(ctx context.Context, d Daten) ([]byte, error) {
	if g == nil || g.rendererURL == "" {
		return nil, ErrKeinRenderer
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.hatBild && g.key == d {
		return g.jpeg, nil
	}
	html, err := HTML(d, g.logo)
	if err != nil {
		return nil, err
	}
	pngBytes, err := g.render(ctx, html)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, fmt.Errorf("PNG vom Renderer: %w", err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
		return nil, fmt.Errorf("JPEG: %w", err)
	}
	g.key, g.jpeg, g.hatBild = d, buf.Bytes(), true
	return g.jpeg, nil
}

// HTML ist die selbstständige Karte (Schriften und Emblem eingebettet – der
// Renderer hat keinen Netzzugriff).
func HTML(d Daten, logoPNG []byte) (string, error) {
	data := struct {
		Daten
		Anton, Playfair, Logo template.URL
	}{
		Daten:    d,
		Anton:    template.URL("data:font/woff2;base64," + base64.StdEncoding.EncodeToString(antonWoff2)),
		Playfair: template.URL("data:font/woff2;base64," + base64.StdEncoding.EncodeToString(playfairWoff2)),
		Logo:     template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG)),
	}
	var buf bytes.Buffer
	if err := karte.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("Vorschau-Template: %w", err)
	}
	return buf.String(), nil
}

func (g *Generator) render(ctx context.Context, html string) ([]byte, error) {
	body, err := json.Marshal(map[string]any{"html": html, "width": Breite, "scale": 1})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.rendererURL+"/render", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("renderer: %w", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("renderer: status %d: %.200s", resp.StatusCode, out)
	}
	return out, nil
}
