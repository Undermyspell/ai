package web

import (
	"context"
	"fmt"
	"time"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
	sharedstore "github.com/michael/zumba-shared/store"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
)

// spyStore implements store.Store: reads return empty/minimal data, writes are recorded.
type spyStore struct {
	insertedAbsence  string // "userId@date"
	deletedAbsence   string
	insertedExcluded string // "YYYY-MM-DD"
	deletedExcluded  string
	users            []store.User
	absences         []store.Absence

	seasons          []store.Season
	movedSeason      string // "label=YYYY-MM-DD" des letzten MoveSeasonStart
	addedSeason      string // "label=start..end" des letzten AddSeason
	strafen          []penalty.Row
	nextStrafeID     int64
	beglichenStrafe  int64
	geloeschteStrafe int64

	classifier store.ClassifierModels
	setModel   string // "rolle=model" des letzten SetClassifierModel

	cards store.CardSettings

	sperrtage []time.Time // Antwort von ListExcludedDays (im angefragten Zeitraum)

	wirt         store.WirtSettings
	wirtTag      *store.WirtNachricht // Antwort von WirtNachricht
	wirtVerlauf  []store.WirtNachricht
	wirtGefragt  string // Tag (YYYY-MM-DD) des letzten WirtNachricht/Set…/Adopt…
	wirtAdopt    string // "tag|model|text" des letzten AdoptWirtText
	wirtAdoptNo  bool   // AdoptWirtText meldet "schon gesendet"
	wirtAblehnen string // "tag=true|false" des letzten SetWirtAbgelehnt

	entscheider    store.Entscheider
	setEntscheider string // Wert des letzten SetClassifierEntscheider

	mlItems   []store.MLItem // Antwort von ListMLItems
	mlFilter  string         // "quelle:status:label" des letzten ListMLItems
	mlLabeled string         // "quelle/id=label" des letzten Labels
}

func newSpyStore() *spyStore {
	return &spyStore{
		users: []store.User{{ID: "u01", Name: "Max"}}, seasons: []store.Season{testSeason},
		wirt: store.WirtSettings{Versand: true, Model: "gemini-3.5-flash-lite"},
	}
}

// testSeason ist bewusst weit aufgespannt: die Tests sollen weder am
// Jahresende geklemmt noch als Archiv gesperrt werden (die Grenzlogik selbst
// prüft shared/domain bzw. TestArchivedSeason...).
var testSeason = store.Season{
	ID:    1,
	Label: "test",
	Period: domain.Period{
		Start: mustDate("2000-01-01"),
		End:   mustDate("2099-12-31"),
	},
}

// archivedSeason ist abgelaufen – Schreibzugriffe darauf müssen scheitern.
var archivedSeason = store.Season{
	ID:    2,
	Label: "2019",
	Period: domain.Period{
		Start: mustDate("2018-12-01"),
		End:   mustDate("2019-11-30"),
	},
}

func (s *spyStore) ListSeasons(context.Context) ([]store.Season, error) { return s.seasons, nil }

func (s *spyStore) MoveSeasonStart(_ context.Context, label string, start time.Time) error {
	s.movedSeason = label + "=" + timeutil.FormatISO(start)
	return nil
}

func (s *spyStore) AddSeason(_ context.Context, label string, start, end time.Time) error {
	s.addedSeason = label + "=" + timeutil.FormatISO(start) + ".." + timeutil.FormatISO(end)
	return nil
}

func (s *spyStore) SeasonAt(_ context.Context, t time.Time) (store.Season, error) {
	for _, sn := range s.seasons {
		if sn.Contains(t) {
			return sn, nil
		}
	}
	return store.Season{}, domain.ErrNoSeason
}

func (s *spyStore) SeasonByLabel(_ context.Context, label string) (store.Season, error) {
	for _, sn := range s.seasons {
		if sn.Label == label {
			return sn, nil
		}
	}
	return store.Season{}, domain.ErrNoSeason
}

func (s *spyStore) ListUsers(context.Context) ([]store.User, error) { return s.users, nil }
func (s *spyStore) GetUser(_ context.Context, userID string) (*store.User, error) {
	for i := range s.users {
		if s.users[i].ID == userID {
			u := s.users[i]
			return &u, nil
		}
	}
	return nil, nil
}
func (s *spyStore) ListThursdays(_ context.Context, _ timeutil.Period) ([]time.Time, error) {
	return []time.Time{mustDate("2026-01-01")}, nil
}
func (s *spyStore) ListExcludedDays(_ context.Context, p timeutil.Period) ([]time.Time, error) {
	var out []time.Time
	// Verglichen wird das Kalenderdatum, wie es die DB mit DATE tut.
	for _, d := range s.sperrtage {
		if iso := timeutil.FormatISO(d); iso >= timeutil.FormatISO(p.Start) && iso <= timeutil.FormatISO(p.End) {
			out = append(out, d)
		}
	}
	return out, nil
}
func (s *spyStore) ListAbsences(_ context.Context, _ timeutil.Period) ([]store.Absence, error) {
	return s.absences, nil
}
func (s *spyStore) AchievementSignals(context.Context, timeutil.Period) (sharedstore.AchievementSignals, error) {
	return sharedstore.AchievementSignals{}, nil
}
func (s *spyStore) Leaderboard(_ context.Context, _ timeutil.Period) ([]store.LeaderboardRow, error) {
	return nil, nil
}
func (s *spyStore) ListUserAbsences(_ context.Context, _ timeutil.Period, userID string) ([]store.Absence, error) {
	var out []store.Absence
	for _, a := range s.absences {
		if a.UserID == userID {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *spyStore) AbsencesOn(_ context.Context, date time.Time) ([]store.Absence, error) {
	var out []store.Absence
	for _, a := range s.absences {
		if timeutil.FormatISO(a.Date) == timeutil.FormatISO(date) {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *spyStore) IsExcludedDay(_ context.Context, _ time.Time) (bool, error) { return false, nil }
func (s *spyStore) ThursdayStrip(_ context.Context, _ timeutil.Period, _ int) ([]store.StripDay, error) {
	return nil, nil
}
func (s *spyStore) ToggleAbsence(ctx context.Context, userID string, date time.Time) (bool, error) {
	for _, a := range s.absences {
		if a.UserID == userID && timeutil.FormatISO(a.Date) == timeutil.FormatISO(date) {
			return false, s.DeleteAbsence(ctx, userID, date)
		}
	}
	return true, s.InsertAbsence(ctx, userID, date, nil)
}
func (s *spyStore) InsertAbsence(_ context.Context, userID string, date time.Time, _ *string) error {
	s.insertedAbsence = userID + "@" + timeutil.FormatISO(date)
	s.absences = append(s.absences, store.Absence{UserID: userID, Date: date})
	return nil
}
func (s *spyStore) DeleteAbsence(_ context.Context, userID string, date time.Time) error {
	s.deletedAbsence = userID + "@" + timeutil.FormatISO(date)
	return nil
}
func (s *spyStore) InsertExcludedDay(_ context.Context, date time.Time) error {
	s.insertedExcluded = timeutil.FormatISO(date)
	return nil
}
func (s *spyStore) DeleteExcludedDay(_ context.Context, date time.Time) error {
	s.deletedExcluded = timeutil.FormatISO(date)
	return nil
}

func (s *spyStore) ListTraces(_ context.Context, _ int) ([]store.Trace, error) { return nil, nil }
func (s *spyStore) GetTrace(_ context.Context, _ int64) (*store.Trace, error)  { return nil, nil }

func mustDate(s string) time.Time {
	d, err := timeutil.ParseISO(s)
	if err != nil {
		panic(err)
	}
	return d
}

func (s *spyStore) MLShadowStats(_ context.Context) (store.MLShadowStats, error) {
	return store.MLShadowStats{}, nil
}
func (s *spyStore) ListMLItems(_ context.Context, q store.MLQuelle, f store.MLFilter) ([]store.MLItem, error) {
	s.mlFilter = string(q) + ":" + f.Status + ":" + f.Label
	return s.mlItems, nil
}
func (s *spyStore) MLCounts(_ context.Context, _ store.MLQuelle) (store.MLCounts, error) {
	return store.MLCounts{}, nil
}
func (s *spyStore) LabelMLItem(_ context.Context, q store.MLQuelle, id int64, label string) (*store.MLItem, error) {
	s.mlLabeled = fmt.Sprintf("%s/%d=%s", q, id, label)
	now := time.Now()
	return &store.MLItem{Quelle: q, ID: id, Label: &label, LabeledAt: &now}, nil
}
func (s *spyStore) DiscardMLSynthetic(_ context.Context, id int64) (*store.MLItem, error) {
	s.mlLabeled = fmt.Sprintf("%s/%d=verworfen", store.MLSynthetics, id)
	now := time.Now()
	return &store.MLItem{Quelle: store.MLSynthetics, ID: id, Verworfen: true, LabeledAt: &now}, nil
}

func (s *spyStore) InsertMLTest(_ context.Context, _, _ string, _ float64) (int64, error) {
	return 1, nil
}
func (s *spyStore) ListMLTests(_ context.Context, _ int) ([]store.MLTestMessage, error) {
	return nil, nil
}
func (s *spyStore) JudgeMLTest(_ context.Context, id int64, expectedLabel string) (*store.MLTestMessage, error) {
	return &store.MLTestMessage{ID: id, ExpectedLabel: &expectedLabel}, nil
}

func (s *spyStore) DeleteMLTest(_ context.Context, _ int64) error { return nil }

func (s *spyStore) ListSeasonStrafen(_ context.Context, season store.Season) ([]penalty.Row, error) {
	var out []penalty.Row
	for _, r := range s.strafen {
		if season.Contains(r.Datum) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *spyStore) InsertAutoStrafe(_ context.Context, userID string, datum time.Time) error {
	for _, r := range s.strafen {
		if r.Art == penalty.ArtFehltage && r.UserID == userID && timeutil.FormatISO(r.Datum) == timeutil.FormatISO(datum) {
			return nil
		}
	}
	s.nextStrafeID++
	s.strafen = append(s.strafen, penalty.Row{
		ID: s.nextStrafeID, UserID: userID, Art: penalty.ArtFehltage,
		Datum: datum, Status: penalty.StatusOffen,
	})
	return nil
}
func (s *spyStore) InsertNoShowStrafe(_ context.Context, userID string, datum time.Time, betrag int) error {
	s.nextStrafeID++
	s.strafen = append(s.strafen, penalty.Row{
		ID: s.nextStrafeID, UserID: userID, Art: penalty.ArtNoShow,
		Datum: datum, Betrag: betrag, Status: penalty.StatusOffen,
	})
	return nil
}
func (s *spyStore) BegleicheStrafe(_ context.Context, id int64) error {
	s.beglichenStrafe = id
	now := time.Now()
	for i := range s.strafen {
		if s.strafen[i].ID == id {
			s.strafen[i].Status = penalty.StatusBeglichen
			s.strafen[i].BeglichenAm = &now
		}
	}
	return nil
}
func (s *spyStore) LoescheStrafe(_ context.Context, id int64) error {
	s.geloeschteStrafe = id
	now := time.Now()
	for i := range s.strafen {
		if s.strafen[i].ID == id {
			s.strafen[i].Status = penalty.StatusGeloescht
			s.strafen[i].GeloeschtAm = &now
		}
	}
	return nil
}

func (s *spyStore) ClassifierModels(context.Context) (store.ClassifierModels, error) {
	return s.classifier, nil
}

func (s *spyStore) SetClassifierModel(_ context.Context, rolle, model string) error {
	s.setModel = rolle + "=" + model
	return nil
}

func (s *spyStore) CardSettings(context.Context) (store.CardSettings, error) {
	return s.cards, nil
}

func (s *spyStore) SetCardRotation(_ context.Context, rotation []string) error {
	s.cards.RotationGesetzt, s.cards.Rotation = true, rotation
	return nil
}

func (s *spyStore) SetNextCard(_ context.Context, tag time.Time, style string) error {
	s.cards.Naechster = nil
	if style != "" {
		s.cards.Naechster = &sharedstore.NextCard{Tag: tag, Style: style}
	}
	return nil
}

func (s *spyStore) SetYearlyCard(_ context.Context, style, format string) error {
	s.cards.YearlyStyle, s.cards.YearlyFormat = style, format
	return nil
}

func (s *spyStore) ClassifierEntscheider(context.Context) (store.Entscheider, error) {
	if s.entscheider.Wer == "" {
		return store.Entscheider{Wer: "gemini"}, nil
	}
	return s.entscheider, nil
}

func (s *spyStore) SetClassifierEntscheider(_ context.Context, wer string) error {
	s.setEntscheider = wer
	s.entscheider = store.Entscheider{Wer: wer, UpdatedAt: time.Now()}
	return nil
}

func (s *spyStore) WirtSettings(context.Context) (store.WirtSettings, error) { return s.wirt, nil }

func (s *spyStore) SetWirtVersand(_ context.Context, versand bool) error {
	s.wirt.Versand = versand
	return nil
}

func (s *spyStore) SetWirtModel(_ context.Context, model string) error {
	s.wirt.Model = model
	return nil
}

func (s *spyStore) WirtNachricht(_ context.Context, tag time.Time) (*store.WirtNachricht, error) {
	s.wirtGefragt = timeutil.FormatISO(tag)
	return s.wirtTag, nil
}

func (s *spyStore) ListWirtNachrichten(context.Context, int) ([]store.WirtNachricht, error) {
	return s.wirtVerlauf, nil
}

func (s *spyStore) AdoptWirtText(_ context.Context, tag time.Time, text, model string) (bool, error) {
	if s.wirtAdoptNo {
		return false, nil
	}
	s.wirtAdopt = timeutil.FormatISO(tag) + "|" + model + "|" + text
	s.wirtTag = &store.WirtNachricht{Tag: tag, Text: text, Model: model, Quelle: sharedstore.WirtQuelleTest}
	return true, nil
}

func (s *spyStore) SetWirtAbgelehnt(_ context.Context, tag time.Time, abgelehnt bool) (bool, error) {
	s.wirtAblehnen = fmt.Sprintf("%s=%v", timeutil.FormatISO(tag), abgelehnt)
	if s.wirtTag == nil || s.wirtTag.Text == "" || s.wirtTag.GesendetAm != nil {
		return false, nil
	}
	s.wirtTag.AbgelehntAm = nil
	if abgelehnt {
		now := time.Now()
		s.wirtTag.AbgelehntAm = &now
	}
	return true, nil
}
