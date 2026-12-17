package web

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/michael/zumba-shared/achievements"
	"github.com/michael/zumba-shared/penalty"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/badges"
	"github.com/michael/zumba-admin-ui/web/emoji"
	"github.com/michael/zumba-admin-ui/web/templates/abzeichen"
	"github.com/michael/zumba-admin-ui/web/templates/partials"
)

// memberAchievements sind die bewerteten Abzeichen eines Mitglieds.
type memberAchievements struct {
	row     store.LeaderboardRow
	rank    int
	results []achievements.Result
}

func (m memberAchievements) earned() int {
	c := 0
	for _, r := range m.results {
		if r.Earned {
			c++
		}
	}
	return c
}

// achievementBoard sind die Abzeichen aller Mitglieder eines Jahres, in
// Ranglisten-Reihenfolge.
type achievementBoard struct {
	final   bool // Jahr vorbei: auch die Jahresend-Abzeichen sind vergeben
	members []memberAchievements
}

// holders zählt, wie viele Mitglieder ein Abzeichen haben.
func (b achievementBoard) holders() map[string]int {
	out := map[string]int{}
	for _, m := range b.members {
		for _, r := range m.results {
			if r.Earned {
				out[r.ID]++
			}
		}
	}
	return out
}

// loadAchievements bewertet die Abzeichen aller Mitglieder des Jahres – mit
// denselben Daten wie die Runde (Rangliste, Donnerstage ohne Sperrtage, alle
// Absagen, Strafenlage ohne Persistieren).
func (s *Server) loadAchievements(ctx context.Context, season store.Season) (achievementBoard, error) {
	data, err := s.loadSeasonData(ctx, season)
	if err != nil {
		return achievementBoard{}, err
	}
	abs, err := s.store.ListAbsences(ctx, season.Period)
	if err != nil {
		return achievementBoard{}, fmt.Errorf("absences: %w", err)
	}
	absences := map[string][]time.Time{}
	for _, a := range abs {
		absences[a.UserID] = append(absences[a.UserID], a.Date)
	}
	var thursdays, excluded []time.Time
	for _, sd := range data.Days {
		if sd.Excluded {
			excluded = append(excluded, sd.Date)
		} else {
			thursdays = append(thursdays, sd.Date)
		}
	}
	penalties := map[string]int{}
	for _, e := range s.memberFines(ctx, season).all {
		if e.Status != penalty.StatusGeloescht {
			penalties[e.UserID]++
		}
	}
	prev, earlier := s.achievementHistory(ctx, season)
	sig, err := s.store.AchievementSignals(ctx, season.Period)
	if err != nil {
		log.Printf("abzeichen: signale: %v (Doch dabei!/Frühaufsteher entfallen)", err)
	}
	asOf := timeutil.StartOfDay(time.Now())
	board := achievementBoard{final: !asOf.Before(timeutil.StartOfDay(season.End))}
	ranks := boardRanks(data.Board)
	year := achievements.Year{Season: season, AsOf: asOf, Thursdays: thursdays, Excluded: excluded}
	for i, row := range data.Board {
		year.Members = append(year.Members, achievements.Member{
			ID: row.UserID, Start: row.EffectiveStart, Absences: absences[row.UserID],
			Rank: ranks[i], Penalties: penalties[row.UserID],
			Prev: prev[row.UserID], EarlierPresent: earlier[row.UserID],
			AbsenceTimes: sig.AbsenceTimes[row.UserID], ChangedMind: sig.ChangedMind[row.UserID],
		})
	}
	results := achievements.EvaluateYear(year)
	for i, row := range data.Board {
		board.members = append(board.members, memberAchievements{row: row, rank: ranks[i], results: results[row.UserID]})
	}
	return board, nil
}

// achievementHistory liefert den Endstand im Vorjahr und die Anwesenheiten
// aller früheren Jahre je Mitglied (für Titelverteidiger, Urgestein,
// Hundertschaft). Fehler kosten nur diese Abzeichen, nicht die Seite.
func (s *Server) achievementHistory(ctx context.Context, season store.Season) (map[string]*achievements.Standing, map[string]int) {
	prev, earlier := map[string]*achievements.Standing{}, map[string]int{}
	seasons, err := s.store.ListSeasons(ctx)
	if err != nil {
		log.Printf("abzeichen: jahre: %v", err)
		return prev, earlier
	}
	var last *store.Season
	for i := range seasons {
		sn := seasons[i]
		if !sn.End.Before(season.Start) {
			continue
		}
		board, err := s.store.Leaderboard(ctx, sn.Period)
		if err != nil {
			log.Printf("abzeichen: rangliste %s: %v", sn.Label, err)
			continue
		}
		for _, row := range board {
			earlier[row.UserID] += row.AttendanceCount
		}
		if last == nil || sn.Start.After(last.Start) {
			last = &seasons[i]
			prev = map[string]*achievements.Standing{}
			ranks := boardRanks(board)
			for j, row := range board {
				prev[row.UserID] = &achievements.Standing{Rank: ranks[j], Quote: row.AttendPercent, Thursdays: row.ThursdayCount}
			}
		}
	}
	return prev, earlier
}

func perTier(results []achievements.Result) []abzeichen.TierCount {
	var out []abzeichen.TierCount
	for _, t := range achievements.Tiers {
		tc := abzeichen.TierCount{Label: t.Label(), Color: badges.TierColor(t)}
		for _, r := range results {
			if r.Tier == t {
				tc.Total++
				if r.Earned {
					tc.Earned++
				}
			}
		}
		out = append(out, tc)
	}
	return out
}

func (s *Server) handleAchievements(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	board, err := s.loadAchievements(r.Context(), season)
	if err != nil {
		s.fail(w, "abzeichen", err)
		return
	}
	q := seasonQuery(r)
	vm := abzeichen.OverviewVM{Query: q, Final: board.final, Total: len(achievements.Catalog)}
	holders := board.holders()
	vm.ByBadge = r.URL.Query().Get("ansicht") == "abzeichen"
	vm.Views = []abzeichen.Link{
		{Label: "Nach Mitglied", Href: "/abzeichen" + q, Active: !vm.ByBadge},
		{Label: "Nach Abzeichen", Href: byBadgeURL(q), Active: vm.ByBadge},
	}
	if vm.ByBadge {
		vm.Badges = badgeSections(board, holders, q)
	}
	for _, m := range board.members {
		card := abzeichen.MemberCard{
			UserID: m.row.UserID, Name: m.row.UserName, Emoji: emoji.For(m.row.UserName),
			Earned: m.earned(), Tiers: perTier(m.results), Href: "/abzeichen/" + m.row.UserID + q,
		}
		// Die drei seltensten erreichten Abzeichen als Vorschau.
		var got []achievements.Result
		for _, res := range m.results {
			if res.Earned {
				got = append(got, res)
			}
		}
		sort.SliceStable(got, func(i, j int) bool {
			if got[i].Tier != got[j].Tier {
				return got[i].Tier > got[j].Tier
			}
			return holders[got[i].ID] < holders[got[j].ID]
		})
		for _, res := range got[:min(len(got), 3)] {
			card.Top = append(card.Top, abzeichen.BadgeRef{ID: res.ID, Name: res.Name, Tier: res.Tier, UID: m.row.UserID + "-" + res.ID})
		}
		vm.Members = append(vm.Members, card)
		vm.Awarded += card.Earned
	}
	sort.SliceStable(vm.Members, func(i, j int) bool { return vm.Members[i].Earned > vm.Members[j].Earned })

	// Seltenstes und häufigstes Abzeichen des Jahres (nur vergebene).
	for _, d := range achievements.Catalog {
		h := holders[d.ID]
		if h == 0 {
			vm.Unclaimed++
			continue
		}
		if vm.Rarest.ID == "" || h < vm.Rarest.Holders {
			vm.Rarest = abzeichen.Stat{ID: d.ID, Name: d.Name, Tier: d.Tier, Holders: h}
		}
		if vm.Commonest.ID == "" || h > vm.Commonest.Holders {
			vm.Commonest = abzeichen.Stat{ID: d.ID, Name: d.Name, Tier: d.Tier, Holders: h}
		}
	}
	vm.Of = len(board.members)

	meta := s.seasonMeta(r, "Abzeichen", "abzeichen", season)
	meta.HeadNote = fmt.Sprintf("%d Abzeichen vergeben", vm.Awarded)
	meta.HeadSub = fmt.Sprintf("Stammtischjahr %s · %s", season.Label, finalText(board.final))
	s.render(w, r, meta, abzeichen.Overview(vm))
}

// byBadgeURL ist die Ansicht „Nach Abzeichen“; q ist "" oder "?jahr=…".
func byBadgeURL(q string) string {
	if q == "" {
		return "/abzeichen?ansicht=abzeichen"
	}
	return "/abzeichen" + q + "&ansicht=abzeichen"
}

// badgeSections: alle Abzeichen nach Stufe, je Abzeichen wer es hat (wer
// zuerst, zuerst) und – im laufenden Jahr – wer bei den Jahresend-Abzeichen
// auf Kurs ist.
func badgeSections(board achievementBoard, holders map[string]int, q string) []abzeichen.BadgeSection {
	type got struct {
		m   memberAchievements
		res achievements.Result
	}
	by := map[string][]got{}
	for _, m := range board.members {
		for _, res := range m.results {
			by[res.ID] = append(by[res.ID], got{m, res})
		}
	}
	var out []abzeichen.BadgeSection
	for _, t := range achievements.Tiers {
		sec := abzeichen.BadgeSection{Label: t.Label(), Stars: t.Stars(), Color: badges.TierColor(t), Difficulty: t.Difficulty()}
		for _, d := range achievements.Catalog {
			if d.Tier != t {
				continue
			}
			row := abzeichen.BadgeRow{
				ID: d.ID, Name: d.Name, Tagline: d.Tagline, Condition: d.Condition, Tier: d.Tier,
				UID: "bb-" + d.ID, YearEnd: d.Judged == achievements.YearEnd, Count: holders[d.ID], Of: len(board.members),
			}
			list := by[d.ID]
			sort.SliceStable(list, func(i, j int) bool {
				a, b := list[i].res.EarnedOn, list[j].res.EarnedOn
				if !a.Equal(b) {
					return !a.IsZero() && (b.IsZero() || a.Before(b))
				}
				return list[i].m.rank < list[j].m.rank
			})
			for _, g := range list {
				h := abzeichen.Holder{
					Name: g.m.row.UserName, Emoji: emoji.For(g.m.row.UserName),
					Href: "/abzeichen/" + g.m.row.UserID + q,
				}
				switch {
				case g.res.Earned:
					if !g.res.EarnedOn.IsZero() {
						h.Date = partials.DM(g.res.EarnedOn)
					}
					row.Holders = append(row.Holders, h)
				case g.res.OnTrack && !board.final:
					row.OnTrack = append(row.OnTrack, h)
				}
			}
			if len(row.Holders) > 0 && row.Holders[0].Date != "" {
				row.Holders[0].First = true
			}
			sec.Rows = append(sec.Rows, row)
		}
		out = append(out, sec)
	}
	return out
}

func finalText(final bool) string {
	if final {
		return "abgeschlossen, alle Abzeichen vergeben"
	}
	return "läuft – Jahreswertung am Ende"
}

func (s *Server) handleAchievementsMember(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	userID := r.PathValue("userId")
	board, err := s.loadAchievements(r.Context(), season)
	if err != nil {
		s.fail(w, "abzeichen", err)
		return
	}
	var me *memberAchievements
	for i := range board.members {
		if board.members[i].row.UserID == userID {
			me = &board.members[i]
		}
	}
	if me == nil {
		http.NotFound(w, r)
		return
	}
	q := seasonQuery(r)
	holders := board.holders()
	vm := abzeichen.MemberVM{
		UserID: userID, Name: me.row.UserName, Emoji: emoji.For(me.row.UserName),
		Earned: me.earned(), Total: len(me.results), Tiers: perTier(me.results),
		Final: board.final, Query: q, Of: len(board.members),
		MemberHref: "/members/" + userID + q,
	}
	for _, t := range achievements.Tiers {
		sec := abzeichen.TierSection{Label: t.Label(), Stars: t.Stars(), Color: badges.TierColor(t), Difficulty: t.Difficulty()}
		for _, res := range me.results {
			if res.Tier != t {
				continue
			}
			it := itemOf(res, holders[res.ID], board.final, userID)
			it.HoldersHref = byBadgeURL(q) + "#abz-" + res.ID
			sec.Items = append(sec.Items, it)
		}
		vm.Sections = append(vm.Sections, sec)
	}
	meta := s.seasonMeta(r, me.row.UserName+" – Abzeichen", "abzeichen", season)
	meta.Heading = me.row.UserName
	meta.BackHref, meta.BackLabel = "/abzeichen"+q, "Alle Abzeichen"
	meta.HeadNote = fmt.Sprintf("%d von %d Abzeichen", vm.Earned, vm.Total)
	meta.HeadSub = fmt.Sprintf("Stammtischjahr %s · %s", season.Label, finalText(board.final))
	s.render(w, r, meta, abzeichen.Member(vm))
}

func itemOf(res achievements.Result, holders int, final bool, uid string) abzeichen.Item {
	it := abzeichen.Item{
		ID: res.ID, Name: res.Name, Tagline: res.Tagline, Condition: res.Condition,
		Tier: res.Tier, UID: uid + "-" + res.ID, Earned: res.Earned,
		YearEnd: res.Judged == achievements.YearEnd, Progress: res.Progress,
		Pct: int(res.Fraction()*100 + 0.5), Holders: holders,
	}
	switch {
	case res.Earned && !res.EarnedOn.IsZero():
		it.Status = "Erreicht am " + timeutil.FormatDE(res.EarnedOn)
	case res.Earned:
		it.Status = "Erreicht – Jahreswertung"
	case res.Judged == achievements.YearEnd && !final && res.OnTrack:
		it.Status, it.OnTrack = "Auf Kurs – Wertung am Jahresende", true
	case res.Judged == achievements.YearEnd && !final:
		it.Status = "Wertung am Jahresende"
	default:
		it.Status = "Noch offen"
	}
	return it
}

func (s *Server) handleAchievementsExplained(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	board, err := s.loadAchievements(r.Context(), season)
	if err != nil {
		s.fail(w, "abzeichen", err)
		return
	}
	holders := board.holders()
	vm := abzeichen.ExplainVM{Query: seasonQuery(r), Of: len(board.members), Season: season.Label, Final: board.final, MinQuote: achievements.MinThursdaysForQuote, LeaderFrom: achievements.LeaderFrom}
	for _, t := range achievements.Tiers {
		sec := abzeichen.TierSection{Label: t.Label(), Stars: t.Stars(), Color: badges.TierColor(t), Difficulty: t.Difficulty(), SampleUID: "tier-" + t.Label()}
		sec.Tier = t
		for _, d := range achievements.Catalog {
			if d.Tier != t {
				continue
			}
			sec.Items = append(sec.Items, abzeichen.Item{
				ID: d.ID, Name: d.Name, Tagline: d.Tagline, Condition: d.Condition, Tier: d.Tier,
				UID: "x-" + d.ID, Earned: true, YearEnd: d.Judged == achievements.YearEnd, Holders: holders[d.ID],
				HoldersHref: byBadgeURL(vm.Query) + "#abz-" + d.ID,
			})
		}
		vm.Sections = append(vm.Sections, sec)
	}
	meta := s.seasonMeta(r, "Abzeichen erklärt", "abzeichen-erklaert", season)
	meta.HeadNote = fmt.Sprintf("%d Abzeichen in 4 Stufen", len(achievements.Catalog))
	meta.HeadSub = "Zahlen: wer es im Jahr " + season.Label + " hat"
	s.render(w, r, meta, abzeichen.Explain(vm))
}
