package store

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
	sharedstore "github.com/michael/zumba-shared/store"

	"github.com/michael/zumba-admin-ui/internal/timeutil"
)

// Mock is an in-memory Store used when the real DB is unreachable.
// Data is generated deterministically (fixed seed) so the UI looks consistent
// across reloads.
type Mock struct {
	users        []User
	absences     []Absence   // only entries for valid Thursdays
	excludedDays []time.Time // Thursdays
	strafen      []penalty.Row
	nextStrafeID int64
	classifier   ClassifierModels
	entscheider  Entscheider
	cards        CardSettings
	wirt         *WirtSettings
	wirtTage     map[string]*WirtNachricht // je Tag (YYYY-MM-DD)
	seasons      []Season

	mlMu sync.Mutex
	ml   map[MLQuelle][]MLItem // ML-Daten je Quelle, neueste zuerst
}

// NewMock erzeugt Testdaten für das Stammtischjahr season. seasons ist die
// Liste, die der Jahres-Umschalter anzeigt (im Mock-Modus gibt es keine DB,
// aus der sie kommen könnte).
func NewMock(season Season, seasons []Season) *Mock {
	p := season.Period
	users := []User{
		{ID: "u01", Name: "Max", Emoji: "🍺"},
		{ID: "u02", Name: "Thomas", Emoji: "🎸"},
		{ID: "u03", Name: "Stefan", Emoji: "⚽"},
		{ID: "u04", Name: "Andreas", Emoji: "🎮"},
		{ID: "u05", Name: "Michael", Emoji: "📚"},
		{ID: "u06", Name: "Christian", Emoji: "🏔️"},
		{ID: "u07", Name: "Markus", Emoji: "🚴"},
		{ID: "u08", Name: "Daniel", Emoji: "🎬"},
		{ID: "u09", Name: "Sebastian", Emoji: "💻"},
		{ID: "u10", Name: "Patrick", Emoji: "🎯"},
		{ID: "u11", Name: "Florian", Emoji: "🍕"},
		{ID: "u12", Name: "Tobias", Emoji: "🏋️"},
		{ID: "u13", Name: "Martin", Emoji: "🎵"},
		{ID: "u14", Name: "Philipp", Emoji: "🎨"},
		{ID: "u15", Name: "Jan", Emoji: "🏀"},
	}

	// Zeitraum: alle Mock-Jahre bis heute. Nur das laufende Jahr zu füllen
	// ließe die Archivjahre leer (alle immer da) – zum Durchklicken taugt
	// das nicht.
	start := p.Start
	for _, s := range seasons {
		if s.Start.Before(start) {
			start = s.Start
		}
	}
	thursdays := generateThursdays(start, p.EffectiveEnd())
	rng := rand.New(rand.NewSource(42))

	// Sperrtage wie im echten Kalender: Weihnachten/Neujahr und zwei
	// Wochen Sommerpause.
	var excluded []time.Time
	for _, d := range thursdays {
		switch {
		case d.Month() == time.December && d.Day() >= 24,
			d.Month() == time.January && d.Day() == 1,
			d.Month() == time.August && d.Day() >= 8 && d.Day() <= 21:
			excluded = append(excluded, d)
		}
	}

	excludedSet := make(map[string]bool, len(excluded))
	for _, d := range excluded {
		excludedSet[timeutil.FormatISO(d)] = true
	}

	// Per user: assign a "reliability" tier and randomly mark them absent.
	excuses := []string{
		"bin raus", "muss arbeiten", "krank", "kind krank",
		"familienbesuch", "schaffs heut nicht",
		"komme heute leider nicht", "auswärtstermin",
	}

	var absences []Absence
	for i, u := range users {
		// reliability: ~ from 0.95 (always there) to 0.40 (often gone)
		reliability := 0.95 - float64(i)*0.04
		for _, day := range thursdays {
			if excludedSet[timeutil.FormatISO(day)] {
				continue
			}
			if rng.Float64() > reliability {
				var msg *string
				if rng.Float64() < 0.85 {
					m := excuses[rng.Intn(len(excuses))]
					msg = &m
				}
				absences = append(absences, Absence{
					UserID:  u.ID,
					Date:    day,
					Message: msg,
				})
			}
		}
	}

	m := &Mock{users: users, absences: absences, excludedDays: excluded, seasons: seasons,
		ml: sampleMLItems()}
	m.seedStrafen(thursdays, excludedSet)
	return m
}

// seedStrafen legt ein paar Strafen an – offene und beglichene –, damit die
// Kasse im Mock nicht leer ist. Fehltage-Strafen erkennt die Seite ohnehin
// selbst aus den Absagen.
func (m *Mock) seedStrafen(thursdays []time.Time, excluded map[string]bool) {
	var valid []time.Time
	for _, d := range thursdays {
		if !excluded[timeutil.FormatISO(d)] {
			valid = append(valid, d)
		}
	}
	at := func(back int) (time.Time, bool) {
		if back >= len(valid) {
			return time.Time{}, false
		}
		return valid[len(valid)-1-back], true
	}
	paid := func(d time.Time) *time.Time { t := d.AddDate(0, 0, 14); return &t }
	seed := []struct {
		user   string
		back   int
		art    penalty.Art
		betrag int
		paid   bool
	}{
		{"u09", 3, penalty.ArtNoShow, 50, false},
		{"u12", 25, penalty.ArtNoShow, 50, true},
		{"u14", 20, penalty.ArtNoShow, 50, true},
		{"u02", 14, penalty.ArtFehltage, 0, false},
		{"u11", 40, penalty.ArtFehltage, 0, true},
	}
	for _, s := range seed {
		d, ok := at(s.back)
		if !ok {
			continue
		}
		m.nextStrafeID++
		r := penalty.Row{
			ID: m.nextStrafeID, UserID: s.user, Art: s.art,
			Datum: timeutil.StartOfDay(d), Betrag: s.betrag,
			Status: penalty.StatusOffen, CreatedAt: d,
		}
		if s.paid {
			r.Status = penalty.StatusBeglichen
			r.BeglichenAm = paid(d)
		}
		m.strafen = append(m.strafen, r)
	}
}

// --- Stammtischjahre: Mock (feste Liste, siehe DefaultSeasons) ---

func (m *Mock) ListSeasons(_ context.Context) ([]Season, error) {
	out := make([]Season, len(m.seasons))
	copy(out, m.seasons)
	return out, nil
}

func (m *Mock) SeasonAt(_ context.Context, t time.Time) (Season, error) {
	for _, s := range m.seasons {
		if s.Contains(t) {
			return s, nil
		}
	}
	return Season{}, fmt.Errorf("%w: %s", domain.ErrNoSeason, t.Format("2006-01-02"))
}

func (m *Mock) SeasonByLabel(_ context.Context, label string) (Season, error) {
	for _, s := range m.seasons {
		if s.Label == label {
			return s, nil
		}
	}
	return Season{}, fmt.Errorf("%w: %q", domain.ErrNoSeason, label)
}

// MoveSeasonStart spiegelt sharedstore.MoveSeasonStart: m.seasons ist
// neuestes zuerst, das Vorjahr steht also direkt dahinter.
func (m *Mock) MoveSeasonStart(_ context.Context, label string, start time.Time) error {
	start = domain.DateOnly(start)
	for i := range m.seasons {
		if m.seasons[i].Label != label {
			continue
		}
		m.seasons[i].Start = start
		if i+1 < len(m.seasons) {
			m.seasons[i+1].End = start.AddDate(0, 0, -1)
		}
		return nil
	}
	return fmt.Errorf("%w: %q", domain.ErrNoSeason, label)
}

func (m *Mock) AddSeason(_ context.Context, label string, start, end time.Time) error {
	s := Season{ID: int64(len(m.seasons) + 1), Label: label}
	s.Start, s.End = domain.DateOnly(start), domain.DateOnly(end)
	m.seasons = append([]Season{s}, m.seasons...)
	return nil
}

func generateThursdays(start, end time.Time) []time.Time {
	var out []time.Time
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Thursday {
			out = append(out, d)
		}
	}
	return out
}

func (m *Mock) ListUsers(_ context.Context) ([]User, error) {
	out := make([]User, len(m.users))
	copy(out, m.users)
	return out, nil
}

func (m *Mock) GetUser(_ context.Context, userID string) (*User, error) {
	for i := range m.users {
		if m.users[i].ID == userID {
			u := m.users[i]
			return &u, nil
		}
	}
	return nil, nil
}

func (m *Mock) ListThursdays(_ context.Context, p timeutil.Period) ([]time.Time, error) {
	excluded := make(map[string]bool, len(m.excludedDays))
	for _, d := range m.excludedDays {
		excluded[timeutil.FormatISO(d)] = true
	}
	all := generateThursdays(p.Start, p.EffectiveEnd())
	out := make([]time.Time, 0, len(all))
	for _, d := range all {
		if !excluded[timeutil.FormatISO(d)] {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].After(out[j]) })
	return out, nil
}

func (m *Mock) ListExcludedDays(_ context.Context, p timeutil.Period) ([]time.Time, error) {
	out := make([]time.Time, 0, len(m.excludedDays))
	for _, d := range m.excludedDays {
		if (d.Equal(p.Start) || d.After(p.Start)) && (d.Equal(p.End) || d.Before(p.End)) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].After(out[j]) })
	return out, nil
}

func (m *Mock) ListAbsences(_ context.Context, p timeutil.Period) ([]Absence, error) {
	end := p.EffectiveEnd()
	out := make([]Absence, 0)
	for _, a := range m.absences {
		if (a.Date.Equal(p.Start) || a.Date.After(p.Start)) && (a.Date.Equal(end) || a.Date.Before(end)) {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].UserID < out[j].UserID
	})
	return out, nil
}

// AchievementSignals: der Mock kennt keine Uhrzeiten und Nachrichten.
func (m *Mock) AchievementSignals(context.Context, timeutil.Period) (sharedstore.AchievementSignals, error) {
	return sharedstore.AchievementSignals{}, nil
}

func (m *Mock) Leaderboard(ctx context.Context, p timeutil.Period) ([]LeaderboardRow, error) {
	thursdays, _ := m.ListThursdays(ctx, p)
	thursdayCount := len(thursdays)

	// Nur Absagen im Zeitraum – der Mock hält Daten aller Jahre.
	inPeriod, _ := m.ListAbsences(ctx, p)
	absenceByUser := make(map[string][]time.Time)
	for _, a := range inPeriod {
		absenceByUser[a.UserID] = append(absenceByUser[a.UserID], a.Date)
	}

	rows := make([]LeaderboardRow, 0, len(m.users))
	for _, u := range m.users {
		away := len(absenceByUser[u.ID])
		attend := thursdayCount - away
		if attend < 0 {
			attend = 0
		}
		var pct float64
		if thursdayCount > 0 {
			pct = float64(attend) / float64(thursdayCount) * 100
		}
		streak := computeStreakMock(thursdays, absenceByUser[u.ID])
		rows = append(rows, LeaderboardRow{
			UserID:          u.ID,
			UserName:        u.Name,
			EffectiveStart:  p.Start,
			ThursdayCount:   thursdayCount,
			AttendanceCount: attend,
			AwayCount:       away,
			AttendPercent:   pct,
			Streak:          streak,
		})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].AttendanceCount != rows[j].AttendanceCount {
			return rows[i].AttendanceCount > rows[j].AttendanceCount
		}
		if rows[i].AttendPercent != rows[j].AttendPercent {
			return rows[i].AttendPercent > rows[j].AttendPercent
		}
		return rows[i].UserName < rows[j].UserName
	})
	return rows, nil
}

func (m *Mock) ListUserAbsences(ctx context.Context, p timeutil.Period, userID string) ([]Absence, error) {
	all, err := m.ListAbsences(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Absence, 0)
	for _, a := range all {
		if a.UserID == userID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *Mock) AbsencesOn(_ context.Context, date time.Time) ([]Absence, error) {
	iso := timeutil.FormatISO(date)
	out := make([]Absence, 0)
	for _, a := range m.absences {
		if timeutil.FormatISO(a.Date) == iso {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, nil
}

func (m *Mock) IsExcludedDay(_ context.Context, date time.Time) (bool, error) {
	iso := timeutil.FormatISO(date)
	for _, d := range m.excludedDays {
		if timeutil.FormatISO(d) == iso {
			return true, nil
		}
	}
	return false, nil
}

func (m *Mock) ThursdayStrip(_ context.Context, p timeutil.Period, limit int) ([]StripDay, error) {
	excluded := make(map[string]bool, len(m.excludedDays))
	for _, d := range m.excludedDays {
		excluded[timeutil.FormatISO(d)] = true
	}
	away := make(map[string]int)
	for _, a := range m.absences {
		away[timeutil.FormatISO(a.Date)]++
	}

	today := timeutil.StartOfDay(time.Now())
	var days []time.Time
	for _, d := range generateThursdays(p.Start, p.EffectiveEnd()) {
		if !d.After(today) {
			days = append(days, d)
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].After(days[j]) })
	if limit > 0 && len(days) > limit {
		days = days[:limit]
	}
	for i, j := 0, len(days)-1; i < j; i, j = i+1, j-1 {
		days[i], days[j] = days[j], days[i]
	}

	out := make([]StripDay, 0, len(days))
	for _, d := range days {
		k := timeutil.FormatISO(d)
		out = append(out, StripDay{Date: d, Excluded: excluded[k], Away: away[k]})
	}
	return out, nil
}

func (m *Mock) InsertAbsence(_ context.Context, userID string, date time.Time, message *string) error {
	day := timeutil.StartOfDay(date)
	for i := range m.absences {
		if m.absences[i].UserID == userID && timeutil.FormatISO(m.absences[i].Date) == timeutil.FormatISO(day) {
			m.absences[i].Message = message // upsert
			return nil
		}
	}
	m.absences = append(m.absences, Absence{UserID: userID, Date: day, Message: message})
	return nil
}

func (m *Mock) DeleteAbsence(_ context.Context, userID string, date time.Time) error {
	out := m.absences[:0]
	for _, a := range m.absences {
		if a.UserID == userID && timeutil.FormatISO(a.Date) == timeutil.FormatISO(date) {
			continue
		}
		out = append(out, a)
	}
	m.absences = out
	return nil
}

func (m *Mock) ToggleAbsence(ctx context.Context, userID string, date time.Time) (bool, error) {
	iso := timeutil.FormatISO(date)
	for _, a := range m.absences {
		if a.UserID == userID && timeutil.FormatISO(a.Date) == iso {
			return false, m.DeleteAbsence(ctx, userID, date)
		}
	}
	return true, m.InsertAbsence(ctx, userID, date, nil)
}

func (m *Mock) InsertExcludedDay(_ context.Context, date time.Time) error {
	day := timeutil.StartOfDay(date)
	for _, d := range m.excludedDays {
		if timeutil.FormatISO(d) == timeutil.FormatISO(day) {
			return nil
		}
	}
	m.excludedDays = append(m.excludedDays, day)
	return nil
}

func (m *Mock) DeleteExcludedDay(_ context.Context, date time.Time) error {
	out := m.excludedDays[:0]
	for _, d := range m.excludedDays {
		if timeutil.FormatISO(d) == timeutil.FormatISO(date) {
			continue
		}
		out = append(out, d)
	}
	m.excludedDays = out
	return nil
}

// sampleTraces liefert ein paar Beispiel-Aufzeichnungen, damit die Verlauf-Ansicht
// auch ohne DB (Mock-Modus) etwas Sinnvolles zeigt.
func sampleTraces() []Trace {
	base := time.Date(2026, 6, 25, 20, 12, 0, 0, time.Local) // ein Donnerstag
	return []Trace{
		{
			ID: 3, CreatedAt: base, UserName: "Tobi", Message: "bin heute leider raus",
			MessageType: "conversation", Path: "classify", Classification: "false", Action: "marked_absent",
			RemoteJid: "000000000000-0000000000@g.us", UserID: "49170...@s.whatsapp.net",
			RawPayload: "{\n  \"data\": { \"messageType\": \"conversation\" }\n}",
			Steps: []TraceStep{
				{Node: "received", Outcome: "info", Label: "Webhook empfangen", Detail: "Tobi · Typ \"conversation\""},
				{Node: "check_statistik", Outcome: "info", Label: "\"statistik\"?", Detail: "nein"},
				{Node: "guard_type", Outcome: "pass", Label: "messageType == conversation?", Detail: "ja"},
				{Node: "guard_group", Outcome: "pass", Label: "Zumba-Gruppe?", Detail: "ja"},
				{Node: "guard_thursday", Outcome: "pass", Label: "Donnerstag?", Detail: "Thu, 2026-06-25"},
				{Node: "classify", Outcome: "info", Label: "Classifier (Gemini)", Detail: "→ false (roh: \"false\" · gemini-2.5-flash)"},
				{Node: "mark_absent", Outcome: "pass", Label: "Absage: DB-Insert", Detail: "eingetragen für 2026-06-25"},
			},
		},
		{
			ID: 2, CreatedAt: base.Add(-3 * time.Minute), UserName: "Hiller", Message: "statistik",
			MessageType: "conversation", Path: "statistik", RemoteJid: "000000000000-0000000000@g.us",
			Steps: []TraceStep{
				{Node: "received", Outcome: "info", Label: "Webhook empfangen", Detail: "Hiller · Typ \"conversation\""},
				{Node: "check_statistik", Outcome: "pass", Label: "\"statistik\"?", Detail: "ja"},
				{Node: "build_stats", Outcome: "pass", Label: "Statistik berechnen", Detail: "15 Nutzer"},
				{Node: "send_stats", Outcome: "pass", Label: "An Gruppe senden", Detail: "→ Zumba-Gruppe"},
			},
		},
		{
			ID: 1, CreatedAt: base.Add(-30 * time.Minute), UserName: "Michl", Message: "",
			MessageType: "imageMessage", Path: "ignored", RemoteJid: "000000000000-0000000000@g.us",
			Steps: []TraceStep{
				{Node: "received", Outcome: "info", Label: "Webhook empfangen", Detail: "Michl · Typ \"imageMessage\""},
				{Node: "check_statistik", Outcome: "info", Label: "\"statistik\"?", Detail: "nein"},
				{Node: "guard_type", Outcome: "fail", Label: "messageType == conversation?", Detail: "nein: imageMessage"},
				{Node: "ignored", Outcome: "info", Label: "Ignoriert", Detail: "kein conversation-Event"},
			},
		},
	}
}

func (m *Mock) ListTraces(_ context.Context, limit int) ([]Trace, error) {
	traces := sampleTraces()
	if limit > 0 && limit < len(traces) {
		traces = traces[:limit]
	}
	return traces, nil
}

func (m *Mock) GetTrace(_ context.Context, id int64) (*Trace, error) {
	for _, t := range sampleTraces() {
		if t.ID == id {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("GetTrace: trace %d nicht gefunden", id)
}

// computeStreakMock walks Thursdays newest-first; returns +N for an attendance
// run from now, -N for an absence run.
func computeStreakMock(thursdaysDesc []time.Time, absenceDates []time.Time) int {
	if len(thursdaysDesc) == 0 {
		return 0
	}
	absent := make(map[string]bool, len(absenceDates))
	for _, d := range absenceDates {
		absent[timeutil.FormatISO(d)] = true
	}
	first := absent[timeutil.FormatISO(thursdaysDesc[0])]
	count := 0
	for _, d := range thursdaysDesc {
		if absent[timeutil.FormatISO(d)] != first {
			break
		}
		count++
	}
	if first {
		return -count
	}
	return count
}

// --- ML-Daten: Beispieldaten für den Mock-Betrieb (in-memory, Label-
// Änderungen bleiben bis zum Neustart erhalten) ---

func sampleMLItems() map[MLQuelle][]MLItem {
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	base := time.Date(2026, 7, 23, 18, 30, 0, 0, time.Local)
	labeled := base.Add(24 * time.Hour)
	items := map[MLQuelle][]MLItem{
		MLWhatsapp: {
			{ID: 5, CreatedAt: base.Add(90 * time.Minute), UserName: "Sepp",
				Message: "Muss mi heut abmelden ❌", GeminiLabel: s("false"),
				ModelLabel: s("false"), ModelConfidence: f(0.97),
				DecidedBy: "modell", ModelVersion: "NB-LogReg 0.2.0"},
			{ID: 4, CreatedAt: base.Add(60 * time.Minute), UserName: "Tobi",
				Message: "Bei mir wirds bissi später ✌🏻", GeminiLabel: s("true"),
				ModelLabel: s("invalid"), ModelConfidence: f(0.48), Label: s("invalid")},
			{ID: 3, CreatedAt: base.Add(40 * time.Minute), UserName: "Max",
				Message: "Schau ma moi wie's Wetter wird", GeminiLabel: s("invalid"),
				ModelLabel: s("invalid"), ModelConfidence: f(0.88), Label: s("invalid"),
				LabeledAt: &labeled},
			{ID: 2, CreatedAt: base.Add(20 * time.Minute), UserName: "Flo",
				Message: "Gruzefix.... Nullinger", GeminiLabel: s("false"),
				ModelLabel: s("invalid"), ModelConfidence: f(0.61), Label: s("false")},
			{ID: 1, CreatedAt: base, UserName: "Basti",
				Message: "I bin dabei heit 🍻", GeminiLabel: s("true")},
		},
		MLManuell: {
			{ID: 3, CreatedAt: time.Date(2026, 7, 27, 10, 12, 0, 0, time.Local),
				Message: "i kimm heid ned, sorry", ModelLabel: s("false"), ModelConfidence: f(0.93)},
			{ID: 2, CreatedAt: time.Date(2026, 7, 27, 10, 10, 0, 0, time.Local),
				Message: "mal schauen ob i's schaff", ModelLabel: s("invalid"), ModelConfidence: f(0.81),
				Label: s("invalid")},
			{ID: 1, CreatedAt: time.Date(2026, 7, 27, 10, 8, 0, 0, time.Local),
				Message: "bin am start heit", ModelLabel: s("invalid"), ModelConfidence: f(0.52),
				Label: s("true"), LabeledAt: &labeled},
		},
		MLSynthetics: {
			{ID: 3, CreatedAt: base, Message: "kimm ned, mei Oide hod Geburtstog",
				GeneratedLabel: s("false"), Art: "echt", Sprache: "bairisch_stark", BatchID: "mock-1"},
			{ID: 2, CreatedAt: base, Message: "👍",
				GeneratedLabel: s("invalid"), Art: "emoji", Sprache: "hochdeutsch", BatchID: "mock-1"},
			{ID: 1, CreatedAt: base, Message: "Termin is ausgfoin ❌ also bin i dabei 🍻",
				GeneratedLabel: s("true"), Art: "haertefall", Sprache: "bairisch_leicht", BatchID: "mock-1"},
		},
	}
	for q := range items {
		for i := range items[q] {
			items[q][i].Quelle = q
		}
	}
	return items
}

func (m *Mock) ListMLItems(_ context.Context, q MLQuelle, f MLFilter) ([]MLItem, error) {
	m.mlMu.Lock()
	defer m.mlMu.Unlock()
	if !q.Valid() {
		return nil, fmt.Errorf("unbekannte Quelle %q", q)
	}
	var out []MLItem
	for _, it := range m.ml[q] {
		switch f.Status {
		case MLOffen:
			if !it.Offen() {
				continue
			}
		case MLGeprueft:
			if it.Offen() {
				continue
			}
		case MLAbweichung:
			if q == MLWhatsapp && ptrEq(it.GeminiLabel, it.ModelLabel) {
				continue
			}
		}
		if f.Label != "" && (it.Label == nil || *it.Label != f.Label) {
			continue
		}
		if f.Query != "" && !strings.Contains(strings.ToLower(it.Message), strings.ToLower(f.Query)) {
			continue
		}
		out = append(out, it)
	}
	if f.Limit > 0 && f.Limit < len(out) {
		out = out[:f.Limit]
	}
	return out, nil
}

func (m *Mock) MLCounts(_ context.Context, q MLQuelle) (MLCounts, error) {
	m.mlMu.Lock()
	defer m.mlMu.Unlock()
	var c MLCounts
	for _, it := range m.ml[q] {
		c.Total++
		switch {
		case it.Offen():
			c.Offen++
		case it.Verworfen:
			c.Verworfen++
		default:
			c.Geprueft++
			if it.Label != nil {
				switch *it.Label {
				case "true":
					c.Zusage++
				case "false":
					c.Absage++
				case "invalid":
					c.Invalid++
				}
			}
		}
	}
	return c, nil
}

func (m *Mock) LabelMLItem(_ context.Context, q MLQuelle, id int64, label string) (*MLItem, error) {
	return m.updateMLItem(q, id, func(it *MLItem) {
		it.Label = &label
		it.Verworfen = false
	})
}

func (m *Mock) DiscardMLSynthetic(_ context.Context, id int64) (*MLItem, error) {
	return m.updateMLItem(MLSynthetics, id, func(it *MLItem) {
		it.Label = nil
		it.Verworfen = true
	})
}

func (m *Mock) updateMLItem(q MLQuelle, id int64, change func(*MLItem)) (*MLItem, error) {
	m.mlMu.Lock()
	defer m.mlMu.Unlock()
	items := m.ml[q]
	for i := range items {
		if items[i].ID == id {
			change(&items[i])
			now := time.Now()
			items[i].LabeledAt = &now
			it := items[i]
			return &it, nil
		}
	}
	return nil, fmt.Errorf("%s-Eintrag %d nicht gefunden", q, id)
}

func ptrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// MLShadowStats zählt die Whatsapp-Beispiele wie die echte Query.
func (m *Mock) MLShadowStats(_ context.Context) (MLShadowStats, error) {
	m.mlMu.Lock()
	defer m.mlMu.Unlock()
	st := MLShadowStats{}
	per := map[string]*MLLabelStat{}
	for _, it := range m.ml[MLWhatsapp] {
		gemini := ""
		if it.GeminiLabel != nil {
			gemini = *it.GeminiLabel
		}
		agree := it.ModelLabel != nil && *it.ModelLabel == gemini
		st.Total++
		if it.ModelLabel != nil {
			st.WithModel++
		}
		if agree {
			st.Agree++
		}
		if it.Label != nil {
			st.Verified++
		}
		ls, ok := per[gemini]
		if !ok {
			ls = &MLLabelStat{Label: gemini}
			per[gemini] = ls
		}
		ls.Total++
		if agree {
			ls.Agree++
		}
	}
	for _, label := range []string{"false", "invalid", "true"} {
		if ls, ok := per[label]; ok {
			st.PerLabel = append(st.PerLabel, *ls)
		}
	}
	return st, nil
}

// --- Manueller ML-Test: Mock ---

func (m *Mock) InsertMLTest(_ context.Context, _, _ string, _ float64) (int64, error) {
	return 1, nil
}

func (m *Mock) ListMLTests(_ context.Context, limit int) ([]MLTestMessage, error) {
	s := func(v string) *string { return &v }
	out := []MLTestMessage{
		{ID: 3, CreatedAt: time.Date(2026, 7, 27, 10, 12, 0, 0, time.Local),
			Message: "i kimm heid ned, sorry", ModelLabel: "false", ModelConfidence: 0.93},
		{ID: 2, CreatedAt: time.Date(2026, 7, 27, 10, 10, 0, 0, time.Local),
			Message: "mal schauen ob i's schaff", ModelLabel: "invalid", ModelConfidence: 0.81,
			ExpectedLabel: s("invalid")},
		{ID: 1, CreatedAt: time.Date(2026, 7, 27, 10, 8, 0, 0, time.Local),
			Message: "bin am start heit", ModelLabel: "invalid", ModelConfidence: 0.52,
			ExpectedLabel: s("true")},
	}
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (m *Mock) JudgeMLTest(ctx context.Context, id int64, expectedLabel string) (*MLTestMessage, error) {
	tests, _ := m.ListMLTests(ctx, 0)
	for _, t := range tests {
		if t.ID == id {
			t.ExpectedLabel = &expectedLabel
			return &t, nil
		}
	}
	return nil, fmt.Errorf("JudgeMLTest: Eintrag %d nicht gefunden", id)
}

func (m *Mock) DeleteMLTest(_ context.Context, _ int64) error { return nil }

// --- Strafen: Mock (in-memory; Auto-Strafen entstehen wie im echten Betrieb
// aus den generierten Abwesenheiten) ---

func (m *Mock) ListSeasonStrafen(_ context.Context, season Season) ([]penalty.Row, error) {
	var out []penalty.Row
	for _, r := range m.strafen {
		if season.Contains(r.Datum) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (m *Mock) InsertAutoStrafe(_ context.Context, userID string, datum time.Time) error {
	for _, r := range m.strafen {
		if r.Art == penalty.ArtFehltage && r.UserID == userID &&
			timeutil.FormatISO(r.Datum) == timeutil.FormatISO(datum) {
			return nil
		}
	}
	m.nextStrafeID++
	m.strafen = append(m.strafen, penalty.Row{
		ID: m.nextStrafeID, UserID: userID, Art: penalty.ArtFehltage,
		Datum: timeutil.StartOfDay(datum), Status: penalty.StatusOffen,
		CreatedAt: time.Now(),
	})
	return nil
}

func (m *Mock) InsertNoShowStrafe(_ context.Context, userID string, datum time.Time, betrag int) error {
	m.nextStrafeID++
	m.strafen = append(m.strafen, penalty.Row{
		ID: m.nextStrafeID, UserID: userID, Art: penalty.ArtNoShow,
		Datum: timeutil.StartOfDay(datum), Betrag: betrag,
		Status: penalty.StatusOffen, CreatedAt: time.Now(),
	})
	return nil
}

func (m *Mock) BegleicheStrafe(_ context.Context, id int64) error {
	for i := range m.strafen {
		if m.strafen[i].ID == id && m.strafen[i].Status == penalty.StatusOffen {
			now := time.Now()
			m.strafen[i].Status = penalty.StatusBeglichen
			m.strafen[i].BeglichenAm = &now
			return nil
		}
	}
	return fmt.Errorf("BegleicheStrafe: keine offene Strafe %d", id)
}

func (m *Mock) LoescheStrafe(_ context.Context, id int64) error {
	for i := range m.strafen {
		if m.strafen[i].ID == id && m.strafen[i].Status != penalty.StatusGeloescht {
			now := time.Now()
			m.strafen[i].Status = penalty.StatusGeloescht
			m.strafen[i].GeloeschtAm = &now
			return nil
		}
	}
	return fmt.Errorf("LoescheStrafe: Strafe %d nicht gefunden", id)
}

// --- Bild-Designs: Mock (in-memory, Startrotation wie auf Staging) ---

func (m *Mock) CardSettings(context.Context) (CardSettings, error) {
	if !m.cards.RotationGesetzt {
		m.cards.RotationGesetzt = true
		m.cards.Rotation = []string{"arena", "formular", "wrapped", "bierdeckel", "zeitung"}
		m.cards.UpdatedAt = time.Now()
	}
	return m.cards, nil
}

func (m *Mock) SetCardRotation(ctx context.Context, rotation []string) error {
	m.CardSettings(ctx)
	m.cards.Rotation, m.cards.UpdatedAt = rotation, time.Now()
	return nil
}

func (m *Mock) SetNextCard(ctx context.Context, tag time.Time, style string) error {
	m.CardSettings(ctx)
	m.cards.Naechster, m.cards.UpdatedAt = nil, time.Now()
	if style != "" {
		m.cards.Naechster = &sharedstore.NextCard{Tag: tag, Style: style}
	}
	return nil
}

func (m *Mock) SetYearlyCard(ctx context.Context, style, format string) error {
	m.CardSettings(ctx)
	m.cards.YearlyStyle, m.cards.YearlyFormat, m.cards.UpdatedAt = style, format, time.Now()
	return nil
}

// --- KI-Modell: Mock (in-memory, Startwerte wie im Deployment) ---

func (m *Mock) ClassifierModels(context.Context) (ClassifierModels, error) {
	if m.classifier.Primary.Model == "" && m.classifier.Fallback.Model == "" {
		m.classifier.Primary.Model = "gemma-4-31b-it"
		m.classifier.Fallback.Model = "gemini-3.8-flash"
	}
	return m.classifier, nil
}

func (m *Mock) SetClassifierModel(_ context.Context, rolle, model string) error {
	set := sharedstore.ClassifierModel{Model: model, UpdatedAt: time.Now()}
	switch rolle {
	case sharedstore.ClassifierPrimary:
		m.classifier.Primary = set
	case sharedstore.ClassifierFallback:
		m.classifier.Fallback = set
	default:
		return fmt.Errorf("SetClassifierModel: unbekannte Rolle %q", rolle)
	}
	return nil
}

func (m *Mock) ClassifierEntscheider(context.Context) (Entscheider, error) {
	if m.entscheider.Wer == "" {
		return Entscheider{Wer: sharedstore.EntscheiderGemini}, nil
	}
	return m.entscheider, nil
}

func (m *Mock) SetClassifierEntscheider(_ context.Context, wer string) error {
	if wer != sharedstore.EntscheiderGemini && wer != sharedstore.EntscheiderModell {
		return fmt.Errorf("unbekannt: %q", wer)
	}
	m.entscheider = Entscheider{Wer: wer, UpdatedAt: time.Now()}
	return nil
}

// --- Tisch-Erinnerung: Mock (in-memory, mit einem Beispiel-Entwurf für den
// nächsten Donnerstag, damit die Seite ohne Bot etwas zeigt) ---

func (m *Mock) wirtInit() {
	if m.wirt != nil {
		return
	}
	m.wirt = &WirtSettings{Versand: true, Model: "gemini-3.5-flash-lite"}
	now := time.Now()
	next := timeutil.StartOfDay(now).AddDate(0, 0, (int(time.Thursday)-int(now.Weekday())+7)%7)
	gesendet := next.AddDate(0, 0, -7).Add(16 * time.Hour)
	m.wirtTage = map[string]*WirtNachricht{
		timeutil.FormatISO(next): {
			Tag: next, Model: "gemini-3.5-flash-lite", Quelle: sharedstore.WirtQuelleAuto, ErzeugtAm: now,
			Text: "Servus {wirt} 👋\nder Donnerstag ruft und wir folgen brav. Magst du uns heute Abend bitte wieder unseren Tisch freihalten? 🙏\nVielen Dank – wir freuen uns schon!",
		},
		timeutil.FormatISO(next.AddDate(0, 0, -7)): {
			Tag: next.AddDate(0, 0, -7), Model: "gemini-3.5-flash-lite", Quelle: sharedstore.WirtQuelleAuto,
			ErzeugtAm: gesendet.Add(-6 * time.Hour), GesendetAm: &gesendet, GesendetAls: sharedstore.WirtAlsKI,
			Text: "Griaß di {wirt}! Es ist wieder so weit: Stammtisch 🍻\nWärst du so lieb und hältst uns heute Abend unseren Tisch frei?\nDanke dir, bis später!",
		},
	}
}

func (m *Mock) WirtSettings(context.Context) (WirtSettings, error) {
	m.wirtInit()
	return *m.wirt, nil
}

func (m *Mock) SetWirtVersand(_ context.Context, versand bool) error {
	m.wirtInit()
	m.wirt.Versand, m.wirt.UpdatedAt = versand, time.Now()
	return nil
}

func (m *Mock) SetWirtModel(_ context.Context, model string) error {
	m.wirtInit()
	m.wirt.Model, m.wirt.UpdatedAt = model, time.Now()
	return nil
}

func (m *Mock) WirtNachricht(_ context.Context, tag time.Time) (*WirtNachricht, error) {
	m.wirtInit()
	n, ok := m.wirtTage[timeutil.FormatISO(tag)]
	if !ok {
		return nil, nil
	}
	kopie := *n
	return &kopie, nil
}

func (m *Mock) ListWirtNachrichten(_ context.Context, limit int) ([]WirtNachricht, error) {
	m.wirtInit()
	out := make([]WirtNachricht, 0, len(m.wirtTage))
	for _, n := range m.wirtTage {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag.After(out[j].Tag) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *Mock) AdoptWirtText(_ context.Context, tag time.Time, text, model string) (bool, error) {
	m.wirtInit()
	key := timeutil.FormatISO(tag)
	if n, ok := m.wirtTage[key]; ok && n.GesendetAm != nil {
		return false, nil
	}
	m.wirtTage[key] = &WirtNachricht{Tag: tag, Text: text, Model: model, Quelle: sharedstore.WirtQuelleTest, ErzeugtAm: time.Now()}
	return true, nil
}

func (m *Mock) SetWirtAbgelehnt(_ context.Context, tag time.Time, abgelehnt bool) (bool, error) {
	m.wirtInit()
	n, ok := m.wirtTage[timeutil.FormatISO(tag)]
	if !ok || n.Text == "" || n.GesendetAm != nil {
		return false, nil
	}
	n.AbgelehntAm = nil
	if abgelehnt {
		now := time.Now()
		n.AbgelehntAm = &now
	}
	return true, nil
}
