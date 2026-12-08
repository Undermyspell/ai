package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/michael/zumba-shared/domain"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/emoji"
	"github.com/michael/zumba-admin-ui/web/templates/days"
	"github.com/michael/zumba-admin-ui/web/templates/partials"
)

func (s *Server) handleDays(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	data, err := s.loadSeasonData(ctx, season)
	if err != nil {
		s.fail(w, "days", err)
		return
	}
	absences, err := s.store.ListAbsences(ctx, season.Period)
	if err != nil {
		s.fail(w, "absences", err)
		return
	}
	locked, err := s.store.ListExcludedDays(ctx, season.Period)
	if err != nil {
		s.fail(w, "excluded", err)
		return
	}
	absent := make(map[string]bool, len(absences))
	for _, a := range absences {
		absent[a.UserID+"|"+timeutil.FormatISO(a.Date)] = true
	}

	vm := days.ListVM{
		ReadOnly: archived(season),
		Query:    seasonQuery(r),
		Jahr:     r.URL.Query().Get("jahr"),
		Range:    dateNum(season.Start) + " – " + dateNum(season.End),
	}
	valid := data.valid()
	if len(valid) > 0 {
		vm.SelISO = timeutil.FormatISO(valid[len(valid)-1].Date)
	}
	// ?tag= wählt einen gelaufenen, nicht gesperrten Donnerstag des Jahres.
	if tag := r.URL.Query().Get("tag"); tag != "" {
		for _, sd := range valid {
			if timeutil.FormatISO(sd.Date) == tag {
				vm.SelISO = tag
			}
		}
	}

	vm.Months = dayMonths(season, data, locked, vm.SelISO)
	vm.Curve = dayCurve(vm.Months)
	vm.Facts = dayFacts(season, data, len(locked))

	for i, sd := range data.Days {
		iso := timeutil.FormatISO(sd.Date)
		present, total := data.present(sd), data.members(sd.Date)
		pct := data.pct(sd)
		col := days.Col{
			ISO: iso, Day: sd.Date.Format("02"), Month: partials.MonthsAbbr[sd.Date.Month()-1],
			Excluded:   sd.Excluded,
			MonthStart: i == 0 || data.Days[i-1].Date.Month() != sd.Date.Month(),
			Present:    present,
		}
		if sd.Excluded {
			col.Info = timeutil.FormatDE(sd.Date) + " · Sperrtag"
			col.CountClass = "is-excluded"
		} else {
			col.Info = fmt.Sprintf("%s · %d/%d anwesend", timeutil.FormatDE(sd.Date), present, total)
			switch {
			case pct >= 85:
				col.CountClass = "is-top"
			case pct < 50:
				col.CountClass = "is-low"
			}
		}
		if iso == vm.SelISO {
			vm.SelInfo = col.Info
		}
		vm.Cols = append(vm.Cols, col)
	}

	for _, row := range data.Board {
		mr := days.Row{
			UserID: row.UserID, Name: row.UserName, Emoji: emoji.For(row.UserName),
			Pct: partials.Percent(row.AttendPercent),
		}
		for i, sd := range data.Days {
			iso := timeutil.FormatISO(sd.Date)
			c := days.Cell{ISO: iso, Excluded: sd.Excluded, Border: vm.Cols[i].MonthStart}
			c.NotYet = !sd.Excluded && row.EffectiveStart.After(sd.Date)
			c.Absent = absent[row.UserID+"|"+iso]
			label := partials.DM(sd.Date)
			switch {
			case sd.Excluded:
				c.Title = row.UserName + " · " + label + " · Sperrtag"
			case c.NotYet:
				c.Title = row.UserName + " · " + label + " · noch nicht dabei"
			case c.Absent:
				c.Title = row.UserName + " · " + label + " · abgemeldet"
			default:
				c.Title = row.UserName + " · " + label + " · anwesend"
			}
			mr.Cells = append(mr.Cells, c)
		}
		vm.Rows = append(vm.Rows, mr)
	}

	if vm.SelISO != "" {
		sel, _ := timeutil.ParseISO(vm.SelISO)
		panel, err := s.sheetVM(ctx, sel)
		if err != nil {
			s.fail(w, "day panel", err)
			return
		}
		vm.Panel, vm.HasPanel = panel, true
	}

	meta := s.seasonMeta(r, "Donnerstage", "days", season)
	meta.HeadNote = "Stammtischjahr " + season.Label
	meta.HeadSub = daysHeadSub(season, data, len(locked))
	meta.TabCounts = []partials.TabCount{{Key: "excluded", Count: fmt.Sprint(len(locked))}}
	meta.RefreshURL = r.URL.RequestURI()
	s.render(w, r, meta, days.List(vm))
}

// dayMonths ordnet alle Donnerstage des Stammtischjahres nach Monaten:
// gelaufene mit Anwesenheit und Flächenstufe, gesperrte gestrichelt,
// kommende als Rahmen – der nächste hervorgehoben.
func dayMonths(season store.Season, data seasonData, locked []time.Time, sel string) []days.Month {
	past := make(map[string]store.StripDay, len(data.Days))
	for _, sd := range data.Days {
		past[timeutil.FormatISO(sd.Date)] = sd
	}
	isLocked := make(map[string]bool, len(locked))
	for _, d := range locked {
		isLocked[timeutil.FormatISO(d)] = true
	}
	var out []days.Month
	nextSet := false
	for _, t := range thursdaysIn(season.Start, season.End) {
		iso := timeutil.FormatISO(t)
		label := partials.MonthsAbbr[t.Month()-1]
		if len(out) == 0 || out[len(out)-1].Label != label || len(out[len(out)-1].Tiles) >= 5 && t.Day() <= 7 {
			m := days.Month{Label: label}
			if t.Month() == time.December || t.Month() == time.January && len(out) == 0 {
				m.Year = "’" + t.Format("06")
			}
			out = append(out, m)
		}
		tile := days.Tile{ISO: iso, Day: t.Format("02")}
		sd, wasPast := past[iso]
		switch {
		case isLocked[iso] || wasPast && sd.Excluded:
			tile.Excluded, tile.Sub = true, "gesperrt"
			tile.Title = timeutil.FormatDE(t) + " · gesperrt"
		case wasPast:
			present, total := data.present(sd), data.members(sd.Date)
			tile.Sub = fmt.Sprintf("%d/%d", present, total)
			tile.Present, tile.Total = present, total
			tile.Level = dayLevel(data.pct(sd))
			tile.Selected = iso == sel
			tile.Title = fmt.Sprintf("%s · %d von %d da", timeutil.FormatDE(t), present, total)
		default:
			tile.Future = true
			if !nextSet {
				nextSet, tile.Next, tile.Sub = true, true, "kommt"
				tile.Title = timeutil.FormatDE(t) + " · nächster Stammtisch"
			} else {
				tile.Title = timeutil.FormatDE(t) + " · kommt"
			}
		}
		out[len(out)-1].Tiles = append(out[len(out)-1].Tiles, tile)
	}
	// Ein Dezember an beiden Enden des Jahres braucht die Jahreszahl, um
	// unterscheidbar zu sein – sonst bleibt sie weg.
	if len(out) > 0 && out[0].Label != out[len(out)-1].Label {
		for i := range out {
			out[i].Year = ""
		}
	}
	return out
}

// dayLevel: Flächenstärke der Kachel nach Quote (60 % blass … 85 %+ voll).
func dayLevel(pct int) int {
	switch {
	case pct >= 85:
		return 5
	case pct >= 80:
		return 4
	case pct >= 70:
		return 3
	case pct >= 65:
		return 2
	default:
		return 1
	}
}

// dayCurve legt die Kurve „Anwesende je Donnerstag" unter die Kacheln: jeder
// gelaufene Donnerstag ist ein Punkt in seiner Monatsspalte (gleich verteilt
// über die Spaltenbreite), Sperrtage und kommende Donnerstage unterbrechen die
// Linie. Dazu der Saison-Schnitt als Linie. Koordinaten in Prozent (0–100);
// y=100 ist die Grundlinie, die Höchstzahl der Runde liegt bei y=10.
func dayCurve(months []days.Month) days.Curve {
	var c days.Curve
	maxBase, sum, n := 0, 0, 0
	for _, m := range months {
		for _, t := range m.Tiles {
			if !t.Excluded && !t.Future && t.Total > 0 {
				maxBase = max(maxBase, t.Total)
				sum += t.Present
				n++
			}
		}
	}
	if n == 0 || maxBase == 0 || len(months) == 0 {
		return c
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	y := func(v float64) float64 { return 100 - v/float64(maxBase)*90 }

	var xs, ys []float64
	flush := func() {
		switch len(xs) {
		case 0:
			return
		case 1: // ein einzelner Tag zwischen zwei Lücken: kurzer Strich
			xs = []float64{xs[0] - 0.4, xs[0] + 0.4}
			ys = []float64{ys[0], ys[0]}
		}
		var line strings.Builder
		for i := range xs {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&line, "%s%s,%s ", cmd, f(xs[i]), f(ys[i]))
		}
		l := strings.TrimSpace(line.String())
		c.Lines = append(c.Lines, l)
		c.Areas = append(c.Areas, l+" L"+f(xs[len(xs)-1])+",100 L"+f(xs[0])+",100 Z")
		xs, ys = nil, nil
	}

	w := 100 / float64(len(months))
	for i, m := range months {
		if i > 0 {
			c.Bounds = append(c.Bounds, f(float64(i)*w))
		}
		k := float64(len(m.Tiles))
		for j, t := range m.Tiles {
			x := (float64(i) + (float64(j)+0.5)/k) * w
			switch {
			case t.Excluded:
				flush()
				c.Gaps = append(c.Gaps, days.CurveGap{Style: "--x:" + f(x), Title: t.Title})
			case t.Future || t.Total == 0:
				flush()
			default:
				py := y(float64(t.Present))
				xs, ys = append(xs, x), append(ys, py)
				edge := ""
				switch {
				case x < 10:
					edge = "start"
				case x > 90:
					edge = "end"
				}
				c.Points = append(c.Points, days.CurvePoint{
					ISO:      t.ISO,
					Style:    "--x:" + f(x) + ";--w:" + f(w/k) + ";--y:" + f(py),
					Tip:      t.Title,
					Selected: t.Selected,
					Edge:     edge,
				})
			}
		}
	}
	flush()

	avg := float64(sum) / float64(n)
	c.Label = "Saison-Ø " + decimalDE(avg)
	c.AvgY = f(y(avg))
	c.Max = strconv.Itoa(maxBase)
	c.MaxY = f(y(float64(maxBase)))
	return c
}

// dayFacts: drei Zahlen unter den Kacheln.
func dayFacts(season store.Season, data seasonData, locked int) []days.Fact {
	all := len(thursdaysIn(season.Start, season.End))
	valid := data.valid()
	run := days.Fact{Label: "Gelaufen", Value: fmt.Sprintf("%d von %d", len(valid), all-locked)}
	if rest := all - locked - len(valid); rest > 0 {
		run.Sub = fmt.Sprintf("%d stehen noch aus", rest)
		if rest == 1 {
			run.Sub = "einer steht noch aus"
		}
	} else {
		run.Sub = "Jahr komplett"
	}
	avg := days.Fact{Label: "Ø anwesend", Value: "–"}
	if len(valid) > 0 {
		sum, base := 0, 0
		for _, sd := range valid {
			sum += data.present(sd)
			base = max(base, data.members(sd.Date))
		}
		avg.Value = fmt.Sprintf("%s von %d", decimalDE(float64(sum)/float64(len(valid))), base)
		avg.Sub = fmt.Sprintf("Quote %d %%", avgRate(data.Board))
	}
	lk := days.Fact{Label: "Gesperrt", Value: fmt.Sprintf("%d Donnerstage", locked), Sub: "zählen nirgends mit"}
	if locked == 1 {
		lk.Value = "1 Donnerstag"
	}
	return []days.Fact{run, avg, lk}
}

// daysHeadSub: „47 gelaufen · 6 gesperrt · nächster am Do., 10.12.".
func daysHeadSub(season store.Season, data seasonData, locked int) string {
	sub := fmt.Sprintf("%d gelaufen · %d gesperrt", len(data.valid()), locked)
	today := timeutil.StartOfDay(time.Now())
	for _, t := range thursdaysIn(season.Start, season.End) {
		if !t.Before(today) {
			return sub + " · nächster am Do., " + partials.DM(t)
		}
	}
	return sub
}

// decimalDE: eine Nachkommastelle mit Komma („11,3").
func decimalDE(f float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", f), ".", ",", 1)
}

// handleDayDetail zeigt einen Donnerstag: mit ?sheet=1 als Bottom-Sheet
// (HTMX-Fragment), sonst als eigene Seite.
func (s *Server) handleDayDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	date, err := timeutil.ParseISO(r.PathValue("date"))
	if err != nil {
		http.Error(w, "ungültiges Datum", http.StatusBadRequest)
		return
	}
	vm, err := s.sheetVM(ctx, date)
	if err != nil {
		s.fail(w, "day", err)
		return
	}
	if r.URL.Query().Get("sheet") != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := days.Sheet(vm).Render(ctx, w); err != nil {
			s.fail(w, "render sheet", err)
		}
		return
	}
	meta := s.meta(timeutil.FormatDEShort(date), "days")
	meta.Heading = vm.Long
	meta.BackHref, meta.BackLabel = "/days", "Alle Donnerstage"
	meta.HeadNote = "KW " + fmt.Sprint(vm.KW)
	meta.RefreshURL = r.URL.RequestURI()
	s.render(w, r, meta, days.Detail(vm))
}

func (s *Server) sheetVM(ctx context.Context, date time.Time) (days.SheetVM, error) {
	vm := days.SheetVM{
		ISO:   timeutil.FormatISO(date),
		Long:  weekdayLong(date) + ", " + longDate(date),
		Short: weekdayLong(date)[:2] + "., " + fmt.Sprintf("%d. %s", date.Day(), partials.MonthsLong[date.Month()-1]),
		KW:    partials.KW(date),
	}

	season, err := s.store.SeasonAt(ctx, date)
	if err != nil && !errors.Is(err, domain.ErrNoSeason) {
		return vm, err
	}
	// Ohne gepflegtes Jahr ist der Tag nicht auswertbar – anzeigen ja,
	// ändern nein.
	hasSeason := err == nil
	vm.ReadOnly = !hasSeason || archived(season)
	if hasSeason {
		vm.Season = season.Label
	}

	excluded, err := s.store.IsExcludedDay(ctx, date)
	if err != nil {
		return vm, err
	}
	vm.Excluded = excluded

	// Nachbarn und Chip-Leiste: die gültigen Donnerstage des Jahres.
	if hasSeason {
		thursdays, err := s.store.ListThursdays(ctx, season.Period) // neueste zuerst
		if err != nil {
			return vm, err
		}
		asc := make([]time.Time, len(thursdays))
		for i, t := range thursdays {
			asc[len(thursdays)-1-i] = t
		}
		idx := -1
		for i, t := range asc {
			if t.Equal(date) {
				idx = i
			}
		}
		if idx > 0 {
			vm.PrevISO = timeutil.FormatISO(asc[idx-1])
		}
		if idx >= 0 && idx < len(asc)-1 {
			vm.NextISO = timeutil.FormatISO(asc[idx+1])
		}
		// 14 Chips, der gewählte Tag möglichst weit rechts.
		end := len(asc)
		if idx >= 0 {
			end = min(len(asc), max(idx+4, 14))
		}
		for _, t := range asc[max(0, end-14):end] {
			iso := timeutil.FormatISO(t)
			vm.Strip = append(vm.Strip, days.Chip{ISO: iso, Label: partials.DM(t), Active: iso == vm.ISO})
		}
	}

	if excluded {
		return vm, nil
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return vm, err
	}
	absences, err := s.store.AbsencesOn(ctx, date)
	if err != nil {
		return vm, err
	}
	msgs := make(map[string]*string, len(absences))
	for _, a := range absences {
		msgs[a.UserID] = a.Message
	}
	for _, u := range users {
		msg, absent := msgs[u.ID]
		p := days.Person{UserID: u.ID, Name: u.Name, Emoji: emoji.For(u.Name), Absent: absent}
		if msg != nil {
			p.Message = *msg
		}
		if absent {
			vm.Absent++
		} else {
			vm.Present++
		}
		vm.Cells = append(vm.Cells, p)
	}
	// Alphabetisch, damit beim Umschalten niemand unter dem Finger wegrutscht.
	sort.SliceStable(vm.Cells, func(i, j int) bool { return vm.Cells[i].Name < vm.Cells[j].Name })
	return vm, nil
}

func weekdayLong(t time.Time) string {
	return []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}[t.Weekday()]
}
