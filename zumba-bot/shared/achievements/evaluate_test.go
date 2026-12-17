package achievements

import (
	"testing"
	"time"

	"github.com/michael/zumba-shared/domain"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// season2026 läuft wie das echte Jahr von Weihnachtsfeier zu Weihnachtsfeier.
var season2026 = domain.Season{Label: "2026", Start: day("2025-12-01"), End: day("2026-12-14")}

// thursdays liefert alle Donnerstage des Jahres außer den gesperrten.
func thursdays(s domain.Season, excluded ...string) []time.Time {
	ex := map[string]bool{}
	for _, e := range excluded {
		ex[e] = true
	}
	var out []time.Time
	for d := s.Start; !d.After(s.End); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Thursday && !ex[iso(d)] {
			out = append(out, d)
		}
	}
	return out
}

func byID(rs []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range rs {
		m[r.ID] = r
	}
	return m
}

func TestCatalogIsComplete(t *testing.T) {
	if len(Catalog) != 41 {
		t.Fatalf("Katalog hat %d Abzeichen, erwartet 41", len(Catalog))
	}
	seen := map[string]bool{}
	for _, d := range Catalog {
		if seen[d.ID] {
			t.Errorf("doppelte ID %q", d.ID)
		}
		seen[d.ID] = true
	}
	// Jedes Abzeichen muss eine Regel haben – sonst bliebe es still leer.
	rs := Evaluate(Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: thursdays(season2026), Start: season2026.Start, Rank: 1})
	for _, r := range rs {
		if r.Target == 0 {
			t.Errorf("%s: keine Regel (Target 0)", r.ID)
		}
	}
}

// Ohne Gruppe, Sperrtage und Vorjahr: alles, was nur vom Mitglied selbst
// abhängt, ist bei 100 % vergeben.
func TestPerfectYearEarnsEverythingButComeback(t *testing.T) {
	in := Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: thursdays(season2026, "2025-12-25", "2026-01-01"), Start: season2026.Start, Rank: 1}
	needsMore := map[string]bool{"totgeglaubte": true, "zweiteLuft": true, "pendler": true, "pause": true, "retter": true,
		"mohikaner": true, "tabellenfuehrer": true, "titelverteidiger": true, "urgestein": true, "hundertschaft": true,
		"dochDabei": true, "fruehaufsteher": true}
	for _, r := range Evaluate(in) {
		want := !needsMore[r.ID]
		if r.Earned != want {
			t.Errorf("%s: Earned=%v, erwartet %v (%s)", r.ID, r.Earned, want, r.Progress)
		}
	}
}

func TestYearEndOnlyAtYearEnd(t *testing.T) {
	in := Input{Season: season2026, AsOf: day("2026-06-30"), Thursdays: thursdays(season2026), Start: season2026.Start, Rank: 1}
	rs := byID(Evaluate(in))
	for _, id := range []string{"schaumkrone", "weste", "stockerl", "nieImKeller"} {
		r := rs[id]
		if r.Earned || !r.OnTrack {
			t.Errorf("%s: mitten im Jahr Earned=%v OnTrack=%v, erwartet nur auf Kurs", id, r.Earned, r.OnTrack)
		}
	}
	// Sofort-Abzeichen gelten schon.
	if !rs["denkmal"].Earned || !rs["strichliste"].Earned {
		t.Errorf("Serie/Zählung mitten im Jahr nicht vergeben")
	}
	// Letzter Donnerstag liegt noch vorn.
	if rs["letzteRunde"].Earned {
		t.Errorf("Letzte Runde vor Jahresende vergeben")
	}
}

func TestCountStreakAndComeback(t *testing.T) {
	all := thursdays(season2026)
	// 6 Absagen ab dem 10. Donnerstag, danach wieder da.
	var abs []time.Time
	for i := 9; i < 15; i++ {
		abs = append(abs, all[i])
	}
	in := Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: all, Start: season2026.Start, Absences: abs, Rank: 5}
	rs := byID(Evaluate(in))

	if r := rs["totgeglaubte"]; !r.Earned || !r.EarnedOn.Equal(all[15]) {
		t.Errorf("Comeback: %+v, erwartet zurück am %s", r, iso(all[15]))
	}
	// Strichliste: 20. Anwesenheit = Donnerstag-Index 25 (6 Absagen davor).
	if r := rs["strichliste"]; !r.EarnedOn.Equal(all[25]) {
		t.Errorf("Strichliste am %s, erwartet %s", iso(r.EarnedOn), iso(all[25]))
	}
	if rs["stockerl"].Earned {
		t.Errorf("Platz 5 hat Stockerl bekommen")
	}
	// Sperrtage unterbrechen keine Serie: der 9er-Block vorn + nichts.
	if r := rs["stammplatz"]; !r.Earned {
		t.Errorf("Stammplatz fehlt: %s", r.Progress)
	}
}

func TestLateJoinerQuoteNeedsTwentyThursdays(t *testing.T) {
	in := Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: thursdays(season2026), Start: day("2026-10-01"), Rank: 9}
	rs := byID(Evaluate(in))
	if rs["schaumkrone"].Earned {
		t.Errorf("Spät-Einsteiger mit 100 %% auf wenigen Donnerstagen hat Schaumkrone")
	}
	if rs["ozapft"].Earned {
		t.Errorf("O’zapft is ohne am ersten Donnerstag dabei zu sein")
	}
}

func TestFullMonthsNeedFinishedMonth(t *testing.T) {
	in := Input{Season: season2026, AsOf: day("2026-01-10"), Thursdays: thursdays(season2026), Start: season2026.Start}
	rs := byID(Evaluate(in))
	// Dezember 2025 ist vorbei und lückenlos, Januar läuft noch.
	if r := rs["vollmond"]; !r.Earned || r.EarnedOn.Month() != time.December {
		t.Errorf("Vollmond: %+v", r)
	}
	if r := rs["mondsuechtig"]; r.Current != 1 {
		t.Errorf("Mondsüchtig zählt laufenden Monat mit: %d", r.Current)
	}
}

func TestSummer(t *testing.T) {
	all := thursdays(season2026)
	var abs []time.Time
	for _, d := range all {
		if d.Month() == time.July && d.Day() < 10 {
			abs = append(abs, d) // ein Juli-Donnerstag fehlt
		}
	}
	rs := byID(Evaluate(Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: all, Start: season2026.Start, Absences: abs}))
	if !rs["biergarten"].Earned {
		t.Errorf("Biergartenwetter fehlt: %s", rs["biergarten"].Progress)
	}
	if rs["sommermaerchen"].Earned {
		t.Errorf("Sommermärchen trotz Absage")
	}
}

func TestPenaltyBreaksWhiteVest(t *testing.T) {
	rs := byID(Evaluate(Input{Season: season2026, AsOf: day("2026-12-31"), Thursdays: thursdays(season2026), Start: season2026.Start, Penalties: 1}))
	if rs["weste"].Earned {
		t.Errorf("Weiße Weste trotz Strafe")
	}
}
