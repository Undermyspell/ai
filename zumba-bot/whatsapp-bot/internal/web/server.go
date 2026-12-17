// Package web bildet die Verzweigungslogik des n8n-"Zumba"-Workflows ab:
// ein Webhook empfängt Evolution-Events und löst entweder den Statistik- oder
// den Klassifizierungs-Pfad aus.
package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/michael/zumba-shared/achievements"
	"github.com/michael/zumba-shared/cards"
	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
	"github.com/michael/zumba-shared/serien"
	sharedstore "github.com/michael/zumba-shared/store"
	"github.com/michael/zumba-whatsapp-bot/internal/classifier"
	"github.com/michael/zumba-whatsapp-bot/internal/evolution"
	"github.com/michael/zumba-whatsapp-bot/internal/report"
	"github.com/michael/zumba-whatsapp-bot/internal/shadow"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
	"github.com/michael/zumba-whatsapp-bot/internal/tracestore"
)

// Classifier klassifiziert eine Nachricht (entkoppelt für Tests).
type Classifier interface {
	Classify(ctx context.Context, message string) (classifier.Classification, error)
}

// Sender verschickt WhatsApp-Nachrichten (entkoppelt für Tests).
type Sender interface {
	SendText(ctx context.Context, number, text string) error
	SendImage(ctx context.Context, number, caption string, png []byte) error
}

// Renderer rendert HTML zu einem PNG (renderer-service; nil = Bild-Karte aus).
type Renderer interface {
	PNG(ctx context.Context, html string, width int) ([]byte, error)
}

// Tracer persistiert einen aufgezeichneten Event-Trace (optional, nil = aus)
// und liefert dessen ID.
type Tracer interface {
	Save(ctx context.Context, t tracestore.Trace) (int64, error)
}

// TraceSource liest einen aufgezeichneten Trace samt Roh-Payload (für die
// Nachverarbeitung; nil = POST /replay aus).
type TraceSource interface {
	Get(ctx context.Context, id int64) (tracestore.Trace, error)
}

// MLClassifier ist das eigene Modell (classifier-service): entscheidet, wenn
// das Admin-UI es so einstellt, und protokolliert jede Klassifizierung samt
// dem Label des anderen (RecordAsync arbeitet selbst asynchron/best-effort).
type MLClassifier interface {
	Classify(ctx context.Context, message string) (shadow.Prediction, error)
	RecordAsync(r shadow.Record)
}

// EntscheiderSource liefert, wer entscheidet (gemini | modell; Admin-UI
// /ki-modell) – vor jeder Nachricht gelesen, damit eine Umstellung ohne
// Neustart greift.
type EntscheiderSource interface {
	ClassifierEntscheider(ctx context.Context) (string, error)
}

type Server struct {
	store      store.Store
	classifier Classifier
	sender     Sender
	groupJID   string
	location   *time.Location

	// Now ist überschreibbar für Tests (Donnerstag-Prüfung / Tagesdatum).
	Now func() time.Time

	// Tracer zeichnet Gruppen-/Donnerstag-Events auf (von main gesetzt; nil = aus).
	Tracer Tracer

	// Traces liest aufgezeichnete Events für POST /replay (von main gesetzt;
	// nil = Nachverarbeitung aus).
	Traces TraceSource

	// PreviewJID ist das Ziel des "Vorschau"-Modus der Bot-Test-Seite (von main
	// gesetzt; leer = Vorschau aus).
	PreviewJID string

	// ML ist das eigene Modell (von main gesetzt; nil = aus, dann entscheidet
	// immer Gemini und nichts wird protokolliert).
	ML MLClassifier

	// Entscheider liefert, wer entscheidet (von main gesetzt; nil = Gemini).
	Entscheider EntscheiderSource

	// Renderer rendert die Statistik-Bild-Karte (von main gesetzt; nil = aus).
	Renderer Renderer

	// StatsFormat steuert die Antwort auf "statistik" in der Gruppe:
	// "image" schickt die PNG-Karte (Fallback Text), sonst Text.
	StatsFormat string

	// Cards ist die Rotation aus CARD_STYLES (von main gesetzt; Nullwert =
	// immer das Live-Design). Sie gilt nur, solange CardSettings nichts
	// liefert – ohne DB-Einstellungen oder wenn die DB nicht antwortet.
	Cards report.CardRotation

	// CardSettings liefert die im Admin-UI gepflegten Bild-Designs
	// (Warteschlange und Einmal-Auswahl für den nächsten Wochenreport); vor
	// jeder Karte gelesen, damit eine Änderung ohne Neustart greift. Nach dem
	// Versand eines Wochenreports rückt der Bot die Schlange darüber weiter.
	// nil = nur Cards.
	CardSettings CardSettingsSource

	// WirtJID ist die WhatsApp-Nummer des Wirts, der in der Bitte, den Tisch
	// freizuhalten, markiert wird (von main gesetzt, aus WIRT_JID; leer =
	// niemand wird markiert).
	WirtJID string

	// Sperrtage sagt, ob heute kein Stammtisch ist – dann entfällt die
	// Tisch-Erinnerung (von main gesetzt; nil = keine Prüfung).
	Sperrtage SperrtagSource

	// Wirt hält Einstellungen und Tagesstand der Tisch-Erinnerung (Versand
	// an/aus, Modell, vorgenerierter KI-Text; von main gesetzt). nil = es
	// gibt nur die Standardnachricht und keinen Schalter.
	Wirt WirtStore

	// WirtText schreibt den KI-Text der Tisch-Erinnerung (von main gesetzt;
	// nil = kein KI-Text).
	WirtText WirtTexter

	// WirtModel ist das Modell für den KI-Text, solange im Admin-UI keines
	// gewählt ist (von main gesetzt).
	WirtModel string

	// WirtAusweich liefert Haupt- und Fallback-Modell des Klassifikators:
	// sie schreiben den KI-Text, wenn das dafür gewählte Modell nicht
	// antwortet (von main gesetzt; nil = kein Ausweichen).
	WirtAusweich classifier.ModelSource

	// PreviewGroupJID ist eine Testgruppe als zweites Vorschau-Ziel (von main
	// gesetzt, aus PREVIEW_GROUP_JID). Sie ist das Ziel bei
	// ?previewTarget=group, sonst geht die Vorschau an PreviewJID. Die
	// Tisch-Erinnerung markiert in beiden Fällen PreviewJID.
	PreviewGroupJID string
}

// CardSettingsSource liefert die Bild-Design-Einstellungen und hält den
// gesendeten Wochenreport fest.
type CardSettingsSource interface {
	CardSettings(ctx context.Context) (sharedstore.CardSettings, error)
	AdvanceCardQueue(ctx context.Context, tag time.Time, style string, fest bool) error
}

// cardSettings liest die Einstellungen aus dem Admin-UI; ok=false heißt: es
// gilt nur CARD_STYLES (keine Quelle oder DB-Fehler).
func (s *Server) cardSettings(ctx context.Context) (sharedstore.CardSettings, bool) {
	if s.CardSettings == nil {
		return sharedstore.CardSettings{}, false
	}
	cs, err := s.CardSettings.CardSettings(ctx)
	if err != nil {
		log.Printf("⚠️  card_settings: %v – Rotation aus CARD_STYLES", err)
		return sharedstore.CardSettings{}, false
	}
	return cs, true
}

// cardRotation ist die Auswahl für die "statistik" auf Zuruf: die
// Warteschlange aus dem Admin-UI (als Menge), sonst CARD_STYLES.
func (s *Server) cardRotation(ctx context.Context) report.CardRotation {
	if cs, ok := s.cardSettings(ctx); ok && cs.RotationGesetzt {
		return report.NewCardRotation(cs.Rotation)
	}
	return s.Cards
}

// weeklyCard ist das Design des Wochenreports am Tag asOf samt Quelle
// (cards.Quelle…; "" = Datumsrechnung über CARD_STYLES, dann rückt nichts
// weiter). Mit gespeicherter Warteschlange kommt deren oberstes Design.
func (s *Server) weeklyCard(ctx context.Context, asOf time.Time) (style, quelle string) {
	cs, ok := s.cardSettings(ctx)
	if !ok {
		return s.Cards.ForWeek(asOf), ""
	}
	var next *cards.Next
	if cs.Naechster != nil {
		next = &cards.Next{Tag: cs.Naechster.Tag, Style: cs.Naechster.Style}
	}
	var last *cards.Last
	if cs.Zuletzt != nil {
		last = &cards.Last{Tag: cs.Zuletzt.Tag, Style: cs.Zuletzt.Style}
	}
	if !cs.RotationGesetzt {
		// Noch keine Schlange gespeichert: CARD_STYLES per Datumsrechnung,
		// Einmal-Auswahl und Wiederholung gelten trotzdem.
		if style, quelle := cards.ForQueue(nil, next, last, asOf); quelle != cards.QuelleSchlange {
			return style, quelle
		}
		return s.Cards.ForWeek(asOf), ""
	}
	return cards.ForQueue(cs.Rotation, next, last, asOf)
}

func New(st store.Store, cl Classifier, snd Sender, groupJID string, loc *time.Location) *Server {
	return &Server{
		store:      st,
		classifier: cl,
		sender:     snd,
		groupJID:   groupJID,
		location:   loc,
		Now:        time.Now,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook/whatsapp", s.handleWebhook)
	mux.HandleFunc("POST /test", s.handleTest)
	// Aufgezeichnetes Event nochmal verarbeiten (Admin-UI, Verlauf). Die
	// Payload kommt aus bot_trace, gesendet wird nichts.
	mux.HandleFunc("POST /replay", s.handleReplay)
	mux.HandleFunc("POST /weekly-report", s.handleWeekly)
	// Jahresbericht zum Testen (Bot-Test): nur Dry-Run oder Vorschau, nie an
	// die Gruppe – echt geht er über /weekly-report am letzten Donnerstag.
	mux.HandleFunc("POST /yearly-report", s.handleYearly)
	// Nachricht an die eigene Vorschau-Nummer (Admin-UI schickt sich die
	// öffentlichen Tunnel-Adressen aufs Handy). Empfänger ist fest PREVIEW_JID.
	mux.HandleFunc("POST /notify", s.handleNotify)
	// Bitte an den Wirt, den Tisch freizuhalten (CronJob donnerstags 16 Uhr
	// mit ?send=true; sonst Dry-Run/Vorschau).
	mux.HandleFunc("POST /wirt-reminder", s.handleWirtReminder)
	// KI-Text der Erinnerung für heute vorgenerieren (CronJob donnerstags
	// 10 Uhr) – bis 16 Uhr im Admin-UI einsehbar und ablehnbar.
	mux.HandleFunc("POST /wirt-reminder/generate", s.handleWirtGenerate)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

// Outcome beschreibt das Ergebnis eines Webhook-/Test-Durchlaufs.
type Outcome struct {
	Path           string `json:"path"`           // "statistik" | "classify" | "ignored"
	Classification string `json:"classification"` // "true"|"false"|"invalid"
	Action         string `json:"action"`         // marked_absent|marked_present|would_mark_absent|would_mark_present|none
	Message        string `json:"message"`        // Statistik-Text bzw. Eingabe-Text
	Recipient      string `json:"recipient"`
	Date           string `json:"date"`
	UserID         string `json:"userId"`
	Reason         string `json:"reason"`
	DecidedBy      string `json:"decidedBy,omitempty"` // gemini | modell – wer klassifiziert hat
	DryRun         bool   `json:"dryRun"`              // true: nichts gesendet/geschrieben, nur berechnet
	PreviewTo      string `json:"previewTo,omitempty"` // gesetzt: Nachricht wurde als Vorschau an diese Nummer geschickt
	TraceID        int64  `json:"traceId,omitempty"`   // gesetzt: Durchlauf wurde als dieser Trace aufgezeichnet (nur /replay)

	// Nur /weekly-report und /yearly-report: welcher Bericht es ist
	// ("wochenreport" | "jahresbericht" – am letzten Donnerstag des
	// Stammtischjahres kommt der Jahresbericht), welches Bild-Design er hat
	// (leer = Text) und für welches Stammtischjahr er gilt.
	Report string `json:"report,omitempty"`
	Style  string `json:"style,omitempty"`
	Season string `json:"season,omitempty"`

	// ImageBase64 ist die als PNG gerenderte Statistik-Karte (nur bei
	// ?format=image; base64 ohne data:-Präfix).
	ImageBase64 string `json:"imageBase64,omitempty"`

	// stats/penalties sind die bereits berechneten Daten des Statistik-Pfads
	// (nur intern, für alternative Render-Styles und die Bild-Karte der
	// Testseite – erspart doppelte Queries).
	stats     []store.Stat
	penalties []penalty.Entry
	rekorde   *report.Rekorde
}

// run verarbeitet ein Event und protokolliert jeden Entscheidungspunkt im
// Recorder. bypassGuards überspringt die Donnerstag-/Gruppen-Prüfung (Test-Pfad).
// dryRun berechnet das Ergebnis, ohne zu senden oder in die DB zu schreiben.
// asOf ist der (ggf. simulierte) Verarbeitungstag – im echten Betrieb heute.
func (s *Server) run(ctx context.Context, ev evolution.WebhookEvent, bypassGuards, dryRun bool, asOf time.Time, recs ...*tracestore.Recorder) Outcome {
	o := runOpts{bypassGuards: bypassGuards, dryRun: dryRun, asOf: asOf}
	if len(recs) > 0 {
		o.rec = recs[0]
	}
	return s.process(ctx, ev, o)
}

// runOpts steuert einen Durchlauf (siehe run).
type runOpts struct {
	bypassGuards, dryRun bool
	asOf                 time.Time
	rec                  *tracestore.Recorder
	// replay: Nachverarbeitung eines aufgezeichneten Events – ins
	// ML-Protokoll nur, wenn die Nachricht dort am Tag noch fehlt.
	replay bool
}

func (s *Server) process(ctx context.Context, ev evolution.WebhookEvent, o runOpts) Outcome {
	bypassGuards, dryRun, asOf := o.bypassGuards, o.dryRun, o.asOf
	rec := o.rec
	if rec == nil {
		rec = tracestore.NewRecorder()
	}
	msg := ev.Message()
	rec.Step(tracestore.NodeReceived, tracestore.OutcomeInfo, "Webhook empfangen",
		fmt.Sprintf("%s (%s) · Typ %q", ev.UserName(), ev.UserID(), ev.MessageType()))

	// Verzweigung 1: "statistik"
	if strings.EqualFold(strings.TrimSpace(msg), "statistik") {
		rec.Step(tracestore.NodeCheckStatistik, tracestore.OutcomePass, `"statistik"?`, "ja")
		text, stats, entries, rek := s.runStats(ctx, ev.RemoteJid(), dryRun, asOf, rec)
		return Outcome{Path: "statistik", Message: text, Recipient: ev.RemoteJid(), DryRun: dryRun, stats: stats, penalties: entries, rekorde: rek}
	}
	rec.Step(tracestore.NodeCheckStatistik, tracestore.OutcomeInfo, `"statistik"?`, "nein")

	// Verzweigung 2: Guards (messageType / Gruppe / Donnerstag)
	if !bypassGuards {
		if ev.MessageType() != "conversation" {
			rec.Step(tracestore.NodeGuardType, tracestore.OutcomeFail, "messageType == conversation?", "nein: "+ev.MessageType())
			rec.Step(tracestore.NodeIgnored, tracestore.OutcomeInfo, "Ignoriert", "kein conversation-Event")
			return Outcome{Path: "ignored", Reason: "guard: messageType != conversation"}
		}
		rec.Step(tracestore.NodeGuardType, tracestore.OutcomePass, "messageType == conversation?", "ja")

		if ev.RemoteJid() != s.groupJID {
			rec.Step(tracestore.NodeGuardGroup, tracestore.OutcomeFail, "Zumba-Gruppe?", "nein")
			rec.Step(tracestore.NodeIgnored, tracestore.OutcomeInfo, "Ignoriert", "andere Gruppe/Chat")
			return Outcome{Path: "ignored", Reason: "guard: andere Gruppe"}
		}
		rec.Step(tracestore.NodeGuardGroup, tracestore.OutcomePass, "Zumba-Gruppe?", "ja")

		// Verarbeitungstag, nicht zwingend heute: die Nachverarbeitung prüft
		// den Tag der Originalnachricht.
		if asOf.Weekday() != time.Thursday {
			rec.Step(tracestore.NodeGuardThursday, tracestore.OutcomeFail, "Donnerstag?", "nein")
			rec.Step(tracestore.NodeIgnored, tracestore.OutcomeInfo, "Ignoriert", "nicht Donnerstag")
			return Outcome{Path: "ignored", Reason: "guard: nicht Donnerstag"}
		}
		rec.Step(tracestore.NodeGuardThursday, tracestore.OutcomePass, "Donnerstag?", asOf.Format("Mon, 2006-01-02"))
	} else {
		rec.Step(tracestore.NodeGuardType, tracestore.OutcomeInfo, "Guards", "übersprungen (Test-Pfad)")
	}

	// Classifier: wer entscheidet, stellt das Admin-UI ein. Das eigene Modell
	// entscheidet nur, wenn es eingestellt ist UND antwortet – sonst Gemini.
	c, ml, decidedBy := s.classify(ctx, msg, rec)

	// Protokoll: beide Label festhalten (das fehlende holt RecordAsync im
	// Hintergrund nach). Nur für echte Durchläufe, nie für Test/Dry-Run.
	if s.ML != nil && !dryRun {
		r := shadow.Record{UserID: ev.UserID(), UserName: ev.UserName(), Message: msg,
			DecidedBy: decidedBy, Model: ml}
		if decidedBy == sharedstore.EntscheiderGemini {
			r.GeminiLabel = string(c.Result)
		}
		if o.replay {
			r.DedupeDay = asOf
		}
		s.ML.RecordAsync(r)
	}

	userID := ev.UserID()
	today := asOf
	out := Outcome{
		Path:           "classify",
		Classification: string(c.Result),
		Action:         "none",
		Message:        msg,
		Recipient:      ev.RemoteJid(),
		UserID:         userID,
		Date:           today.Format("2006-01-02"),
		DecidedBy:      decidedBy,
		DryRun:         dryRun,
	}
	switch c.Result {
	case classifier.Absage:
		if dryRun {
			out.Action = "would_mark_absent"
			rec.Step(tracestore.NodeMarkAbsent, tracestore.OutcomeInfo, "Absage: DB-Insert", "Dry-Run – nicht geschrieben")
		} else if err := s.store.MarkAbsent(ctx, userID, today, msg); err != nil {
			rec.Step(tracestore.NodeMarkAbsent, tracestore.OutcomeError, "Absage: DB-Insert", err.Error())
			log.Printf("⚠️  MarkAbsent(%s): %v", userID, err)
		} else {
			out.Action = "marked_absent"
			rec.Step(tracestore.NodeMarkAbsent, tracestore.OutcomePass, "Absage: DB-Insert", "eingetragen für "+out.Date)
			log.Printf("📝 Absage: %s (%s)", ev.UserName(), userID)
		}
	case classifier.Zusage:
		if dryRun {
			out.Action = "would_mark_present"
			rec.Step(tracestore.NodeMarkPresent, tracestore.OutcomeInfo, "Zusage: DB-Delete", "Dry-Run – nicht geschrieben")
		} else if err := s.store.MarkPresent(ctx, userID, today); err != nil {
			rec.Step(tracestore.NodeMarkPresent, tracestore.OutcomeError, "Zusage: DB-Delete", err.Error())
			log.Printf("⚠️  MarkPresent(%s): %v", userID, err)
		} else {
			out.Action = "marked_present"
			rec.Step(tracestore.NodeMarkPresent, tracestore.OutcomePass, "Zusage: DB-Delete", "entfernt für "+out.Date)
			log.Printf("📝 Zusage: %s (%s)", ev.UserName(), userID)
		}
	default:
		rec.Step(tracestore.NodeNoAction, tracestore.OutcomeInfo, "keine Aktion", "classification invalid")
	}
	return out
}

// entscheider liest, wer entscheidet; ohne Quelle oder bei Fehler Gemini.
func (s *Server) entscheider(ctx context.Context) string {
	if s.Entscheider == nil {
		return sharedstore.EntscheiderGemini
	}
	wer, err := s.Entscheider.ClassifierEntscheider(ctx)
	if err != nil {
		log.Printf("⚠️  classifier_entscheider: %v – Gemini entscheidet", err)
		return sharedstore.EntscheiderGemini
	}
	return wer
}

// classify klassifiziert die Nachricht mit dem eingestellten Entscheider.
// ml ist die Antwort des eigenen Modells, falls es gefragt wurde (sonst nil);
// decidedBy sagt, wessen Label gilt.
func (s *Server) classify(ctx context.Context, msg string, rec *tracestore.Recorder) (c classifier.Classification, ml *shadow.Prediction, decidedBy string) {
	if s.entscheider(ctx) == sharedstore.EntscheiderModell {
		if s.ML == nil {
			rec.Step(tracestore.NodeClassify, tracestore.OutcomeError, "Classifier (eigenes Modell)",
				"kein classifier-service konfiguriert → Gemini entscheidet")
		} else if p, err := s.ML.Classify(ctx, msg); err != nil {
			rec.Step(tracestore.NodeClassify, tracestore.OutcomeError, "Classifier (eigenes Modell)",
				err.Error()+" → Gemini entscheidet")
			log.Printf("⚠️  eigenes Modell: %v (→ Gemini)", err)
		} else {
			c = classifier.Classification{Result: classifier.Parse(p.Label), Raw: p.Label, Model: p.Model}
			rec.Step(tracestore.NodeClassify, tracestore.OutcomeInfo, "Classifier (eigenes Modell)",
				fmt.Sprintf("→ %s  (%.0f %% · %s)", c.Result, p.Confidence*100, p.Model))
			return c, &p, sharedstore.EntscheiderModell
		}
	}

	c, err := s.classifier.Classify(ctx, msg)
	if err != nil {
		rec.Step(tracestore.NodeClassify, tracestore.OutcomeError, "Classifier (Gemini)", err.Error())
		log.Printf("⚠️  classifier: %v (→ %s)", err, c.Result)
	} else {
		rec.Step(tracestore.NodeClassify, tracestore.OutcomeInfo, "Classifier (Gemini)",
			fmt.Sprintf("→ %s  (roh: %q · %s)", c.Result, c.Raw, c.Model))
	}
	return c, nil, sharedstore.EntscheiderGemini
}

// runStats baut den Ranglisten-Text zum Stichtag asOf und protokolliert
// Berechnung + Versand.
func (s *Server) runStats(ctx context.Context, receiver string, dryRun bool, asOf time.Time, rec *tracestore.Recorder) (string, []store.Stat, []penalty.Entry, *report.Rekorde) {
	season, err := s.store.SeasonAt(ctx, asOf)
	if err != nil {
		rec.Step(tracestore.NodeBuildStats, tracestore.OutcomeError, "Stammtischjahr bestimmen", err.Error())
		log.Printf("⚠️  SeasonAt(%s): %v", asOf.Format("2006-01-02"), err)
		return "", nil, nil, nil
	}
	stats, err := s.store.UserStats(ctx, season, asOf)
	if err != nil {
		rec.Step(tracestore.NodeBuildStats, tracestore.OutcomeError, "Statistik berechnen", err.Error())
		log.Printf("⚠️  UserStats: %v", err)
		return "", nil, nil, nil
	}
	entries, rek, perr := s.penalties(ctx, season, asOf, !dryRun)
	text := report.BuildWithStrafen(stats, strafenBlock(entries, perr, asOf), rek)
	rec.Step(tracestore.NodeBuildStats, tracestore.OutcomePass, "Statistik berechnen", fmt.Sprintf("%d Nutzer", len(stats)))
	if dryRun {
		rec.Step(tracestore.NodeSendStats, tracestore.OutcomeInfo, "An Gruppe senden", "Dry-Run – nicht gesendet")
		return text, stats, entries, rek
	}

	// STATS_FORMAT=image: PNG-Karte senden; bei Render-/Versand-Fehlern
	// fällt der Report auf den Text zurück (er muss immer rausgehen).
	// Das Design wird je Aufruf neu gezogen – "statistik" kann mehrmals am Tag
	// kommen, ein fester Durchlauf wäre da nur berechenbar.
	if s.StatsFormat == "image" {
		style := s.cardRotation(ctx).Random()
		if png, err := s.renderCardStyled(ctx, style, stats, entries, rek, asOf, false, nil); err != nil {
			rec.Step(tracestore.NodeSendStats, tracestore.OutcomeError, "Bild-Karte rendern", err.Error()+" – Fallback auf Text")
			log.Printf("⚠️  Bild-Karte(%s): %v – Fallback auf Text", receiver, err)
		} else if err := s.sender.SendImage(ctx, receiver, "🍻 Zumba Stats · Stand "+asOf.Format("02.01.2006"), png); err != nil {
			rec.Step(tracestore.NodeSendStats, tracestore.OutcomeError, "An Gruppe senden (Bild)", err.Error()+" – Fallback auf Text")
			log.Printf("⚠️  SendImage(%s): %v – Fallback auf Text", receiver, err)
		} else {
			rec.Step(tracestore.NodeSendStats, tracestore.OutcomePass, "An Gruppe senden (Bild)", "→ "+receiver+" ("+style+")")
			log.Printf("📊 Statistik-Bild (%s) gesendet an %s", style, receiver)
			return text, stats, entries, rek
		}
	}

	if err := s.sender.SendText(ctx, receiver, text); err != nil {
		rec.Step(tracestore.NodeSendStats, tracestore.OutcomeError, "An Gruppe senden", err.Error())
		log.Printf("⚠️  SendText(%s): %v", receiver, err)
	} else {
		rec.Step(tracestore.NodeSendStats, tracestore.OutcomePass, "An Gruppe senden", "→ "+receiver)
		log.Printf("📊 Statistik gesendet an %s", receiver)
	}
	return text, stats, entries, rek
}

// handleWeekly versendet den automatischen Wochenreport an die Zumba-Gruppe
// (per CronJob donnerstags 21:00 aufgerufen). ?dryRun=true berechnet den Text
// nur und sendet nicht – für den Test-Button im Admin-UI. ?date=YYYY-MM-DD
// simuliert den Stichtag des Strafenblocks (nur Strafen – die Rangliste
// rechnet weiterhin bis heute) und erzwingt Dry-Run, sofern nicht Vorschau.
// ?format=image rendert die Statistik zusätzlich als PNG-Karte und verschickt
// bei echtem Versand/Vorschau das Bild statt des Texts.
func (s *Server) handleWeekly(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dryRun := q.Get("dryRun") == "true"
	previewTo := s.previewTarget(q)
	preview := previewTo != ""
	asImage := q.Get("format") == "image"

	asOf := s.today()
	if ds := q.Get("date"); ds != "" {
		d, err := time.ParseInLocation("2006-01-02", ds, s.location)
		if err != nil {
			http.Error(w, "ungültiges date (YYYY-MM-DD)", http.StatusBadRequest)
			return
		}
		asOf = d
		if !preview {
			dryRun = true // simulierter Stichtag geht nie an die Gruppe
		}
	}
	send := !(dryRun || preview)
	ctx := r.Context()

	// Ohne gepflegtes Jahr bleibt stats nil und der Report entfällt – besser
	// als eine leere Rangliste an die Gruppe.
	var stats []store.Stat
	season, err := s.store.SeasonAt(ctx, asOf)
	if err == nil && season.IsLastThursday(asOf) {
		// Letzter Donnerstag des Stammtischjahres (laut seasons): statt des
		// Wochenreports kommt der Jahresbericht – derselbe CronJob, die
		// Unterscheidung trifft der Bot. Die Warteschlange der Wochen-Designs
		// rückt dabei nicht weiter.
		log.Printf("🎆 %s ist der letzte Donnerstag des Stammtischjahres %s – Jahresbericht statt Wochenreport",
			asOf.Format("02.01.2006"), season.Label)
		s.runYearly(w, r, yearlyRun{season: season, asOf: asOf, send: send, previewTo: previewTo, style: q.Get("cardStyle")})
		return
	}
	if err != nil {
		log.Printf("⚠️  SeasonAt(%s): %v (Report entfällt)", asOf.Format("2006-01-02"), err)
	} else if stats, err = s.store.UserStats(ctx, season, asOf); err != nil {
		log.Printf("⚠️  UserStats: %v", err)
		stats = nil
	}
	var (
		text    string
		entries []penalty.Entry
		rek     *report.Rekorde
		neu     []achievements.Unlock
	)
	if stats != nil {
		var perr error
		entries, rek, perr = s.penalties(ctx, season, asOf, send)
		neu = byRanking(s.weeklyUnlocks(ctx, season, asOf), stats)
		block := strafenBlock(entries, perr, asOf)
		if ab := report.AbzeichenBlock(neu, statNames(stats)); ab != "" {
			block = ab + "\n\n" + block
		}
		text = report.BuildWeeklyWithStrafen(stats, block, rek)
	}

	out := Outcome{Path: "statistik", Message: text, Recipient: s.groupJID, DryRun: !send, Report: "wochenreport", Season: season.Label}

	// Ohne ausdrückliches ?cardStyle (Bot-Test) bestimmt das Admin-UI das
	// Design: die Einmal-Auswahl für diesen Donnerstag, sonst das oberste der
	// Warteschlange (ohne gespeicherte Schlange: Durchlauf durch CARD_STYLES).
	style, quelle := q.Get("cardStyle"), ""
	if style == "" {
		style, quelle = s.weeklyCard(ctx, asOf)
		if quelle == cards.QuelleFest {
			log.Printf("🎯 Wochenreport-Design für %s fest gewählt: %s", asOf.Format("02.01."), style)
		}
	}

	var png []byte
	if asImage && stats != nil {
		log.Printf("🖼️  Wochenreport-Design: %s", style)
		png, err = s.renderCardStyled(ctx, style, stats, entries, rek, asOf, true, neu)
		if err != nil {
			// Reiner Dry-Run (Admin-UI): Fehler sichtbar machen. Bei echtem
			// Versand/Vorschau geht der Report als Text-Fallback trotzdem raus.
			if !send && !preview {
				http.Error(w, "Bild-Rendering fehlgeschlagen: "+err.Error(), http.StatusBadGateway)
				return
			}
			log.Printf("⚠️  Bild-Karte(Wochenreport): %v – Fallback auf Text", err)
			png = nil
		} else {
			out.ImageBase64 = base64.StdEncoding.EncodeToString(png)
			out.Style = style
		}
	}

	caption := "📅 Automatischer Wochenreport · Stand " + asOf.Format("02.01.2006")
	deliver := func(number string) error { return s.deliver(ctx, number, caption, png, text) }
	if send && text != "" {
		if err := deliver(s.groupJID); err != nil {
			log.Printf("⚠️  Wochenreport-Versand(%s): %v", s.groupJID, err)
		} else {
			log.Printf("📅 Wochenreport gesendet an %s", s.groupJID)
			if png != nil {
				s.advanceCards(ctx, asOf, style, quelle)
			}
		}
	}
	if preview && text != "" {
		if err := deliver(previewTo); err != nil {
			log.Printf("⚠️  Vorschau-Versand(%s): %v", previewTo, err)
		} else {
			out.PreviewTo = previewTo
			out.DryRun = false
			log.Printf("📱 Wochenreport-Vorschau gesendet an %s", previewTo)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// deliver schickt bevorzugt die Bild-Karte und fällt bei Fehlern auf den
// Text zurück – Wochenreport und Jahresbericht müssen immer rausgehen.
func (s *Server) deliver(ctx context.Context, number, caption string, png []byte, text string) error {
	if png != nil {
		err := s.sender.SendImage(ctx, number, caption, png)
		if err == nil {
			return nil
		}
		log.Printf("⚠️  SendImage(%s): %v – Fallback auf Text", number, err)
	}
	return s.sender.SendText(ctx, number, text)
}

// advanceCards hält nach dem echten Versand fest, welches Design rausging,
// und rückt die Warteschlange weiter (nur wenn das Design aus dem Admin-UI
// kam – nicht bei ?cardStyle oder der CARD_STYLES-Datumsrechnung).
func (s *Server) advanceCards(ctx context.Context, asOf time.Time, style, quelle string) {
	if s.CardSettings == nil || (quelle != cards.QuelleSchlange && quelle != cards.QuelleFest) {
		return
	}
	if err := s.CardSettings.AdvanceCardQueue(ctx, asOf, style, quelle == cards.QuelleFest); err != nil {
		log.Printf("⚠️  Warteschlange weiterrücken: %v", err)
		return
	}
	log.Printf("🎨 Wochenreport-Design %s gesendet – Warteschlange weitergerückt", style)
}

// renderCardStyled rendert die Karte im gewählten Design; unbekannte/leere
// IDs fallen auf das Live-Design zurück. Fehlt der Renderer (RENDERER_URL
// leer), gibt es einen Fehler.
func (s *Server) renderCardStyled(ctx context.Context, style string, stats []store.Stat, entries []penalty.Entry, rek *report.Rekorde, asOf time.Time, weekly bool, neu []achievements.Unlock) ([]byte, error) {
	if s.Renderer == nil {
		return nil, fmt.Errorf("kein Renderer konfiguriert (RENDERER_URL)")
	}
	// Das Jahres-Label zeigen nur einzelne Designs ("Saison 2026"); fehlt es,
	// nimmt die Karte das Kalenderjahr – kein Grund, den Report abzubrechen.
	var label string
	if season, err := s.store.SeasonAt(ctx, asOf); err == nil {
		label = season.Label
	}
	html, err := report.BuildCardHTMLByStyle(style, stats, entries, asOf, label, weekly, rek, neu)
	if err != nil {
		return nil, err
	}
	return s.Renderer.PNG(ctx, html, report.CardWidth)
}

// penalties berechnet alle Strafen des Stammtischjahres season zum Stichtag
// asOf. persist=true schreibt Marker für neu erkannte Fehltage-Strafen (nur
// echte Läufe – nie Dry-Run/Vorschau). asOf wird auf das Jahr geklemmt – für
// Eingangsdaten und Bewertung derselbe Stichtag, sonst reichten Serien über
// die Jahresgrenze.
//
// Aus denselben Daten kommen die Rekord-Serien des Jahres (beste Serie,
// längste Pause mit Zeitraum) für die Highlights – gezählt bis zum
// Stichtag, höchstens bis heute (wie die Rangliste). Bei einem Fehler sind
// sie nil, dann zeigen die Highlights wie früher die laufenden Serien.
func (s *Server) penalties(ctx context.Context, season store.Season, asOf time.Time, persist bool) ([]penalty.Entry, *report.Rekorde, error) {
	asOf = season.ClampAsOf(asOf)
	in, err := s.store.PenaltyInputs(ctx, season, asOf)
	if err != nil {
		log.Printf("⚠️  PenaltyInputs: %v (Strafenblock entfällt, Serien aus der Rangliste)", err)
		return nil, nil, err
	}
	bis := asOf
	if heute := s.today(); heute.Before(bis) {
		bis = heute
	}
	rek := serien.Finde(in, bis)
	entries := penalty.Assess(in, asOf)
	if persist {
		var marks []store.AutoStrafe
		for _, e := range entries {
			if e.ID != 0 {
				continue
			}
			marks = append(marks, store.AutoStrafe{UserID: e.UserID, Datum: e.Datum})
			log.Printf("💸 Auto-Strafe erkannt: %s ab %s (%d€)", e.Name, e.Datum.Format("2006-01-02"), e.Betrag)
		}
		if err := s.store.InsertAutoStrafen(ctx, marks); err != nil {
			log.Printf("⚠️  InsertAutoStrafen (%d Marker): %v", len(marks), err)
		}
	}
	return entries, &rek, nil
}

// strafenBlock rendert den Report-Abschnitt; bei einem Berechnungsfehler
// entfällt der Block komplett (der Report geht trotzdem raus).
// weeklyUnlocks liefert die Abzeichen, die in der Woche bis asOf erreicht
// wurden (Stand asOf minus Stand eine Woche davor, achievements.NewSince).
// Nichts wird gespeichert – Dry-Run und echter Lauf zeigen dasselbe. Fehler
// kosten nur den Block „Neu freigeschaltet“, nie den Report.
func (s *Server) weeklyUnlocks(ctx context.Context, season store.Season, asOf time.Time) []achievements.Unlock {
	asOf = season.ClampAsOf(asOf)
	in, err := s.store.PenaltyInputs(ctx, season, asOf)
	if err != nil {
		log.Printf("⚠️  Abzeichen: PenaltyInputs: %v (Block entfällt)", err)
		return nil
	}
	excluded := map[string]bool{}
	for _, d := range in.Excluded {
		excluded[d.Format("2006-01-02")] = true
	}
	var thursdays []time.Time
	for d := domain.DateOnly(season.Start); !d.After(asOf); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Thursday && !excluded[d.Format("2006-01-02")] {
			thursdays = append(thursdays, d)
		}
	}
	earlier := s.earlierAttendance(ctx, season)
	sig, err := s.store.AchievementSignals(ctx, season.Start, asOf)
	if err != nil {
		log.Printf("⚠️  Abzeichen: Signale: %v (Doch dabei!/Frühaufsteher entfallen)", err)
	}
	year := achievements.Year{Season: season, AsOf: asOf, Thursdays: thursdays, Excluded: in.Excluded}
	for _, u := range in.Users {
		year.Members = append(year.Members, achievements.Member{
			ID: u.UserID, Start: u.EffectiveStart, Absences: u.Absences, EarlierPresent: earlier[u.UserID],
			AbsenceTimes: sig.AbsenceTimes[u.UserID], ChangedMind: sig.ChangedMind[u.UserID],
		})
	}
	return achievements.NewSince(year, asOf.AddDate(0, 0, -7))
}

// earlierAttendance zählt die Anwesenheiten aller früheren Stammtischjahre
// je Mitglied (für die Hundertschaft) – Jahr für Jahr rückwärts, bis keins
// mehr gepflegt ist.
func (s *Server) earlierAttendance(ctx context.Context, season store.Season) map[string]int {
	out := map[string]int{}
	cur := season
	for range 50 {
		prev, err := s.store.SeasonAt(ctx, cur.Start.AddDate(0, 0, -1))
		if err != nil {
			break
		}
		stats, err := s.store.UserStats(ctx, prev, prev.End)
		if err != nil {
			log.Printf("⚠️  Abzeichen: UserStats %s: %v", prev.Label, err)
			break
		}
		for _, st := range stats {
			out[st.UserID] += st.Attendance
		}
		cur = prev
	}
	return out
}

// byRanking ordnet die neuen Abzeichen innerhalb einer Stufe nach der
// Rangliste – so steht der Block in derselben Reihenfolge wie die Tabelle.
func byRanking(neu []achievements.Unlock, stats []store.Stat) []achievements.Unlock {
	pos := make(map[string]int, len(stats))
	for i, st := range stats {
		pos[st.UserID] = i
	}
	sort.SliceStable(neu, func(i, j int) bool {
		if neu[i].Tier != neu[j].Tier {
			return neu[i].Tier > neu[j].Tier
		}
		return pos[neu[i].MemberID] < pos[neu[j].MemberID]
	})
	return neu
}

func statNames(stats []store.Stat) map[string]string {
	out := make(map[string]string, len(stats))
	for _, st := range stats {
		out[st.UserID] = st.Name
	}
	return out
}

func strafenBlock(entries []penalty.Entry, err error, asOf time.Time) string {
	if err != nil {
		return ""
	}
	return report.StrafenBlock(entries, asOf)
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var ev evolution.WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		log.Printf("⚠️  webhook: invalid JSON: %v", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	rec := tracestore.NewRecorder()
	today := s.today()
	out := s.run(r.Context(), ev, false, false, today, rec)
	w.WriteHeader(http.StatusOK)
	s.recordTrace(r.Context(), ev, body, out, rec, today, 0)
}

// withoutAPIKey entfernt den API-Key der Evolution-Instanz, den Evolution in
// jedem Webhook-Event mitschickt (Feld "apikey"). Er gehört nicht in den
// Verlauf: die Roh-Payload steht im Admin-UI. Ist der Body kein
// JSON-Objekt, bleibt er wie er ist.
func withoutAPIKey(body []byte) []byte {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	if _, ok := m["apikey"]; !ok {
		return body
	}
	delete(m, "apikey")
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// recordTrace persistiert den Trace, aber nur für Events aus der Zumba-Gruppe an
// einem Donnerstag (asOf = Verarbeitungstag; best-effort: Fehler werden nur
// geloggt). replayOf ist das nachverarbeitete Event (0 = live). Liefert die
// ID des Traces (0 = nicht aufgezeichnet).
func (s *Server) recordTrace(ctx context.Context, ev evolution.WebhookEvent, body []byte, out Outcome, rec *tracestore.Recorder, asOf time.Time, replayOf int64) int64 {
	if s.Tracer == nil || ev.RemoteJid() != s.groupJID || asOf.Weekday() != time.Thursday {
		return 0
	}
	t := tracestore.Trace{
		RemoteJid:      ev.RemoteJid(),
		UserID:         ev.UserID(),
		UserName:       ev.UserName(),
		Message:        ev.Message(),
		MessageType:    ev.MessageType(),
		Path:           out.Path,
		Classification: out.Classification,
		Action:         out.Action,
		HasError:       rec.HasError(),
		RawPayload:     withoutAPIKey(body),
		Steps:          rec.Steps(),
		ReplayOf:       replayOf,
	}
	id, err := s.Tracer.Save(ctx, t)
	if err != nil {
		log.Printf("⚠️  trace save: %v", err)
		return 0
	}
	return id
}

func (s *Server) handleTest(w http.ResponseWriter, r *http.Request) {
	var ev evolution.WebhookEvent
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	previewTo := s.previewTarget(q)
	preview := previewTo != ""
	style := q.Get("style")
	asImage := q.Get("format") == "image"

	// ?date=YYYY-MM-DD simuliert den Verarbeitungstag (Statistik-Stichtag).
	asOf := s.today()
	if ds := q.Get("date"); ds != "" {
		d, err := time.ParseInLocation("2006-01-02", ds, s.location)
		if err != nil {
			http.Error(w, "ungültiges date (YYYY-MM-DD)", http.StatusBadRequest)
			return
		}
		asOf = d
	}

	// Die Testseite löst NIE einen Versand an die echte Gruppe oder DB-Writes aus:
	// run() läuft hier immer als Dry-Run. Echter Gruppen-Versand passiert
	// ausschließlich über echte Statistik-Webhooks und den Wochenreport-CronJob.
	out := s.run(r.Context(), ev, true, true, asOf, tracestore.NewRecorder())

	// Optional: Statistik-Vorschau in einem alternativen Design rendern (nur
	// Testseite). Nutzt die in run() bereits geladenen Stats – kein zweiter Query.
	if out.Path == "statistik" && style != "" && style != "klassik" && out.stats != nil {
		out.Message = report.BuildByStyle(style, out.stats)
	}

	// Bild-Karte: Statistik als PNG rendern (Basis für Admin-UI-Vorschau);
	// im Vorschau-Modus geht das Bild statt des Texts an die eigene Nummer.
	var png []byte
	if asImage && out.Path == "statistik" && out.stats != nil {
		var err error
		// Ohne Design-Wahl wie live: zufällig aus der Rotation.
		style := q.Get("cardStyle")
		if style == "" {
			style = s.cardRotation(r.Context()).Random()
		}
		png, err = s.renderCardStyled(r.Context(), style, out.stats, out.penalties, out.rekorde, asOf, false, nil)
		if err != nil {
			http.Error(w, "Bild-Rendering fehlgeschlagen: "+err.Error(), http.StatusBadGateway)
			return
		}
		out.ImageBase64 = base64.StdEncoding.EncodeToString(png)
	}

	if preview && out.Path == "statistik" && out.Message != "" {
		var err error
		if asImage && png != nil {
			err = s.sender.SendImage(r.Context(), previewTo, "🍻 Zumba Stats · Stand "+asOf.Format("02.01.2006"), png)
		} else {
			err = s.sender.SendText(r.Context(), previewTo, out.Message)
		}
		if err != nil {
			log.Printf("⚠️  Vorschau-Versand(%s): %v", previewTo, err)
		} else {
			out.PreviewTo = previewTo
			out.DryRun = false
			log.Printf("📱 Vorschau gesendet an %s", previewTo)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// previewTarget liefert das Ziel einer Vorschau (Bot-Test): bei ?preview=true
// die Vorschau-Nummer, mit &previewTarget=group die Testgruppe. Leer heißt
// "keine Vorschau" – auch dann, wenn das gewählte Ziel nicht konfiguriert
// ist. Der Parameter wählt nur zwischen den beiden fest konfigurierten
// Zielen; eine Adresse kommt nie aus dem Request.
func (s *Server) previewTarget(q url.Values) string {
	if q.Get("preview") != "true" {
		return ""
	}
	if q.Get("previewTarget") == "group" {
		return s.PreviewGroupJID
	}
	return s.PreviewJID
}

func (s *Server) isThursday() bool {
	return s.Now().In(s.location).Weekday() == time.Thursday
}

// today liefert das heutige Datum (Mitternacht) in der konfigurierten Zeitzone –
// entspricht dem n8n-Ausdruck $today.
func (s *Server) today() time.Time {
	now := s.Now().In(s.location)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.location)
}
