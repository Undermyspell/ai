package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/templates/partials"
)

// seasonData bündelt, was Dashboard, Donnerstage und Mitglieder gemeinsam
// brauchen: die Rangliste und alle Donnerstage des Jahres bis heute (inkl.
// Sperrtage) mit Abmelde-Zahl – zusammen zwei Abfragen.
type seasonData struct {
	Board []store.LeaderboardRow
	Days  []store.StripDay // aufsteigend
}

func (s *Server) loadSeasonData(ctx context.Context, season store.Season) (seasonData, error) {
	board, err := s.store.Leaderboard(ctx, season.Period)
	if err != nil {
		return seasonData{}, fmt.Errorf("leaderboard: %w", err)
	}
	strip, err := s.store.ThursdayStrip(ctx, season.Period, 0)
	if err != nil {
		return seasonData{}, fmt.Errorf("strip: %w", err)
	}
	return seasonData{Board: board, Days: strip}, nil
}

// members zählt, wer an day schon dabei war – wer später eingestiegen ist,
// zählt an früheren Donnerstagen weder als anwesend noch als abgemeldet.
func (d seasonData) members(day time.Time) int {
	n := 0
	for _, r := range d.Board {
		if !r.EffectiveStart.After(day) {
			n++
		}
	}
	return n
}

func (d seasonData) present(sd store.StripDay) int {
	return max(d.members(sd.Date)-sd.Away, 0)
}

func (d seasonData) pct(sd store.StripDay) int {
	return partials.Pct(d.present(sd), d.members(sd.Date))
}

// valid sind die gezählten Donnerstage (ohne Sperrtage), aufsteigend.
func (d seasonData) valid() []store.StripDay {
	out := make([]store.StripDay, 0, len(d.Days))
	for _, sd := range d.Days {
		if !sd.Excluded {
			out = append(out, sd)
		}
	}
	return out
}

func (d seasonData) excludedCount() int {
	return len(d.Days) - len(d.valid())
}

// avgRate ist der Mittelwert der Quoten aller Mitglieder (wie bisher).
func avgRate(board []store.LeaderboardRow) int {
	if len(board) == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range board {
		sum += r.AttendPercent
	}
	return partials.Percent(sum / float64(len(board)))
}

// seasonQuery hält ?jahr= für Links fest, wenn ein Archivjahr angezeigt wird.
func seasonQuery(r *http.Request) string {
	if label := r.URL.Query().Get("jahr"); label != "" {
		return "?" + url.Values{"jahr": {label}}.Encode()
	}
	return ""
}

func dayTitle(d time.Time, present, total int, excluded bool) string {
	if excluded {
		return timeutil.FormatDE(d) + " – Sperrtag"
	}
	return fmt.Sprintf("%s – %d/%d da", timeutil.FormatDE(d), present, total)
}

// longDate: "2. Oktober 2026".
func longDate(t time.Time) string {
	return fmt.Sprintf("%d. %s %d", t.Day(), partials.MonthsLong[t.Month()-1], t.Year())
}

/* ── Dashboard ──────────────────────────────────────────────────────── */

// nextStammtisch: der nächste Donnerstag ab heute und der jüngste bis heute.
func (s *Server) nextStammtisch() partials.NextStammtisch {
	today := timeutil.StartOfDay(time.Now())
	inDays := (int(time.Thursday) - int(today.Weekday()) + 7) % 7
	next := today.AddDate(0, 0, inDays)
	last := today.AddDate(0, 0, -((int(today.Weekday()) - int(time.Thursday) + 7) % 7))
	return partials.NextStammtisch{
		Label:   "Do, " + partials.DM(next),
		InDays:  inDays,
		LastISO: timeutil.FormatISO(last),
	}
}

/* ── Donnerstage ────────────────────────────────────────────────────── */
