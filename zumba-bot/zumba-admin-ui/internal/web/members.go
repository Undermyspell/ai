package web

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/emoji"
	"github.com/michael/zumba-admin-ui/web/templates/members"
	"github.com/michael/zumba-admin-ui/web/templates/partials"
)

// lastDaysInList: so viele Donnerstage zeigt die Runde je Mitglied als Punkte.
const lastDaysInList = 8

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	data, err := s.loadSeasonData(ctx, season)
	if err != nil {
		s.fail(w, "members", err)
		return
	}
	q := seasonQuery(r)
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	sortBy := r.URL.Query().Get("sort")
	if sortBy != "name" && sortBy != "serie" {
		sortBy = "quote"
	}

	// Die letzten Donnerstage (ohne Sperrtage) und wer an ihnen fehlte.
	valid := data.valid()
	last := valid[max(len(valid)-lastDaysInList, 0):]
	absent := map[string]bool{} // userID|ISO
	if len(last) > 0 {
		abs, err := s.store.ListAbsences(ctx, timeutil.Period{Start: last[0].Date, End: last[len(last)-1].Date})
		if err != nil {
			s.fail(w, "absences", err)
			return
		}
		for _, a := range abs {
			absent[a.UserID+"|"+timeutil.FormatISO(a.Date)] = true
		}
	}

	fines := s.memberFines(ctx, season)
	noShow := map[string]bool{} // userID|ISO eines No-Shows
	for _, e := range fines.all {
		if e.Art == penalty.ArtNoShow && e.Status != penalty.StatusGeloescht {
			noShow[e.UserID+"|"+timeutil.FormatISO(e.Datum)] = true
		}
	}

	vm := members.ListVM{
		Query: q, Search: search, Total: len(data.Board),
		Year: r.URL.Query().Get("jahr"),
	}
	for _, by := range []struct{ key, label string }{{"quote", "Quote"}, {"name", "Name"}, {"serie", "Serie"}} {
		vm.Sorts = append(vm.Sorts, members.Link{Label: by.label, Href: sortURL(r, by.key), Active: by.key == sortBy})
	}
	if len(last) > 0 {
		vm.LastRange = partials.DM(last[0].Date) + " – " + partials.DM(last[len(last)-1].Date)
	}
	needle := strings.ToLower(search)
	ranks := boardRanks(data.Board)
	for i, row := range data.Board {
		if needle != "" && !strings.Contains(strings.ToLower(row.UserName), needle) {
			continue
		}
		m := members.Row{
			UserID: row.UserID, Name: row.UserName, Emoji: emoji.For(row.UserName),
			Rank: ranks[i], Pct: partials.Percent(row.AttendPercent),
			Attend: row.AttendanceCount, Away: row.AwayCount, Streak: row.Streak,
		}
		for _, sd := range last {
			iso := timeutil.FormatISO(sd.Date)
			d := members.Mark{State: "da", Title: partials.DM(sd.Date) + " · da"}
			switch {
			case row.EffectiveStart.After(sd.Date):
				d = members.Mark{State: "neu", Title: partials.DM(sd.Date) + " · noch nicht dabei"}
			case absent[row.UserID+"|"+iso]:
				d = members.Mark{State: "weg", Title: partials.DM(sd.Date) + " · abgemeldet"}
			case noShow[row.UserID+"|"+iso]:
				d = members.Mark{State: "noshow", Title: partials.DM(sd.Date) + " · No-Show"}
			}
			m.Last = append(m.Last, d)
		}
		m.Fine = fines.badge(row.UserID, row.Streak)
		vm.Rows = append(vm.Rows, m)
	}
	// Ein eindeutiger Treffer aus der Suche führt direkt zum Mitglied.
	if search != "" && len(vm.Rows) == 1 {
		http.Redirect(w, r, "/members/"+vm.Rows[0].UserID+q, http.StatusSeeOther)
		return
	}
	switch sortBy {
	case "name":
		sort.SliceStable(vm.Rows, func(i, j int) bool {
			return strings.ToLower(vm.Rows[i].Name) < strings.ToLower(vm.Rows[j].Name)
		})
	case "serie":
		sort.SliceStable(vm.Rows, func(i, j int) bool { return vm.Rows[i].Streak > vm.Rows[j].Streak })
	}

	vm.Notes = memberNotes(data.Board, fines)
	vm.Best = memberBests(data)

	meta := s.seasonMeta(r, "Die Runde", "members", season)
	meta.HeadNote = fmt.Sprintf("%d Mitglieder · Ø %d %%", len(data.Board), avgRate(data.Board))
	meta.HeadSub = fmt.Sprintf("Stammtischjahr %s · %d Donnerstage gelaufen", season.Label, len(valid))
	meta.RefreshURL = r.URL.RequestURI()
	s.render(w, r, meta, members.List(vm))
}

func (s *Server) handleMemberDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	season, ok := s.pageSeason(w, r)
	if !ok {
		return
	}
	userID := r.PathValue("userId")
	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		s.fail(w, "user", err)
		return
	}
	if user == nil {
		http.NotFound(w, r)
		return
	}
	data, err := s.loadSeasonData(ctx, season)
	if err != nil {
		s.fail(w, "member", err)
		return
	}
	absences, err := s.store.ListUserAbsences(ctx, season.Period, userID)
	if err != nil {
		s.fail(w, "absences", err)
		return
	}
	msgs := make(map[string]*string, len(absences))
	for _, a := range absences {
		msgs[timeutil.FormatISO(a.Date)] = a.Message
	}

	vm := members.DetailVM{
		UserID: user.ID, Name: user.Name, Emoji: emoji.For(user.Name),
		U: len(data.Board), ReadOnly: archived(season), Query: seasonQuery(r),
		Season: season.Label, AvgPct: avgRate(data.Board),
	}
	start := time.Time{}
	plaetze := boardRanks(data.Board)
	for i, row := range data.Board {
		if row.UserID == userID {
			vm.Rank = plaetze[i]
			vm.Pct = partials.Percent(row.AttendPercent)
			vm.Attend, vm.Away, vm.Streak = row.AttendanceCount, row.AwayCount, row.Streak
			start = row.EffectiveStart
		}
	}
	if !start.IsZero() && start.After(season.Start) {
		vm.Joined = timeutil.FormatDE(start)
	}

	months := map[string]*members.Month{}
	var monthOrder []string
	for _, sd := range data.Days {
		if sd.Date.Before(start) {
			continue // vor dem Einstieg
		}
		iso := timeutil.FormatISO(sd.Date)
		msg, isAway := msgs[iso]
		state := "anwesend"
		switch {
		case sd.Excluded:
			state = "Sperrtag"
		case isAway:
			state = "abgemeldet"
		}
		vm.Strip = append(vm.Strip, members.Dot{
			ISO: iso, Absent: isAway, Excluded: sd.Excluded,
			Title: partials.DM(sd.Date) + " · " + state,
			Month: monthStart(sd.Date, vm.Strip),
		})
		if sd.Excluded {
			continue
		}
		mk := sd.Date.Format("2006-01")
		mo, ok := months[mk]
		if !ok {
			mo = &members.Month{Label: monthShort(sd.Date)}
			months[mk] = mo
			monthOrder = append(monthOrder, mk)
		}
		mo.Days++
		if !isAway {
			mo.Present++
		}
		mo.RoundPct += data.pct(sd)

		e := members.Entry{ISO: iso, Short: "Do., " + partials.DM(sd.Date), KW: partials.KW(sd.Date), Absent: isAway}
		if msg != nil {
			e.Message = *msg
		}
		vm.Entries = append([]members.Entry{e}, vm.Entries...)
	}
	for _, mk := range monthOrder {
		mo := months[mk]
		mo.Pct = partials.Pct(mo.Present, mo.Days)
		mo.RoundPct /= mo.Days
		vm.Months = append(vm.Months, *mo)
	}
	vm.BestMonth = bestMonth(vm.Months)

	// Beginn der laufenden Serie: der älteste Donnerstag am Stück mit
	// demselben Zustand wie der jüngste.
	if len(vm.Entries) > 0 {
		first := vm.Entries[0]
		for _, e := range vm.Entries {
			if e.Absent != first.Absent {
				break
			}
			vm.StreakSince = e.Short
		}
	}
	for _, e := range vm.Entries {
		if e.Absent && e.Message != "" {
			vm.ExcuseCount++
			if len(vm.Excuses) < 4 {
				vm.Excuses = append(vm.Excuses, e)
			}
		}
	}

	// Der kommende Donnerstag: Absage im Voraus eintragen oder zurücknehmen.
	if !vm.ReadOnly {
		today := timeutil.StartOfDay(time.Now())
		next := today.AddDate(0, 0, (int(time.Thursday)-int(today.Weekday())+7)%7)
		alreadyListed := len(data.Days) > 0 && !data.Days[len(data.Days)-1].Date.Before(next)
		if season.Contains(next) && !next.Before(start) && !alreadyListed {
			excluded, err := s.store.IsExcludedDay(ctx, next)
			if err != nil {
				log.Printf("excluded %s: %v", timeutil.FormatISO(next), err)
			}
			if !excluded {
				iso := timeutil.FormatISO(next)
				msg, isAway := msgs[iso]
				vm.Next = &members.Entry{
					ISO: iso, Short: "Do., " + partials.DM(next), KW: partials.KW(next),
					Absent: isAway, InDays: int(next.Sub(today).Hours()/24 + .5),
				}
				if msg != nil {
					vm.Next.Message = *msg
				}
			}
		}
	}

	fines := s.memberFines(ctx, season)
	for _, e := range fines.all {
		if e.UserID != userID || e.Status == penalty.StatusGeloescht {
			continue
		}
		f := members.Fine{Betrag: e.Betrag, Open: e.Status == penalty.StatusOffen, Art: fineArt(e.Art)}
		switch e.Art {
		case penalty.ArtFehltage:
			f.Detail = fmt.Sprintf("%d Wochen in Folge seit Do., %s", e.Tage, partials.DM(e.Datum))
			f.Running = f.Open && vm.Streak <= -penalty.MinFehltage
			if f.Running {
				f.NextBetrag = penalty.Betrag(e.Tage + 1)
			}
		default:
			f.Detail = "Do., " + partials.DM(e.Datum) + " · nicht abgemeldet, nicht da"
		}
		if e.BeglichenAm != nil {
			f.Paid = partials.DM(*e.BeglichenAm)
		}
		if f.Open {
			vm.OpenSum += f.Betrag
			if f.Running {
				vm.Running = true
				vm.NextBetrag = f.NextBetrag
			}
		}
		vm.Fines = append(vm.Fines, f)
	}

	meta := s.seasonMeta(r, user.Name, "members", season)
	meta.Heading = user.Name
	meta.BackHref = "/members" + vm.Query
	meta.BackLabel = "Die Runde"
	meta.RefreshURL = r.URL.RequestURI()
	s.render(w, r, meta, members.Detail(vm))
}

// boardRanks vergibt die Plätze der Rangliste wie im Sport ("1-2-2-4") –
// gleichauf ist, wer gleich oft da war und dieselbe Quote hat. Dieselbe Regel
// wie in der Bot-Statistik.
func boardRanks(board []store.LeaderboardRow) []int {
	return domain.CompetitionRanks(len(board), func(i int) bool {
		return board[i].AttendanceCount == board[i-1].AttendanceCount && board[i].AttendPercent == board[i-1].AttendPercent
	})
}

// memberFineSet ist die Strafenlage aus Sicht der Runde: nur lesen, nie
// persistieren – das Öffnen der Mitgliederseiten legt keine Zeilen an.
type memberFineSet struct {
	all []penalty.Entry
}

func (s *Server) memberFines(ctx context.Context, season store.Season) memberFineSet {
	lage, err := s.strafenLage(ctx, season, false)
	if err != nil {
		log.Printf("strafen (runde): %v", err) // Seite bleibt, nur ohne Strafen
		return memberFineSet{}
	}
	return memberFineSet{all: lage.entries}
}

// open summiert die offenen Strafen eines Mitglieds; running meldet eine
// Fehltage-Strafe, deren Serie noch läuft.
func (f memberFineSet) open(userID string, streak int) (sum int, running, noShow bool) {
	for _, e := range f.all {
		if e.UserID != userID || e.Status != penalty.StatusOffen {
			continue
		}
		sum += e.Betrag
		switch e.Art {
		case penalty.ArtFehltage:
			running = running || streak <= -penalty.MinFehltage
		case penalty.ArtNoShow:
			noShow = true
		}
	}
	return sum, running, noShow
}

func (f memberFineSet) badge(userID string, streak int) members.Badge {
	sum, running, _ := f.open(userID, streak)
	switch {
	case sum == 0:
		return members.Badge{}
	case running:
		return members.Badge{Text: fmt.Sprintf("%d € läuft", sum), Class: "badge-red"}
	default:
		return members.Badge{Text: fmt.Sprintf("%d €", sum), Class: "badge-amber"}
	}
}

// memberNotes: wer gerade auffällt – Absage-Serien ab drei Wochen und offene
// Strafen.
func memberNotes(board []store.LeaderboardRow, fines memberFineSet) []members.Note {
	var notes []members.Note
	rows := append([]store.LeaderboardRow(nil), board...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Streak < rows[j].Streak })
	for _, row := range rows {
		sum, running, noShow := fines.open(row.UserID, row.Streak)
		n := members.Note{UserID: row.UserID, Name: row.UserName, Emoji: emoji.For(row.UserName)}
		switch {
		case row.Streak <= -3:
			n.Text = fmt.Sprintf("%d Absagen in Folge", -row.Streak)
			left := penalty.MinFehltage + row.Streak
			switch {
			case running:
				n.Badge = members.Badge{Text: fmt.Sprintf("%d € läuft", sum), Class: "badge-red"}
			case left == 1:
				n.Badge = members.Badge{Text: "nächste Absage kostet", Class: "badge-amber"}
			case left > 1:
				n.Badge = members.Badge{Text: fmt.Sprintf("noch %d Wochen", left), Class: "badge-neutral"}
			case sum > 0:
				n.Badge = members.Badge{Text: fmt.Sprintf("%d € offen", sum), Class: "badge-red"}
			}
		case noShow:
			n.Text = "No-Show offen"
			n.Badge = members.Badge{Text: fmt.Sprintf("%d € offen", sum), Class: "badge-amber"}
		case sum > 0:
			n.Text = "Strafe offen"
			n.Badge = members.Badge{Text: fmt.Sprintf("%d € offen", sum), Class: "badge-amber"}
		default:
			continue
		}
		notes = append(notes, n)
	}
	return notes
}

// memberBests: längste laufende Serie, höchste Quote, bester Abend.
func memberBests(data seasonData) []members.Best {
	var out []members.Best
	var streak *store.LeaderboardRow
	for i := range data.Board {
		if data.Board[i].Streak > 0 && (streak == nil || data.Board[i].Streak > streak.Streak) {
			streak = &data.Board[i]
		}
	}
	if streak != nil {
		out = append(out, members.Best{Label: "Längste laufende Serie", Who: streak.UserName, Emoji: emoji.For(streak.UserName), Value: fmt.Sprintf("%d Do.", streak.Streak)})
	}
	if len(data.Board) > 0 {
		top := data.Board[0]
		out = append(out, members.Best{Label: "Höchste Quote", Who: top.UserName, Emoji: emoji.For(top.UserName), Value: fmt.Sprintf("%d %%", partials.Percent(top.AttendPercent))})
	}
	var best *store.StripDay
	for i, sd := range data.Days {
		if sd.Excluded {
			continue
		}
		if best == nil || data.present(sd) > data.present(*best) {
			best = &data.Days[i]
		}
	}
	if best != nil {
		out = append(out, members.Best{Label: "Volles Haus", Who: "Do., " + partials.DM(best.Date), Value: fmt.Sprintf("%d/%d", data.present(*best), data.members(best.Date))})
	}
	return out
}

func fineArt(a penalty.Art) string {
	if a == penalty.ArtNoShow {
		return "No-Show"
	}
	return "Fehltage"
}

var monthNames = [...]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"}

func monthShort(t time.Time) string { return monthNames[t.Month()-1] }

// monthStart beschriftet das erste Feld eines Monats im Verlauf-Streifen.
func monthStart(t time.Time, before []members.Dot) string {
	if len(before) > 0 {
		prev, err := timeutil.ParseISO(before[len(before)-1].ISO)
		if err == nil && prev.Month() == t.Month() {
			return ""
		}
	}
	return monthShort(t)
}

func bestMonth(ms []members.Month) string {
	best := -1
	for i, m := range ms {
		if m.Days < 2 {
			continue
		}
		if best < 0 || m.Pct > ms[best].Pct {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return fmt.Sprintf("%s (%d von %d)", ms[best].Label, ms[best].Present, ms[best].Days)
}

// sortURL ist der Link eines Sortier-Knopfs; Suche und Jahr bleiben.
func sortURL(r *http.Request, by string) string {
	v := url.Values{}
	if j := r.URL.Query().Get("jahr"); j != "" {
		v.Set("jahr", j)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		v.Set("q", q)
	}
	if by != "quote" {
		v.Set("sort", by)
	}
	if len(v) == 0 {
		return "/members"
	}
	return "/members?" + v.Encode()
}
