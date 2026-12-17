// Package store is the data-access layer for the admin UI.
// Exposes a Store interface implemented by both Postgres and the mock backend
// so handlers don't care which one is wired up.
package store

import (
	"context"
	"time"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
	sharedstore "github.com/michael/zumba-shared/store"

	"github.com/michael/zumba-admin-ui/internal/timeutil"
)

type User struct {
	ID        string
	Name      string
	Emoji     string
	StartDate *time.Time
}

type Absence struct {
	UserID  string
	Date    time.Time
	Message *string
}

// LeaderboardRow ist eine Zeile der Rangliste (geteilter Typ, geteilte Query
// im shared-Modul). Streak ist vorzeichenbehaftet: >0 = aktuelle
// Anwesenheits-Serie, <0 = aktuelle Abwesenheits-Serie.
type LeaderboardRow = sharedstore.LeaderboardRow

// StripDay ist eine Kachel des Donnerstags-Strips: Datum, Sperrtag-Flag und
// Anzahl Abmeldungen – komplett in SQL aggregiert.
type StripDay struct {
	Date     time.Time
	Excluded bool
	Away     int
}

// Season ist ein Stammtischjahr: gepflegter Auswertungszeitraum mit Label
// ("2026"). Jedes Jahr hat eigene Start-/Enddaten, keine Kalendergrenzen.
type Season = domain.Season

// Store is the interface used by handlers. Phase 2 adds the write methods.
type Store interface {
	// ListSeasons liefert alle Stammtischjahre, neuestes zuerst (Reihenfolge
	// des Jahres-Umschalters).
	ListSeasons(ctx context.Context) ([]Season, error)
	// SeasonAt liefert das Jahr, in das t fällt, sonst domain.ErrNoSeason.
	SeasonAt(ctx context.Context, t time.Time) (Season, error)
	// SeasonByLabel liefert das Jahr zum Slug aus ?jahr=.
	SeasonByLabel(ctx context.Context, label string) (Season, error)
	// MoveSeasonStart verschiebt den Beginn eines Jahres; das Vorjahr endet
	// am Tag davor. Die Regeln (nur künftige Grenzen) prüft der Handler.
	MoveSeasonStart(ctx context.Context, label string, start time.Time) error
	// AddSeason legt ein Stammtischjahr an.
	AddSeason(ctx context.Context, label string, start, end time.Time) error

	ListUsers(ctx context.Context) ([]User, error)
	// GetUser liefert einen einzelnen User (nil, wenn unbekannt).
	GetUser(ctx context.Context, userID string) (*User, error)
	ListThursdays(ctx context.Context, p timeutil.Period) ([]time.Time, error)
	ListExcludedDays(ctx context.Context, p timeutil.Period) ([]time.Time, error)
	// IsExcludedDay prüft einen einzelnen Tag (EXISTS statt Liste + Scan).
	IsExcludedDay(ctx context.Context, date time.Time) (bool, error)
	ListAbsences(ctx context.Context, p timeutil.Period) ([]Absence, error)
	// AbsencesOn liefert nur die Abmeldungen eines Datums (WHERE date = $1).
	AbsencesOn(ctx context.Context, date time.Time) ([]Absence, error)
	// ListUserAbsences liefert nur die Abmeldungen eines Users im Zeitraum.
	ListUserAbsences(ctx context.Context, p timeutil.Period, userID string) ([]Absence, error)
	Leaderboard(ctx context.Context, p timeutil.Period) ([]LeaderboardRow, error)
	// AchievementSignals liefert Absage-Uhrzeiten und „doch dabei“-Tage für
	// die Abzeichen (shared/store.LoadAchievementSignals).
	AchievementSignals(ctx context.Context, p timeutil.Period) (sharedstore.AchievementSignals, error)
	// ThursdayStrip liefert die jüngsten Donnerstage (inkl. Sperrtage) bis
	// heute mit Abmelde-Zahl, aufsteigend sortiert; limit 0 = alle.
	ThursdayStrip(ctx context.Context, p timeutil.Period, limit int) ([]StripDay, error)

	InsertAbsence(ctx context.Context, userID string, date time.Time, message *string) error
	DeleteAbsence(ctx context.Context, userID string, date time.Time) error
	// ToggleAbsence kippt den Abmelde-Status (true = jetzt abgemeldet) ohne
	// vorherigen Lese-Roundtrip.
	ToggleAbsence(ctx context.Context, userID string, date time.Time) (bool, error)
	InsertExcludedDay(ctx context.Context, date time.Time) error
	DeleteExcludedDay(ctx context.Context, date time.Time) error

	// Bot-Trace (Verlauf-Ansicht): ListTraces liefert Zusammenfassungen,
	// GetTrace die volle Aufzeichnung inkl. Schritte + Roh-Payload.
	ListTraces(ctx context.Context, limit int) ([]Trace, error)
	GetTrace(ctx context.Context, id int64) (*Trace, error)

	// Probebetrieb des eigenen Modells (ml_messages): Gemini- vs. Modell-Label
	// als Kennzahl für die Seite /ki-modell.
	MLShadowStats(ctx context.Context) (MLShadowStats, error)

	// ML-Daten (Seite /ml-daten): die Nachrichten aller drei Quellen sichten
	// und von Hand labeln. ListMLItems filtert eine Quelle, MLCounts zählt
	// sie, LabelMLItem setzt (oder ändert) das Label und liefert die
	// aktualisierte Zeile (UPDATE ... RETURNING). DiscardMLSynthetic nimmt
	// eine unbrauchbare synthetische Nachricht aus dem Training.
	ListMLItems(ctx context.Context, q MLQuelle, f MLFilter) ([]MLItem, error)
	MLCounts(ctx context.Context, q MLQuelle) (MLCounts, error)
	LabelMLItem(ctx context.Context, q MLQuelle, id int64, label string) (*MLItem, error)
	DiscardMLSynthetic(ctx context.Context, id int64) (*MLItem, error)

	// Manueller ML-Test (ml_test_messages): über das UI eingetippte Nachrichten,
	// vom classifier-service klassifiziert und per Hand bewertet.
	InsertMLTest(ctx context.Context, message, modelLabel string, confidence float64) (int64, error)
	ListMLTests(ctx context.Context, limit int) ([]MLTestMessage, error)
	// JudgeMLTest hinterlegt das erwartete Label ("passt" = Modell-Label) und
	// liefert die aktualisierte Zeile (UPDATE ... RETURNING).
	JudgeMLTest(ctx context.Context, id int64, expectedLabel string) (*MLTestMessage, error)
	DeleteMLTest(ctx context.Context, id int64) error

	// KI-Modell des Bots (classifier_models): Haupt- und Fallback-Modell,
	// umschaltbar auf der Seite /ki-modell. Der Bot liest die Wahl vor jeder
	// Klassifizierung.
	ClassifierModels(ctx context.Context) (ClassifierModels, error)
	SetClassifierModel(ctx context.Context, rolle, model string) error
	// Wer entscheidet (classifier_entscheider): Gemini oder das eigene Modell.
	// Der Bot liest die Wahl vor jeder Nachricht; ohne Eintrag gilt Gemini.
	ClassifierEntscheider(ctx context.Context) (Entscheider, error)
	SetClassifierEntscheider(ctx context.Context, wer string) error

	// Bild-Designs des Bots (card_settings): Rotation und Einmal-Auswahl für
	// den nächsten Wochenreport, gepflegt auf der Seite /bild-designs. Der
	// Bot liest sie vor jeder Karte.
	CardSettings(ctx context.Context) (CardSettings, error)
	SetCardRotation(ctx context.Context, rotation []string) error
	SetNextCard(ctx context.Context, tag time.Time, style string) error
	// SetYearlyCard speichert Design und Format des Jahresberichts ("" =
	// Standard: Feuerwerk als Bild). Er kommt am letzten Donnerstag des
	// Stammtischjahres statt des Wochenreports.
	SetYearlyCard(ctx context.Context, style, format string) error

	// Tisch-Erinnerung an den Wirt (wirt_settings, wirt_nachrichten): Schalter
	// für den automatischen Versand, Modell für den KI-Text und der Stand je
	// Donnerstag. Der Bot liest die Einstellungen vor jedem Lauf.
	WirtSettings(ctx context.Context) (WirtSettings, error)
	SetWirtVersand(ctx context.Context, versand bool) error
	SetWirtModel(ctx context.Context, model string) error
	// WirtNachricht liefert den Stand des Tages (nil = noch nichts).
	WirtNachricht(ctx context.Context, tag time.Time) (*WirtNachricht, error)
	ListWirtNachrichten(ctx context.Context, limit int) ([]WirtNachricht, error)
	// AdoptWirtText übernimmt einen im Bot-Test erzeugten KI-Text für den Tag
	// – er ersetzt den vorhandenen und hebt eine Ablehnung auf. false: die
	// Erinnerung des Tages ist schon gesendet.
	AdoptWirtText(ctx context.Context, tag time.Time, text, model string) (bool, error)
	// SetWirtAbgelehnt lehnt den KI-Text des Tages ab (dann geht die
	// Standardnachricht raus) oder nimmt das zurück. false: nichts geändert.
	SetWirtAbgelehnt(ctx context.Context, tag time.Time, abgelehnt bool) (bool, error)

	// Strafen-Feature. ListSeasonStrafen liefert alle Zeilen EINES Jahres
	// (inkl. beglichen und geloescht – Lösch-/Begleich-Zeitpunkte resetten
	// den Fehltage-Zähler).
	ListSeasonStrafen(ctx context.Context, season Season) ([]penalty.Row, error)
	// InsertAutoStrafe persistiert den Marker einer erkannten Fehltage-Strafe
	// (idempotent auf userId + Serienstart).
	InsertAutoStrafe(ctx context.Context, userID string, datum time.Time) error
	// InsertNoShowStrafe legt eine manuelle Strafe an (nicht abgemeldet).
	InsertNoShowStrafe(ctx context.Context, userID string, datum time.Time, betrag int) error
	// BegleicheStrafe setzt status=beglichen + beglichen_am=now().
	BegleicheStrafe(ctx context.Context, id int64) error
	// LoescheStrafe ist ein Soft-Delete (status=geloescht): die Zeile bleibt
	// als Reset-Marker erhalten, taucht aber nirgends mehr auf.
	LoescheStrafe(ctx context.Context, id int64) error
}

// MLTestMessage ist ein manuell eingegebener Testfall aus dem Admin-UI.
type MLTestMessage struct {
	ID              int64
	CreatedAt       time.Time
	Message         string
	ModelLabel      string
	ModelConfidence float64
	ExpectedLabel   *string // nil = noch nicht bewertet
}

// MLLabelStat aggregiert Übereinstimmung je Gemini-Label.
type MLLabelStat struct {
	Label string
	Total int
	Agree int
}

// MLShadowStats fasst den Stand des Probebetriebs zusammen.
type MLShadowStats struct {
	Total     int // alle protokollierten Nachrichten
	WithModel int // davon mit Modell-Antwort
	Agree     int // davon Übereinstimmung Gemini == Modell
	Verified  int // davon per Hand geprüft
	PerLabel  []MLLabelStat
}

// MLQuelle ist die Herkunft einer Nachricht im ML-Datenbestand.
type MLQuelle string

const (
	// MLSynthetics: generierte Nachrichten (ml_synthetic_messages) – Training.
	MLSynthetics MLQuelle = "synthetics"
	// MLWhatsapp: echte Gruppennachrichten, vom Bot protokolliert
	// (ml_messages) – Test.
	MLWhatsapp MLQuelle = "whatsapp"
	// MLManuell: selbst geschriebene Prüffälle von /ml-test (ml_test_messages).
	MLManuell MLQuelle = "manuell"
)

// MLQuellen ist die Reihenfolge der Tabs auf /ml-daten.
var MLQuellen = []MLQuelle{MLSynthetics, MLWhatsapp, MLManuell}

// Valid meldet, ob q eine der drei Quellen ist.
func (q MLQuelle) Valid() bool {
	return q == MLSynthetics || q == MLWhatsapp || q == MLManuell
}

// Status-Filter der Seite /ml-daten. „Offen" heißt: in dieser Runde noch
// nicht von Hand gelabelt (labeled_at leer) – auch wenn ein altes Label
// existiert. So erscheinen beim Neu-Labeln alle Einträge wieder, ohne dass
// ihre bisherigen Label verloren gehen.
const (
	MLOffen      = "offen"
	MLGeprueft   = "geprueft"
	MLAlle       = "alle"
	MLAbweichung = "abweichung" // nur Whatsapp: Gemini ≠ Modell
)

// MLFilter schränkt ListMLItems ein.
type MLFilter struct {
	Status string // MLOffen | MLGeprueft | MLAlle | MLAbweichung
	Label  string // "" = alle, sonst das aktuelle Label true|false|invalid
	Query  string // Freitext, Groß-/Kleinschreibung egal
	Limit  int
}

// MLItem ist eine Nachricht aus einer der drei Quellen. Die Kontextfelder
// sind nur dort gefüllt, wo die Quelle sie kennt.
type MLItem struct {
	Quelle    MLQuelle
	ID        int64
	CreatedAt time.Time
	Message   string
	// Label ist das aktuell gültige Label (nil = keins). Bei offenen
	// Einträgen ist es das Label einer früheren Runde.
	Label     *string
	LabeledAt *time.Time // nil = offen
	Verworfen bool       // nur Synthetics: fliegt aus dem Training

	UserName        string   // Whatsapp
	DecidedBy       string   // Whatsapp: gemini | modell ("" = vor dem Schalter, also Gemini)
	ModelVersion    string   // Whatsapp: welches eigene Modell model_label lieferte
	GeminiLabel     *string  // Whatsapp
	ModelLabel      *string  // Whatsapp, Manuell (nil = Modell ohne Antwort)
	ModelConfidence *float64 // Whatsapp, Manuell
	GeneratedLabel  *string  // Synthetics: was der Generierungs-Prompt vorgab
	Art             string   // Synthetics: Art der Nachricht (kurz, emoji, …)
	Sprache         string   // Synthetics: bairisch_stark | bairisch_leicht | hochdeutsch
	BatchID         string   // Synthetics: Generierungs-Batch
}

// Offen meldet, ob der Eintrag in dieser Runde noch gelabelt werden muss.
func (it MLItem) Offen() bool { return it.LabeledAt == nil }

// MLCounts zählt eine Quelle für die Kacheln und Tabs.
type MLCounts struct {
	Total     int
	Offen     int
	Geprueft  int // von Hand gelabelt (ohne verworfene)
	Verworfen int // nur Synthetics
	// Je Label, nur über geprüfte Einträge.
	Zusage, Absage, Invalid int
}

// Knoten-IDs des festen Bot-Flow-Graphen (Vertrag mit dem whatsapp-bot).
const (
	NodeReceived       = "received"
	NodeCheckStatistik = "check_statistik"
	NodeBuildStats     = "build_stats"
	NodeSendStats      = "send_stats"
	NodeGuardType      = "guard_type"
	NodeGuardGroup     = "guard_group"
	NodeGuardThursday  = "guard_thursday"
	NodeClassify       = "classify"
	NodeMarkAbsent     = "mark_absent"
	NodeMarkPresent    = "mark_present"
	NodeNoAction       = "no_action"
	NodeIgnored        = "ignored"
)

// TraceStep ist ein Entscheidungspunkt im Bot-Flow (gespiegelt aus dem Bot).
type TraceStep struct {
	Node    string `json:"node"`
	Outcome string `json:"outcome"` // pass | fail | info | error
	Label   string `json:"label"`
	Detail  string `json:"detail"`
}

// Trace ist eine aufgezeichnete Bot-Verarbeitung eines Gruppen-Events.
type Trace struct {
	ID             int64
	CreatedAt      time.Time
	RemoteJid      string
	UserID         string
	UserName       string
	Message        string
	MessageType    string
	Path           string // statistik | classify | ignored
	Classification string // true | false | invalid | ""
	Action         string
	HasError       bool
	RawPayload     string // hübsch eingerücktes JSON (nur in GetTrace befüllt)
	Steps          []TraceStep
	ReplayOf       int64 // nachverarbeitetes Event (Verlauf → „Erneut verarbeiten“); 0 = live
}
