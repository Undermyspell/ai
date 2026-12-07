// Package viewbuilder transforms evaluation results into view models for templ rendering.
package viewbuilder

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"time"

	eval2026 "github.com/michael/stammtisch-wrapped/internal/evaluations/2026"
	"github.com/michael/stammtisch-wrapped/pkg/models"
	"github.com/michael/stammtisch-wrapped/web/templates/years/2026/viewmodels"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/serien"
)

// EvalData contains the raw evaluation data to transform
type EvalData struct {
	UserStats              []models.UserStats
	GlobalStats            models.GlobalStats
	CategoryStats          models.CategoryStats
	MonthStats             models.MonthStats
	MonthlyAttendanceStats models.MonthlyAttendanceStats
	ThursdayStats          []models.ThursdayStat
	StrafenStats           models.StrafenStats
	Awards                 []models.Award
	Cancellations          []models.Cancellation
	// Season ist das ausgewertete Stammtischjahr aus public.seasons; die
	// Monats-Kacheln und Monatsnamen richten sich nach seinem Zeitraum.
	Season domain.Season
}

// Build transforms evaluation data into a PageViewModel ready for templ rendering
func Build(data *EvalData, year string) viewmodels.PageViewModel {
	vm := viewmodels.PageViewModel{
		Year: year,
	}

	// Build YearStats
	vm.YearStats = buildYearStats(data.GlobalStats)

	// Build Rankings (3 tiers of 5)
	vm.Top5Rankings = buildRankings(data.UserStats, 0, 5, "top")
	vm.MidRankings = buildRankings(data.UserStats, 5, 10, "mid")
	vm.BottomRankings = buildRankings(data.UserStats, 10, 15, "bottom")

	// Build Streaks + Zeitstrahl der Rekord-Serien
	vm.AttendanceStreaks, vm.CancellationStreaks = buildStreaks(data.UserStats)
	vm.Timeline = buildTimeline(data.UserStats, data.ThursdayStats)

	// Build Excuse Categories
	vm.CategoryStats = buildCategoryStats(data.CategoryStats)

	// Build Best Excuses (creative ones) + verbatim recycled ones

	// Build Attendance Heatmap (rate colors + cancellation counts merged)
	vm.AttendanceHeatmapMonths, vm.AttendanceHeatmapInsight = buildAttendanceHeatmap(periodMonths(data.Season), data.MonthlyAttendanceStats, data.MonthStats)

	// Build best/worst Thursdays
	vm.BestThursdays, vm.WorstThursdays = buildThursdayTopFlop(data.ThursdayStats)

	// Build full house Thursdays
	vm.FullHouse = buildFullHouse(data.ThursdayStats)

	// Build fun-card slides (duos, suspects, squad, forensics, muffel).
	// The presence matrix is shared between the duo and squad evaluations.
	presence := buildPresence(data.Cancellations, data.UserStats, data.ThursdayStats)
	vm.DuoCards, vm.SuspectCards = buildDuoCards(presence, data.Cancellations, data.ThursdayStats)
	vm.SquadCards = buildSquadCards(presence, data.ThursdayStats)
	vm.Zugkraft = buildZugkraft(presence, data.ThursdayStats)
	vm.Unzertrennliche = buildUnzertrennliche(presence)
	vm.Monatsvergleich = buildMonatsvergleich(presence, data.ThursdayStats)
	vm.ForensikCards = buildForensikCards(data.Cancellations, data.UserStats)
	vm.MuffelCards = buildMuffelCards(data.Cancellations, data.UserStats)

	// Build Strafen
	vm.Strafen = buildStrafen(data.StrafenStats, data.UserStats)
	vm.Kassensturz = buildKassensturz(data.StrafenStats, data.UserStats)

	// Build AI Stats for client-side randomization
	vm.AIStats = buildAIStats(periodMonths(data.Season), data.UserStats, data.GlobalStats, data.MonthStats)

	// Link-Vorschau (Open Graph): Zahlen ja, Namen nein – neugierig machen.
	vm.OG = viewmodels.OGView{
		Title: fmt.Sprintf("Stammtisch Wrapped %s 🍻 · Jahresstatistik", year),
		Description: fmt.Sprintf("%d Donnerstage, %d Besuche, %d € in der Kasse – wer war am treuesten, wer hatte die längste Serie und wer zahlt nach? Einmal durchwischen.",
			data.GlobalStats.TotalThursdays, data.GlobalStats.TotalAttendances, vm.Kassensturz.Gesamt),
		ImageAlt: fmt.Sprintf("Stammtisch Wrapped %s – Jahresstatistik", year),
	}

	// Build share card payload
	vm.ShareJSON = buildShareJSON(year, data.GlobalStats, data.UserStats, vm.CategoryStats, vm.Kassensturz)

	// Build Awards
	vm.ShameAwards, vm.HonorAwards = buildAwards(data.Awards)

	// Build Confetti (pre-generated particles for SSR)
	vm.Confetti = buildConfetti()

	return vm
}

// buildYearStats creates the year stats view
func buildYearStats(gs models.GlobalStats) viewmodels.YearStatsView {
	return viewmodels.YearStatsView{
		TotalThursdays:        gs.TotalThursdays,
		TotalUsers:            gs.TotalUsers,
		TotalAttendances:      gs.TotalAttendances,
		TotalCancellations:    gs.TotalCancellations,
		AverageAttendanceRate: gs.AverageAttendanceRate,
	}
}

// buildRankings creates ranked user cards for a tier
func buildRankings(users []models.UserStats, start, end int, tier string) []viewmodels.RankedUser {
	if end > len(users) {
		end = len(users)
	}
	if start >= end {
		return nil
	}

	result := make([]viewmodels.RankedUser, 0, end-start)
	for i := start; i < end; i++ {
		user := users[i]
		idx := i - start // Index within this tier (0-4)

		result = append(result, viewmodels.RankedUser{
			Rank:            user.Rank,
			RankDisplay:     getRankDisplay(user.Rank),
			Name:            user.Name,
			Title:           user.Title,
			TitleEmoji:      user.TitleEmoji,
			AttendanceRate:  user.AttendanceRate,
			BarTone:         getBarTone(user.AttendanceRate),
			Tier:            getTier(user.Rank),
			FunFact:         getFunFact(user),
			PersonalMessage: getPersonalMessage(user.AttendanceRate),
			DelayClass:      fmt.Sprintf("delay-%d", idx*100+200),
		})
	}
	return result
}

// buildStreaks creates the top 3 attendance and cancellation streaks
func buildStreaks(users []models.UserStats) ([]viewmodels.StreakUser, []viewmodels.StreakUser) {
	// Sort by attendance streak (descending)
	attendanceSorted := make([]models.UserStats, len(users))
	copy(attendanceSorted, users)
	sort.Slice(attendanceSorted, func(i, j int) bool {
		return attendanceSorted[i].MaxAttendanceStreak > attendanceSorted[j].MaxAttendanceStreak
	})

	attendanceStreaks := make([]viewmodels.StreakUser, 0, 3)
	for i := 0; i < 3 && i < len(attendanceSorted); i++ {
		user := attendanceSorted[i]
		attendanceStreaks = append(attendanceStreaks, viewmodels.StreakUser{
			Name:                user.Name,
			MaxAttendanceStreak: user.MaxAttendanceStreak,
			DateRange:           formatDateRange(user.MaxAttendanceStreakStart, user.MaxAttendanceStreakEnd),
			DelayClass:          fmt.Sprintf("delay-%d", i*200+200),
		})
	}

	// Sort by cancellation streak (descending), filter out zeros
	cancellationSorted := make([]models.UserStats, 0)
	for _, u := range users {
		if u.MaxCancellationStreak > 0 {
			cancellationSorted = append(cancellationSorted, u)
		}
	}
	sort.Slice(cancellationSorted, func(i, j int) bool {
		return cancellationSorted[i].MaxCancellationStreak > cancellationSorted[j].MaxCancellationStreak
	})

	cancellationStreaks := make([]viewmodels.StreakUser, 0, 3)
	for i := 0; i < 3 && i < len(cancellationSorted); i++ {
		user := cancellationSorted[i]
		cancellationStreaks = append(cancellationStreaks, viewmodels.StreakUser{
			Name:                  user.Name,
			MaxCancellationStreak: user.MaxCancellationStreak,
			DateRange:             formatDateRange(user.MaxCancellationStreakStart, user.MaxCancellationStreakEnd),
			DelayClass:            fmt.Sprintf("delay-%d", i*200+700),
		})
	}

	return attendanceStreaks, cancellationStreaks
}

// buildCategoryStats creates sorted category statistics with percentages
func buildCategoryStats(cs models.CategoryStats) []viewmodels.CategoryStat {
	// Get category labels
	allCategories := models.GetAllExcuseCategories()

	// Convert to slice and sort by count
	type catEntry struct {
		key   string
		count int
	}
	entries := make([]catEntry, 0, len(cs))
	for key, count := range cs {
		if count > 0 {
			entries = append(entries, catEntry{key, count})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].count > entries[j].count
	})

	maxCount := 1
	if len(entries) > 0 {
		maxCount = entries[0].count
	}

	result := make([]viewmodels.CategoryStat, 0, len(entries))
	for i, entry := range entries {
		cat := allCategories[entry.key]
		percentage := (entry.count * 100) / maxCount

		result = append(result, viewmodels.CategoryStat{
			Key:        entry.key,
			Label:      cat.Label,
			Emoji:      cat.Emoji,
			Count:      entry.count,
			Percentage: percentage,
			DelayClass: fmt.Sprintf("delay-%d", i*100+200),
		})
	}
	return result
}

// periodMonth is one calendar month of the Stammtisch year.
type periodMonth struct {
	Key   string // "2026-12", wie die Schlüssel von MonthStats
	Label string // Kachel: "Jan"; kommt ein Monat zweimal vor: "Dez ’25"
	Long  string // Fließtext: "Januar"; doppelt: "Dezember 2025"
}

var monatKurzLang = [12][2]string{
	{"Jan", "Januar"}, {"Feb", "Februar"}, {"Mär", "März"}, {"Apr", "April"},
	{"Mai", "Mai"}, {"Jun", "Juni"}, {"Jul", "Juli"}, {"Aug", "August"},
	{"Sep", "September"}, {"Okt", "Oktober"}, {"Nov", "November"}, {"Dez", "Dezember"},
}

// periodMonths returns every calendar month the Stammtisch year touches, in
// order, from public.seasons (start and end inclusive). Das Jahr läuft von
// Weihnachtsfeier zu Weihnachtsfeier und kann deshalb mehr als zwölf Monate
// berühren (2026: 01.12.2025 – 14.12.2026 = Dez bis Dez). Ein Monatsname, der
// zweimal vorkommt, bekommt das Jahr dazu.
func periodMonths(season domain.Season) []periodMonth {
	start, end := season.Period.Start, season.Period.End
	if start.IsZero() || end.Before(start) {
		return nil
	}
	var months []time.Time
	for m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(end); m = m.AddDate(0, 1, 0) {
		months = append(months, m)
	}
	seen := make(map[time.Month]int, len(months))
	for _, m := range months {
		seen[m.Month()]++
	}
	out := make([]periodMonth, 0, len(months))
	for _, m := range months {
		names := monatKurzLang[m.Month()-1]
		pm := periodMonth{Key: m.Format("2006-01"), Label: names[0], Long: names[1]}
		if seen[m.Month()] > 1 {
			pm.Label = fmt.Sprintf("%s ’%02d", names[0], m.Year()%100)
			pm.Long = fmt.Sprintf("%s %d", names[1], m.Year())
		}
		out = append(out, pm)
	}
	return out
}

// buildAttendanceHeatmap creates monthly heatmap data: cell color from the
// attendance rate, cancellation count from MonthStats as secondary info
func buildAttendanceHeatmap(months []periodMonth, mas models.MonthlyAttendanceStats, ms models.MonthStats) ([]viewmodels.AttendanceHeatmapMonth, viewmodels.AttendanceHeatmapInsight) {
	if len(months) == 0 {
		return nil, viewmodels.AttendanceHeatmapInsight{}
	}
	// Collect month data
	type monthData struct {
		label string
		key   string
		rate  int
	}
	data := make([]monthData, len(months))
	for i, m := range months {
		data[i] = monthData{
			label: m.Label,
			key:   m.Key,
			rate:  mas[m.Key],
		}
	}

	// Build heatmap months
	heatmapMonths := make([]viewmodels.AttendanceHeatmapMonth, len(data))
	for i, d := range data {
		heatmapMonths[i] = viewmodels.AttendanceHeatmapMonth{
			Label:      d.label,
			Rate:       d.rate,
			Count:      ms[d.key],
			Level:      getHeatLevel(d.rate),
			DelayClass: fmt.Sprintf("delay-%d", i*50+200),
		}
	}

	// Find best and worst months (only consider months with data)
	var best, worst monthData
	best.rate = -1
	worst.rate = 101

	for _, d := range data {
		if d.rate > 0 { // Only consider months with data
			if d.rate > best.rate {
				best = d
			}
			if d.rate < worst.rate {
				worst = d
			}
		}
	}

	// Handle case where no months have data
	if best.rate == -1 {
		best = data[0]
	}
	if worst.rate == 101 {
		worst = data[0]
	}

	insight := viewmodels.AttendanceHeatmapInsight{
		BestMonth:  best.label,
		BestRate:   best.rate,
		WorstMonth: worst.label,
		WorstRate:  worst.rate,
	}

	return heatmapMonths, insight
}

// buildThursdayTopFlop picks the 3 best and 3 worst attended Thursdays
func buildThursdayTopFlop(stats []models.ThursdayStat) ([]viewmodels.ThursdayCard, []viewmodels.ThursdayCard) {
	if len(stats) == 0 {
		return nil, nil
	}

	best := make([]models.ThursdayStat, len(stats))
	copy(best, stats)
	sort.SliceStable(best, func(i, j int) bool {
		if best[i].Attendees != best[j].Attendees {
			return best[i].Attendees > best[j].Attendees
		}
		return best[i].Date.Before(best[j].Date)
	})

	worst := make([]models.ThursdayStat, len(stats))
	copy(worst, stats)
	sort.SliceStable(worst, func(i, j int) bool {
		if worst[i].Attendees != worst[j].Attendees {
			return worst[i].Attendees < worst[j].Attendees
		}
		return worst[i].Date.Before(worst[j].Date)
	})

	topMedals := []string{"🥇", "🥈", "🥉"}
	flopMedals := []string{"💀", "🕸️", "🦗"}

	buildCards := func(src []models.ThursdayStat, medals []string, delayOffset int) []viewmodels.ThursdayCard {
		n := 3
		if n > len(src) {
			n = len(src)
		}
		cards := make([]viewmodels.ThursdayCard, 0, n)
		// Gleich viele am Tisch = gleiche Medaille (Plätze wie im Sport).
		ranks := domain.CompetitionRanks(n, func(i int) bool { return src[i].Attendees == src[i-1].Attendees })
		for i := 0; i < n; i++ {
			s := src[i]
			cards = append(cards, viewmodels.ThursdayCard{
				RankDisplay: medals[ranks[i]-1],
				DateDisplay: formatDateWithYear(s.Date),
				Attendees:   s.Attendees,
				Total:       s.Total,
				Rate:        s.Rate,
				BarTone:     getBarTone(s.Rate),
				DelayClass:  fmt.Sprintf("delay-%d", i*150+delayOffset),
			})
		}
		return cards
	}

	return buildCards(best, topMedals, 200), buildCards(worst, flopMedals, 700)
}

// euroPerMass rechnet Strafen-Euro in Maß um (Kassenstand, Strafen-Champ).
const euroPerMass = 5

// buildStrafen aggregates penalty stats into the strafen slide view
func buildStrafen(stats models.StrafenStats, users []models.UserStats) viewmodels.StrafenView {
	view := viewmodels.StrafenView{
		HasStrafen: stats.TotalCount > 0,
		TotalSum:   stats.TotalSum,
		TotalCount: stats.TotalCount,
		MassBier:   stats.TotalSum / euroPerMass,
	}
	if !view.HasStrafen {
		return view
	}

	// Alle, die Strafen haben – nicht nur die ersten drei: sonst fehlt hier,
	// wer im Kassensturz danach mit seinen Strafen auftaucht.
	medals := []string{"🥇", "🥈", "🥉"}
	var zahler []models.StrafenUserTotal
	for _, ut := range stats.UserTotals {
		if ut.Total > 0 {
			zahler = append(zahler, ut)
		}
	}

	// Gleich viel gezahlt = gleicher Platz (wie im Sport); Medaille bis Platz 3.
	ranks := domain.CompetitionRanks(len(zahler), func(i int) bool { return zahler[i].Total == zahler[i-1].Total })
	for i, ut := range zahler {

		entries := make([]viewmodels.StrafenEntryView, 0, len(ut.Entries))
		for _, e := range ut.Entries {
			ev := viewmodels.StrafenEntryView{
				Betrag: fmt.Sprintf("%d €", e.Betrag),
			}
			if e.Art == "fehltage" {
				ev.ArtEmoji = "🪑"
				ev.Label = fmt.Sprintf("%d Wochen gefehlt", e.Tage)
				ev.DateRange = formatDateRange(e.Start, e.End)
			} else {
				ev.ArtEmoji = "👻"
				ev.Label = "No-Show"
				ev.DateRange = formatDateWithYear(e.Start)
			}
			if e.Status == "beglichen" {
				ev.StatusEmoji = "✅"
			} else {
				ev.StatusEmoji = "⏳"
			}
			entries = append(entries, ev)
		}

		platz, medaille := fmt.Sprintf("%d", ranks[i]), false
		if ranks[i] <= len(medals) {
			platz, medaille = medals[ranks[i]-1], true
		}
		view.TopPayers = append(view.TopPayers, viewmodels.StrafenUserView{
			RankDisplay: platz,
			Medaille:    medaille,
			Name:        ut.UserName,
			Total:       fmt.Sprintf("%d €", ut.Total),
			TotalEuro:   ut.Total,
			Entries:     entries,
			DelayClass:  fmt.Sprintf("delay-%d", min(i*200+400, 3000)),
		})
	}

	return view
}

// buildAIStats creates the pre-rendered AI summary (server-side randomization)
func buildAIStats(months []periodMonth, users []models.UserStats, gs models.GlobalStats, ms models.MonthStats) viewmodels.AIStats {
	topUser := ""
	bottomUser := ""
	if len(users) > 0 {
		topUser = users[0].Name
		bottomUser = users[len(users)-1].Name
	}

	// Find worst/best month within the Stammtisch year
	var worstMonth, bestMonth string
	var worstCount, bestCount int
	bestCount = 999999

	for _, m := range months {
		count := ms[m.Key]
		if count > worstCount {
			worstCount = count
			worstMonth = m.Long
		}
		if count > 0 && count < bestCount {
			bestCount = count
			bestMonth = m.Long
		}
	}
	if bestCount == 999999 {
		bestCount = 0
		bestMonth = "Dezember"
	}

	avgRate := gs.AverageAttendanceRate
	totalAttendances := gs.TotalAttendances

	// Pre-select one of the 3 summary variants server-side
	summaries := []string{
		fmt.Sprintf(`2026 war ein Jahr der Hingabe – mit einer durchschnittlichen Teilnahme von <span class="hl">%d%%</span>. %s führte das Feld an, während %s noch Potenzial nach oben hat. Im %s war die Motivation am niedrigsten, aber im %s zeigte sich wahre Stammtisch-Treue!`,
			avgRate, topUser, bottomUser, worstMonth, bestMonth),
		fmt.Sprintf(`Der Stammtisch 2026: Eine Geschichte von Bier, Freundschaft und... kreativen Ausreden. <span class="hl">%s</span> war der unerschütterliche Fels, während <span class="hl">%s</span> eher spirituell dabei war. Der %s forderte uns heraus – aber wir haben durchgehalten!`,
			topUser, bottomUser, worstMonth),
		fmt.Sprintf(`Was für ein Jahr! <span class="hl">%d</span> mal wurde am Stammtisch angestoßen. %s verpasste kaum einen Donnerstag, während %s den Begriff "Stammtisch" eher flexibel interpretierte. Der Sommer war stark, der %s war eine Herausforderung.`,
			totalAttendances, topUser, bottomUser, worstMonth),
	}

	selectedSummary := summaries[rand.Intn(len(summaries))]

	return viewmodels.AIStats{
		SummaryHTML: selectedSummary,
	}
}

// buildFullHouse collects Thursdays where everyone attended
func buildFullHouse(stats []models.ThursdayStat) viewmodels.FullHouseView {
	var dates []string
	for _, s := range stats {
		if s.Total > 0 && s.Attendees == s.Total {
			dates = append(dates, formatDateWithYear(s.Date))
		}
	}
	view := viewmodels.FullHouseView{
		HasAny: len(dates) > 0,
		Count:  len(dates),
	}
	if len(dates) > 5 {
		view.More = len(dates) - 5
		dates = dates[:5]
	}
	view.Dates = dates
	return view
}

// buildShareJSON serializes the data for the client-side share card: like
// Spotify Wrapped two top-5 lists (Stammtischler, längste Anwesenheits-Serien
// mit Zeitraum) plus key numbers (Absagen mit Top-Ausrede, Kasse,
// Donnerstage, Besuche).
func buildShareJSON(year string, gs models.GlobalStats, users []models.UserStats, cats []viewmodels.CategoryStat, kasse viewmodels.KassensturzView) string {
	type shareUser struct {
		Name string `json:"name"`
		Rate int    `json:"rate"`
	}
	type shareExcuse struct {
		Emoji string `json:"emoji"`
		Label string `json:"label"`
		Count int    `json:"count"`
	}
	type shareStreak struct {
		Name  string `json:"name"`
		Len   int    `json:"len"`
		Range string `json:"range"` // "18.6.–5.11.26"
	}
	var top []shareUser
	for i := 0; i < len(users) && i < 5; i++ {
		top = append(top, shareUser{Name: users[i].Name, Rate: users[i].AttendanceRate})
	}
	var excuses []shareExcuse
	for i := 0; i < len(cats) && i < 5; i++ {
		excuses = append(excuses, shareExcuse{Emoji: cats[i].Emoji, Label: cats[i].Label, Count: cats[i].Count})
	}
	// Top 5 Serien: längste Anwesenheits-Serie je Mitglied, bei gleicher
	// Länge die frühere zuerst. Zeitraum im Format des Bots (shared/serien).
	byStreak := make([]models.UserStats, 0, len(users))
	for _, u := range users {
		if u.MaxAttendanceStreak > 0 {
			byStreak = append(byStreak, u)
		}
	}
	sort.SliceStable(byStreak, func(i, j int) bool {
		if byStreak[i].MaxAttendanceStreak != byStreak[j].MaxAttendanceStreak {
			return byStreak[i].MaxAttendanceStreak > byStreak[j].MaxAttendanceStreak
		}
		return byStreak[i].MaxAttendanceStreakStart.Before(byStreak[j].MaxAttendanceStreakStart)
	})
	var streaks []shareStreak
	for i := 0; i < len(byStreak) && i < 5; i++ {
		u := byStreak[i]
		lauf := serien.Lauf{Laenge: u.MaxAttendanceStreak, Von: u.MaxAttendanceStreakStart, Bis: u.MaxAttendanceStreakEnd}
		streaks = append(streaks, shareStreak{Name: u.Name, Len: u.MaxAttendanceStreak, Range: lauf.Zeitraum()})
	}
	payload := map[string]any{
		"year":       year,
		"thursdays":  gs.TotalThursdays,
		"users":      gs.TotalUsers,
		"visits":     gs.TotalAttendances,
		"avgRate":    gs.AverageAttendanceRate,
		"topUsers":   top,
		"topExcuses": excuses,
		"topStreaks": streaks,
		"absagen":    gs.TotalCancellations,
		"kasse":      kasse.Gesamt,
		"mass":       kasse.Mass,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// buildAwards teilt die Awards in Schmäh- und Ehrenpreise auf. Die
// Verzögerung zählt je Slide neu, weil jede Slide für sich einblendet.
func buildAwards(awards []models.Award) (shame, honor []viewmodels.AwardView) {
	for _, a := range awards {
		list := &honor
		if a.Shame {
			list = &shame
		}
		view := viewmodels.AwardView{
			Emoji:      a.Emoji,
			Title:      a.Title,
			Subtitle:   a.Subtitle,
			Detail:     awardDetail(a),
			Tone:       a.Tone,
			DelayClass: fmt.Sprintf("delay-%d", len(*list)*200+200),
		}
		for _, w := range a.Winners {
			view.Winners = append(view.Winners, viewmodels.AwardWinner{Name: w.Name})
		}
		*list = append(*list, view)
	}
	return shame, honor
}

// awardDetail formuliert den Wert eines Awards, damit sichtbar ist, womit
// er gewonnen wurde.
func awardDetail(a models.Award) string {
	n := a.Value
	switch a.ID {
	case "koenig":
		return fmt.Sprintf("%d %% Quote", n)
	case "streak":
		return plural(n, "Donnerstag", "Donnerstage") + " am Stück da"
	case "comeback":
		return "nach " + plural(n, "Donnerstag", "Donnerstagen") + " Pause"
	case "rising":
		return fmt.Sprintf("+%d Prozentpunkte im zweiten Halbjahr", n)
	case "fomo":
		return fmt.Sprintf("Bei %d der %d vollsten Abende nicht dabei", n, eval2026.FomoAbende)
	case "spielverderber":
		return fmt.Sprintf("%d× der einzige leere Stuhl", n)
	case "endspurt":
		return fmt.Sprintf("Im Endspurt nur %d von %d da", eval2026.EndspurtTage-n, eval2026.EndspurtTage)
	case "perfekt":
		return plural(n, "Monat", "Monate") + " ohne eine einzige Absage"
	case "winter":
		return fmt.Sprintf("%d %% Quote im Winter", n)
	case "phantom":
		return plural(n, "Donnerstag", "Donnerstage") + " am Stück weg"
	case "strafen":
		if mass := n / euroPerMass; mass > 0 {
			return fmt.Sprintf("%d € · %d Maß 🍺", n, mass)
		}
		return fmt.Sprintf("%d €", n)
	case "absturz":
		return fmt.Sprintf("−%d Prozentpunkte im zweiten Halbjahr", n)
	case "wackel":
		return fmt.Sprintf("%d Mal weg – und jedes Mal wieder da", n)
	}
	return ""
}

// plural setzt die Zahl vor die passende Form ("1 Absage", "3 Absagen").
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// buildConfetti creates pre-generated confetti particles for SSR
func buildConfetti() viewmodels.ConfettiView {
	// Goldregen der Gala: überwiegend Gold, etwas Champagner und Rubin
	// (CSS-Variablen, siehe styles.css).
	colors := []string{"var(--gold)", "var(--gold-hell)", "var(--gold)", "var(--champagne)", "var(--gold-hell)", "var(--rubin)"}
	confettiCount := 50

	particles := make([]viewmodels.ConfettiParticle, confettiCount)
	for i := range confettiCount {
		color := colors[rand.Intn(len(colors))]
		left := rand.Float64() * 100
		delay := rand.Float64() * 3
		duration := 3 + rand.Float64()*2
		size := 5 + rand.Float64()*10
		borderRadius := "0"
		if rand.Float64() > 0.5 {
			borderRadius = "50%"
		}

		particles[i] = viewmodels.ConfettiParticle{
			Color:        color,
			Left:         fmt.Sprintf("%.2f%%", left),
			Size:         fmt.Sprintf("%.0fpx", size),
			BorderRadius: borderRadius,
			Delay:        fmt.Sprintf("%.2fs", delay),
			Duration:     fmt.Sprintf("%.2fs", duration),
		}
	}

	return viewmodels.ConfettiView{
		Particles: particles,
	}
}

// Helper functions

// getRankDisplay returns medal emoji for top 3, or "#N" for others
func getRankDisplay(rank int) string {
	medals := []string{"🥇", "🥈", "🥉"}
	if rank <= 3 {
		return medals[rank-1]
	}
	return fmt.Sprintf("#%d", rank)
}

// getBarTone liefert die Balkenfarbe nach Quote (CSS-Klassen im Stylesheet):
// grün ab 80 %, blau ab 60 %, amber ab 40 %, sonst rot.
func getBarTone(rate int) string {
	switch {
	case rate >= 80:
		return "is-good"
	case rate >= 60:
		return "is-ok"
	case rate >= 40:
		return "is-warn"
	default:
		return "is-bad"
	}
}

// getTier hebt die Zeilen der Rangliste hervor: Gold für die Plätze 1–3
// (bei Gleichstand auch mehr als drei), sonst neutral.
func getTier(rank int) string {
	if rank <= 3 {
		return "is-gold"
	}
	return ""
}

// getHeatLevel ordnet einer Monatsquote eine Blau-Stufe zu (wie die Tage im
// Admin-Portal): je voller der Tisch, desto kräftiger.
func getHeatLevel(rate int) string {
	switch {
	case rate == 0:
		return "lv-0"
	case rate >= 80:
		return "lv-4"
	case rate >= 65:
		return "lv-3"
	case rate >= 50:
		return "lv-2"
	default:
		return "lv-1"
	}
}

// getPersonalMessage returns a message based on attendance rate
func getPersonalMessage(rate int) string {
	switch {
	case rate >= 90:
		return "Legende! 🏆"
	case rate >= 80:
		return "Stark dabei! 💪"
	case rate >= 70:
		return "Solide! 📈"
	case rate >= 60:
		return "Wenn's passt 🤷"
	case rate >= 50:
		return "Spontan 🎲"
	default:
		return "Mysteriös 👻"
	}
}

// getFunFact returns a fun fact about the user
func getFunFact(user models.UserStats) string {
	switch {
	case user.NeverCancelled:
		return "👑 Nie abgesagt!"
	case user.MaxAttendanceStreak >= 10:
		return fmt.Sprintf("🔥 %der Serie", user.MaxAttendanceStreak)
	case user.MaxCancellationStreak >= 4:
		return fmt.Sprintf("🧊 %d Wochen Pause", user.MaxCancellationStreak)
	case user.FavoriteExcuseCategory == "kreativ":
		return "🎨 Kreativ-Ausreder"
	case user.FavoriteExcuseCategory == "arbeit":
		return "💼 Workaholic"
	default:
		return fmt.Sprintf("%dx gefehlt", user.CancellationCount)
	}
}

// formatDateWithYear formats a single date for display (e.g., "12. Feb 2026")
func formatDateWithYear(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	germanMonths := []string{
		"Jan", "Feb", "Mär", "Apr", "Mai", "Jun",
		"Jul", "Aug", "Sep", "Okt", "Nov", "Dez",
	}
	return fmt.Sprintf("%d. %s %d", t.Day(), germanMonths[t.Month()-1], t.Year())
}

// formatDateRange formats a date range for display (e.g., "12. Jan - 9. Feb")
func formatDateRange(start, end time.Time) string {
	if start.IsZero() || end.IsZero() {
		return ""
	}

	germanMonths := []string{
		"Jan", "Feb", "Mär", "Apr", "Mai", "Jun",
		"Jul", "Aug", "Sep", "Okt", "Nov", "Dez",
	}

	startMonth := germanMonths[start.Month()-1]
	endMonth := germanMonths[end.Month()-1]

	if start.Equal(end) {
		return fmt.Sprintf("%d. %s", start.Day(), startMonth)
	}

	return fmt.Sprintf("%d. %s – %d. %s", start.Day(), startMonth, end.Day(), endMonth)
}
