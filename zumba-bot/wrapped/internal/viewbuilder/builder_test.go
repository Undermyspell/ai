package viewbuilder

import (
	"testing"

	"github.com/michael/zumba-shared/domain"

	"github.com/michael/stammtisch-wrapped/pkg/models"
)

func season(start, end string) domain.Season {
	return domain.Season{Label: "2026", Period: domain.Period{Start: do(start), End: do(end)}}
}

// Das Stammtischjahr 2026 läuft bis zur Weihnachtsfeier 2026: Dezember kommt
// zweimal vor und bekommt das Jahr dazu, die Monate dazwischen nicht.
func TestPeriodMonthsAusDerSeason(t *testing.T) {
	months := periodMonths(season("2025-12-01", "2026-12-14"))
	if len(months) != 13 {
		t.Fatalf("Monate = %d, want 13 (Dez 2025 bis Dez 2026)", len(months))
	}
	first, second, last := months[0], months[1], months[12]
	if first.Key != "2025-12" || first.Label != "Dez ’25" || first.Long != "Dezember 2025" {
		t.Errorf("erster Monat = %+v", first)
	}
	if second.Key != "2026-01" || second.Label != "Jan" || second.Long != "Januar" {
		t.Errorf("zweiter Monat = %+v", second)
	}
	if last.Key != "2026-12" || last.Label != "Dez ’26" || last.Long != "Dezember 2026" {
		t.Errorf("letzter Monat = %+v", last)
	}
}

func TestPeriodMonthsZwoelfMonateOhneJahreszahl(t *testing.T) {
	months := periodMonths(season("2025-12-01", "2026-11-30"))
	if len(months) != 12 || months[0].Label != "Dez" || months[11].Label != "Nov" {
		t.Fatalf("Monate = %+v", months)
	}
}

func TestPeriodMonthsOhneSeason(t *testing.T) {
	if got := periodMonths(domain.Season{}); got != nil {
		t.Fatalf("ohne Season: %+v", got)
	}
	cells, _ := buildAttendanceHeatmap(nil, nil, nil)
	if cells != nil {
		t.Fatalf("ohne Monate: %+v", cells)
	}
}

// Der laufende Dezember steht in der Heatmap, mit seinen Werten aus MonthStats.
func TestHeatmapZeigtDezemberDerWeihnachtsfeier(t *testing.T) {
	months := periodMonths(season("2025-12-01", "2026-12-14"))
	mas := models.MonthlyAttendanceStats{"2025-12": 70, "2026-12": 90}
	ms := models.MonthStats{"2025-12": 4, "2026-12": 1}
	cells, insight := buildAttendanceHeatmap(months, mas, ms)
	if len(cells) != 13 {
		t.Fatalf("Kacheln = %d, want 13", len(cells))
	}
	if c := cells[12]; c.Label != "Dez ’26" || c.Rate != 90 || c.Count != 1 {
		t.Errorf("Dezember 2026 = %+v", c)
	}
	if insight.BestMonth != "Dez ’26" || insight.WorstMonth != "Dez ’25" {
		t.Errorf("insight = %+v", insight)
	}
}

// Alle mit Strafen stehen auf der Slide, nicht nur drei; Gleichstand teilt
// den Platz, ab Platz 4 steht die Zahl statt einer Medaille.
func TestStrafenListetAlleZahler(t *testing.T) {
	stats := models.StrafenStats{TotalCount: 5, TotalSum: 160, UserTotals: []models.StrafenUserTotal{
		{UserName: "Anna", Total: 80}, {UserName: "Ben", Total: 30}, {UserName: "Carl", Total: 25},
		{UserName: "Dora", Total: 25}, {UserName: "Emil", Total: 0},
	}}
	view := buildStrafen(stats, nil)
	if len(view.TopPayers) != 4 {
		t.Fatalf("Zahler = %d, want 4 (ohne Emil mit 0 €)", len(view.TopPayers))
	}
	want := []struct {
		platz    string
		medaille bool
	}{{"🥇", true}, {"🥈", true}, {"🥉", true}, {"🥉", true}}
	for i, w := range want {
		if p := view.TopPayers[i]; p.RankDisplay != w.platz || p.Medaille != w.medaille {
			t.Errorf("%s: %q/%v, want %q/%v", p.Name, p.RankDisplay, p.Medaille, w.platz, w.medaille)
		}
	}
	stats.UserTotals = append(stats.UserTotals[:4], models.StrafenUserTotal{UserName: "Emil", Total: 10})
	if p := buildStrafen(stats, nil).TopPayers[4]; p.RankDisplay != "5" || p.Medaille {
		t.Errorf("Platz 5 = %q/%v", p.RankDisplay, p.Medaille)
	}
}
