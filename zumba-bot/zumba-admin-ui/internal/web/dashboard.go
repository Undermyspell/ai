package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/michael/zumba-shared/penalty"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/emoji"
	"github.com/michael/zumba-admin-ui/web/templates/dashboard"
	"github.com/michael/zumba-admin-ui/web/templates/partials"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	data, err := s.loadSeasonData(ctx, season)
	if err != nil {
		s.fail(w, "dashboard", err)
		return
	}
	readOnly := archived(season)
	q := seasonQuery(r)
	today := timeutil.StartOfDay(time.Now())

	// Alle gültigen Donnerstage des Jahres (auch die kommenden) – für „noch N
	// Donnerstage" und den letzten Donnerstag (Jahresbericht).
	seasonDays, err := s.seasonThursdays(ctx, season)
	if err != nil {
		s.fail(w, "thursdays", err)
		return
	}

	vm := dashboard.ViewModel{
		U:             len(data.Board),
		AvgRate:       avgRate(data.Board),
		DayCount:      len(data.valid()),
		TotalDays:     len(seasonDays),
		ExcludedCount: data.excludedCount(),
		Query:         q,
		ReadOnly:      readOnly,
	}
	if label, delta, ok := s.prevSeasonDelta(ctx, season, vm.AvgRate); ok {
		vm.AvgDelta, vm.AvgDeltaLabel = delta, label
	}

	// Kasse: dieselbe Bewertung wie auf der Strafen-Seite, aber ohne Marker
	// zu schreiben – das Dashboard liest nur.
	lage, err := s.strafenLage(ctx, season, false)
	if err != nil {
		s.fail(w, "strafen", err)
		return
	}
	for _, e := range lage.entries {
		switch e.Status {
		case penalty.StatusOffen:
			vm.OffenSum += e.Betrag
			vm.OffenCount++
		case penalty.StatusBeglichen:
			vm.BeglichenSum += e.Betrag
		}
	}
	dueISO, due, err := s.faelligAm(ctx, lage)
	if err != nil {
		s.fail(w, "faellig", err)
		return
	}

	if err := s.fillDashboardDay(ctx, &vm, data, r.URL.Query().Get("tag"), r.URL.Query().Get("jahr")); err != nil {
		s.fail(w, "dashboard day", err)
		return
	}
	if !readOnly {
		if vm.Coming, err = s.comingThursday(ctx, season, today, seasonDays); err != nil {
			s.fail(w, "next thursday", err)
			return
		}
	}
	// Was am kommenden Donnerstag fällig wird, gehört ins Banner – aber nur,
	// wenn die Vorschau genau diesen Donnerstag meint.
	dueBy := make(map[string]string)
	if vm.Coming != nil && !dueISO.IsZero() && timeutil.FormatISO(dueISO) == vm.Coming.ISO {
		for _, f := range due {
			vm.Coming.Due = append(vm.Coming.Due, dashboard.Due{Name: f.Name, Tage: f.Tage, Betrag: f.Betrag, Vorher: f.Vorher})
			dueBy[f.UserID] = "am " + partials.DM(dueISO) + " fällig"
		}
	}
	vm.Attention = attention(data.Board, dueBy)
	vm.AvgDayPct = avgDayPct(data)
	vm.Months = seasonBars(data, vm.Day.ISO, vm.AvgDayPct)
	vm.Best, vm.Worst = seasonFacts(data)
	plaetze := boardRanks(data.Board)
	for i, row := range data.Board {
		if i == 7 {
			break
		}
		vm.Top = append(vm.Top, dashboard.RankRow{
			Rank: plaetze[i], UserID: row.UserID, Name: row.UserName, Emoji: emoji.For(row.UserName),
			Pct: partials.Percent(row.AttendPercent), Streak: row.Streak,
		})
	}

	meta := s.seasonMeta(r, "Übersicht", "dashboard", season)
	meta.HeadNote = weekdayLong(today) + ", " + longDate(today)
	meta.HeadSub = "Stammtischjahr " + season.Label + " · " + restText(readOnly, today, seasonDays)
	meta.RefreshURL = r.URL.RequestURI()
	s.render(w, r, meta, dashboard.Page(vm))
}

// seasonThursdays sind alle gültigen Donnerstage des ganzen Jahres, auch die
// kommenden, aufsteigend. ListThursdays endet beim heutigen Tag, deshalb hier
// aus Kalender und Sperrtagen gerechnet.
func (s *Server) seasonThursdays(ctx context.Context, season store.Season) ([]time.Time, error) {
	excluded, err := s.store.ListExcludedDays(ctx, season.Period)
	if err != nil {
		return nil, err
	}
	skip := make(map[string]bool, len(excluded))
	for _, d := range excluded {
		skip[timeutil.FormatISO(d)] = true
	}
	return penalty.Thursdays(season.Start, season.End, skip), nil
}

// restText: wie viele Donnerstage das Jahr noch hat („noch 3 Donnerstage").
func restText(readOnly bool, today time.Time, seasonDays []time.Time) string {
	if readOnly {
		return "abgeschlossen"
	}
	n := 0
	for _, d := range seasonDays {
		if timeutil.FormatISO(d) >= timeutil.FormatISO(today) {
			n++
		}
	}
	switch n {
	case 0:
		return "alle Donnerstage gelaufen"
	case 1:
		return "noch ein Donnerstag"
	default:
		return fmt.Sprintf("noch %d Donnerstage", n)
	}
}

// comingThursday ist der nächste Donnerstag ab heute (heute selbst, wenn
// Donnerstag ist) – mit allen, die schon abgesagt haben. nil, wenn er nicht
// mehr ins Jahr fällt.
func (s *Server) comingThursday(ctx context.Context, season store.Season, today time.Time, seasonDays []time.Time) (*dashboard.ComingVM, error) {
	inDays := (int(time.Thursday) - int(today.Weekday()) + 7) % 7
	next := today.AddDate(0, 0, inDays)
	if !season.Contains(next) {
		return nil, nil
	}
	c := &dashboard.ComingVM{
		ISO:       timeutil.FormatISO(next),
		Day:       fmt.Sprintf("%d", next.Day()),
		MonthYear: partials.MonthsAbbr[next.Month()-1] + " " + fmt.Sprintf("%d", next.Year()),
		Long:      weekdayLong(next) + ", " + fmt.Sprintf("%d. %s", next.Day(), partials.MonthsLong[next.Month()-1]),
		Today:     inDays == 0,
	}
	switch inDays {
	case 0:
		c.When = "heute"
	case 1:
		c.When = "morgen"
	default:
		c.When = fmt.Sprintf("in %d Tagen", inDays)
	}
	excluded, err := s.store.IsExcludedDay(ctx, next)
	if err != nil {
		return nil, err
	}
	c.Excluded = excluded
	if excluded {
		return c, nil
	}
	// Letzter Donnerstag: danach kommt im Jahr keiner mehr – dann geht der
	// Jahresbericht statt des Wochenreports raus.
	c.Last = true
	for _, d := range seasonDays {
		if timeutil.FormatISO(d) > c.ISO {
			c.Last = false
			break
		}
	}
	absences, err := s.store.AbsencesOn(ctx, next)
	if err != nil {
		return nil, err
	}
	names, err := s.userNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range absences {
		c.Absent = append(c.Absent, dashPerson(a, names))
	}
	sort.Slice(c.Absent, func(i, j int) bool { return c.Absent[i].Name < c.Absent[j].Name })
	return c, nil
}

func (s *Server) userNames(ctx context.Context) (map[string]string, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(users))
	for _, u := range users {
		names[u.ID] = u.Name
	}
	return names, nil
}

func dashPerson(a store.Absence, names map[string]string) dashboard.Person {
	name := names[a.UserID]
	if name == "" {
		name = a.UserID
	}
	p := dashboard.Person{UserID: a.UserID, Name: name, Emoji: emoji.For(name)}
	if a.Message != nil {
		p.Message = *a.Message
	}
	return p
}

// fillDashboardDay füllt die Karte „Zuletzt am Stammtisch": den gewählten
// Donnerstag (?tag=), sonst den jüngsten gültigen – mit allen Mitgliedern
// zum Umschalten.
func (s *Server) fillDashboardDay(ctx context.Context, vm *dashboard.ViewModel, data seasonData, tag, jahr string) error {
	valid := data.valid()
	if len(valid) == 0 {
		vm.Day = dashboard.DayVM{Long: "Noch kein Donnerstag", DM: "–"}
		vm.Latest = true
		return nil
	}
	idx := len(valid) - 1
	for i, sd := range valid {
		if timeutil.FormatISO(sd.Date) == tag {
			idx = i
		}
	}
	vm.Latest = idx == len(valid)-1
	sd := valid[idx]
	present := data.present(sd)
	day := dashboard.DayVM{
		ISO:     timeutil.FormatISO(sd.Date),
		DM:      partials.DM(sd.Date),
		Long:    weekdayLong(sd.Date) + ", " + longDate(sd.Date),
		Present: present,
		Pct:     data.pct(sd),
	}
	link := func(d time.Time) string {
		v := url.Values{"tag": {timeutil.FormatISO(d)}}
		if jahr != "" {
			v.Set("jahr", jahr)
		}
		return "/dashboard?" + v.Encode()
	}
	if idx > 0 {
		prev := valid[idx-1]
		day.Delta = present - data.present(prev)
		day.HasDelta = true
		day.PrevHref = link(prev.Date)
	}
	if idx < len(valid)-1 {
		day.NextHref = link(valid[idx+1].Date)
	}

	absences, err := s.store.AbsencesOn(ctx, sd.Date)
	if err != nil {
		return err
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(users))
	for _, u := range users {
		names[u.ID] = u.Name
	}
	away := make(map[string]dashboard.Person, len(absences))
	for _, a := range absences {
		p := dashPerson(a, names)
		day.Absent = append(day.Absent, p)
		away[a.UserID] = p
	}
	sort.Slice(day.Absent, func(i, j int) bool { return day.Absent[i].Name < day.Absent[j].Name })
	for _, u := range users {
		if p, ok := away[u.ID]; ok {
			day.Roll = append(day.Roll, dashboard.RollPerson{Person: p, Absent: true})
			continue
		}
		day.Roll = append(day.Roll, dashboard.RollPerson{
			Person: dashboard.Person{UserID: u.ID, Name: u.Name, Emoji: emoji.For(u.Name)},
		})
	}
	// Alphabetisch, damit beim Umschalten niemand unter dem Finger wegrutscht.
	sort.SliceStable(day.Roll, func(i, j int) bool { return day.Roll[i].Name < day.Roll[j].Name })
	vm.Day = day
	return nil
}

// attention sind die laufenden Absage-Serien ab drei Wochen – ab fünf wird
// es teuer. due markiert, wem am kommenden Donnerstag eine Strafe droht.
func attention(board []store.LeaderboardRow, due map[string]string) []dashboard.AttnRow {
	var out []dashboard.AttnRow
	for _, r := range board {
		weeks := -r.Streak
		if weeks < 3 {
			continue
		}
		row := dashboard.AttnRow{
			UserID: r.UserID, Name: r.UserName, Emoji: emoji.For(r.UserName), Weeks: weeks,
			Due: due[r.UserID],
		}
		if rest := penalty.MinFehltage - weeks; rest > 0 {
			row.Badge = fmt.Sprintf("noch %d Wo.", rest)
		} else {
			row.Badge = fmt.Sprintf("%d € läuft", penalty.Betrag(weeks))
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weeks > out[j].Weeks })
	return out
}

// avgDayPct ist die mittlere Anwesenheit je gültigem Donnerstag (Prozent).
func avgDayPct(data seasonData) int {
	valid := data.valid()
	if len(valid) == 0 {
		return 0
	}
	sum := 0
	for _, sd := range valid {
		sum += data.pct(sd)
	}
	return (sum + len(valid)/2) / len(valid)
}

// seasonBars gruppiert die Donnerstage nach Monat für den Saisonverlauf.
// Balken über dem Schnitt sind kräftig, darunter blass; der beste Donnerstag
// ist markiert, der gewählte umrandet.
func seasonBars(data seasonData, selISO string, avg int) []dashboard.Month {
	best, bestPct := "", -1
	for _, sd := range data.valid() {
		if p := data.pct(sd); p > bestPct {
			best, bestPct = timeutil.FormatISO(sd.Date), p
		}
	}
	var months []dashboard.Month
	lastKey := ""
	for _, sd := range data.Days {
		key := sd.Date.Format("2006-01")
		if key != lastKey {
			months = append(months, dashboard.Month{Label: partials.MonthsAbbr[sd.Date.Month()-1]})
			lastKey = key
		}
		iso := timeutil.FormatISO(sd.Date)
		bar := dashboard.Bar{ISO: iso, Excluded: sd.Excluded}
		if sd.Excluded {
			bar.Class = "is-excluded"
			bar.Title = dayTitle(sd.Date, 0, 0, true)
		} else {
			pct := data.pct(sd)
			bar.H = max(4, pct)
			bar.Class = "is-lo"
			if pct >= avg {
				bar.Class = "is-hi"
			}
			bar.Sel = iso == selISO
			bar.Rec = iso == best
			bar.Title = dayTitle(sd.Date, data.present(sd), data.members(sd.Date), false)
		}
		months[len(months)-1].Bars = append(months[len(months)-1].Bars, bar)
	}
	return months
}

// seasonFacts: bester und schwächster Donnerstag (bei Gleichstand der
// jüngere/ältere – egal, es zählt die Zahl).
func seasonFacts(data seasonData) (dashboard.Fact, dashboard.Fact) {
	valid := data.valid()
	if len(valid) == 0 {
		none := dashboard.Fact{Value: "–"}
		return none, none
	}
	bi, wi := 0, 0
	for i, sd := range valid {
		if data.pct(sd) > data.pct(valid[bi]) {
			bi = i
		}
		if data.pct(sd) < data.pct(valid[wi]) {
			wi = i
		}
	}
	fact := func(sd store.StripDay) dashboard.Fact {
		return dashboard.Fact{
			Value: fmt.Sprintf("%d/%d · %s", data.present(sd), data.members(sd.Date), partials.DM(sd.Date)),
			Sub:   fmt.Sprintf("%d %% da", data.pct(sd)),
		}
	}
	return fact(valid[bi]), fact(valid[wi])
}

// prevSeasonDelta vergleicht die Quote mit dem Vorjahr (dessen Endstand).
func (s *Server) prevSeasonDelta(ctx context.Context, season store.Season, avg int) (string, int, bool) {
	seasons, err := s.store.ListSeasons(ctx)
	if err != nil {
		return "", 0, false
	}
	var prev *store.Season
	for i := range seasons {
		sn := seasons[i]
		if sn.End.Before(season.Start) && (prev == nil || sn.End.After(prev.End)) {
			prev = &seasons[i]
		}
	}
	if prev == nil {
		return "", 0, false
	}
	board, err := s.store.Leaderboard(ctx, prev.Period)
	if err != nil || len(board) == 0 {
		return "", 0, false
	}
	return prev.Label, avg - avgRate(board), true
}
