package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/michael/zumba-shared/cards"
	"github.com/michael/zumba-shared/penalty"
	"github.com/michael/zumba-whatsapp-bot/internal/report"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

// yearly.go: der Jahresbericht. Er kommt am letzten Donnerstag des
// Stammtischjahres (laut seasons) statt des Wochenreports – über denselben
// CronJob, handleWeekly reicht an runYearly weiter. POST /yearly-report ist
// der Testweg des Admin-UI (Bot-Test): Dry-Run oder Vorschau, nie die Gruppe.

// yearlyRun beschreibt einen Lauf des Jahresberichts.
type yearlyRun struct {
	season store.Season
	asOf   time.Time
	// send: an die Stammtisch-Gruppe (nur aus dem Wochenreport-CronJob).
	send bool
	// previewTo: Vorschau-Ziel (eigene Nummer oder Testgruppe; leer = keine).
	previewTo string
	// style/format: ausdrückliche Wahl des Testlaufs; leer oder unbekannt =
	// die Einstellung aus dem Admin-UI (Standard: Feuerwerk als Bild).
	style, format string
}

// handleYearly berechnet den Jahresbericht für den Bot-Test. ?date= ist der
// Stichtag (Standard heute, nie später als heute) und bestimmt das
// Stammtischjahr; gerechnet wird mit den Daten bis zum Stichtag.
// ?preview=true[&previewTarget=group]
// schickt ihn an die Vorschau-Nummer bzw. die Testgruppe, sonst ist es ein
// Dry-Run. ?format=image|text und ?cardStyle= überschreiben die Einstellung
// aus dem Admin-UI. Geschrieben wird nichts (keine Strafen-Marker).
func (s *Server) handleYearly(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	asOf := s.today()
	if ds := q.Get("date"); ds != "" {
		d, err := time.ParseInLocation("2006-01-02", ds, s.location)
		if err != nil {
			http.Error(w, "ungültiges date (YYYY-MM-DD)", http.StatusBadRequest)
			return
		}
		// Zukünftige Donnerstage zählen nicht als verpasst: über heute hinaus
		// gibt es nichts zu rechnen.
		if d.Before(asOf) {
			asOf = d
		}
	}
	season, err := s.store.SeasonAt(r.Context(), asOf)
	if err != nil {
		http.Error(w, "Stammtischjahr: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.runYearly(w, r, yearlyRun{
		season: season, asOf: asOf,
		previewTo: s.previewTarget(q),
		style:     q.Get("cardStyle"),
		format:    q.Get("format"),
	})
}

// runYearly rechnet, rendert und verschickt den Jahresbericht und antwortet
// mit dem Outcome. Neue Fehltage-Strafen werden nur beim echten Versand
// festgehalten – wie beim Wochenreport, den er an diesem Donnerstag ersetzt.
func (s *Server) runYearly(w http.ResponseWriter, r *http.Request, y yearlyRun) {
	ctx := r.Context()
	stats, err := s.store.UserStats(ctx, y.season, y.asOf)
	if err != nil {
		// Kein leerer Bericht an die Gruppe; der CronJob darf es nochmal versuchen.
		log.Printf("⚠️  Jahresbericht %s: UserStats: %v", y.season.Label, err)
		http.Error(w, "Statistik: "+err.Error(), http.StatusBadGateway)
		return
	}
	entries, rek, perr := s.penalties(ctx, y.season, y.asOf, y.send)
	text := report.BuildYearly(y.season, stats, strafenBlock(entries, perr, y.asOf), y.asOf, rek)

	// Design und Format: ausdrückliche Testwahl, sonst Admin-UI. Ohne
	// Einstellungen (DB-Fehler) gelten die Standardwerte.
	cs, _ := s.cardSettings(ctx)
	style := y.style
	if !cards.KnownYearly(style) {
		style = cards.YearlyStyle(cs.YearlyStyle)
	}
	format := y.format
	if format != cards.FormatImage && format != cards.FormatText {
		format = cards.YearlyFormat(cs.YearlyFormat)
	}

	out := Outcome{
		Path: "statistik", Report: "jahresbericht", Message: text,
		Recipient: s.groupJID, DryRun: !y.send, Season: y.season.Label,
		Date: y.asOf.Format("2006-01-02"),
	}
	var png []byte
	if format == cards.FormatImage {
		log.Printf("🎆 Jahresbericht-Design: %s", style)
		png, err = s.renderYearlyCard(r, style, y, stats, entries, rek)
		if err != nil {
			// Reiner Dry-Run (Admin-UI): Fehler zeigen. Echt/Vorschau: Text.
			if !y.send && y.previewTo == "" {
				http.Error(w, "Bild-Rendering fehlgeschlagen: "+err.Error(), http.StatusBadGateway)
				return
			}
			log.Printf("⚠️  Bild-Karte(Jahresbericht): %v – Fallback auf Text", err)
			png = nil
		} else {
			out.ImageBase64 = base64.StdEncoding.EncodeToString(png)
			out.Style = style
		}
	}

	caption := fmt.Sprintf("🎆 Automatischer Jahresbericht %s · Stand %s", y.season.Label, y.asOf.Format("02.01.2006"))
	if y.send {
		if err := s.deliver(ctx, s.groupJID, caption, png, text); err != nil {
			log.Printf("⚠️  Jahresbericht-Versand(%s): %v", s.groupJID, err)
		} else {
			log.Printf("🎆 Jahresbericht %s gesendet an %s", y.season.Label, s.groupJID)
		}
	}
	if y.previewTo != "" {
		if err := s.deliver(ctx, y.previewTo, caption, png, text); err != nil {
			log.Printf("⚠️  Vorschau-Versand(%s): %v", y.previewTo, err)
		} else {
			out.PreviewTo = y.previewTo
			out.DryRun = false
			log.Printf("📱 Jahresbericht-Vorschau gesendet an %s", y.previewTo)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// renderYearlyCard rendert die Karte des Jahresberichts (Fehler ohne
// Renderer, siehe renderCardStyled).
func (s *Server) renderYearlyCard(r *http.Request, style string, y yearlyRun, stats []store.Stat, entries []penalty.Entry, rek *report.Rekorde) ([]byte, error) {
	if s.Renderer == nil {
		return nil, fmt.Errorf("kein Renderer konfiguriert (RENDERER_URL)")
	}
	html, err := report.BuildYearlyCardHTML(style, y.season, stats, entries, y.asOf, rek)
	if err != nil {
		return nil, err
	}
	return s.Renderer.PNG(r.Context(), html, report.CardWidth)
}
