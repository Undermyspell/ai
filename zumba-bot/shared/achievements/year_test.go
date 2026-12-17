package achievements

import (
	"testing"
	"time"
)

// Drei Mitglieder ein ganzes Jahr: a immer da (Vorjahr Platz 1, schon 60
// Donnerstage), b im Wechsel da und weg, c fast nie da.
func TestEvaluateYearGroupAndHistory(t *testing.T) {
	excl := []string{"2025-12-25", "2026-01-01", "2026-04-02", "2026-05-14"}
	all := thursdays(season2026, excl...)
	var exDays []time.Time
	for _, e := range excl {
		exDays = append(exDays, day(e))
	}
	var bAway, cAway []time.Time
	for i, d := range all {
		if i%2 == 0 {
			bAway = append(bAway, d)
		}
		if i < len(all)-1 {
			cAway = append(cAway, d)
		}
	}
	res := EvaluateYear(Year{
		Season: season2026, AsOf: day("2026-12-31"), Thursdays: all, Excluded: exDays,
		Members: []Member{
			{ID: "a", Start: season2026.Start, Rank: 1, Prev: &Standing{Rank: 1, Quote: 90, Thursdays: 50}, EarlierPresent: 60},
			{ID: "b", Start: season2026.Start, Absences: bAway, Rank: 2},
			{ID: "c", Start: season2026.Start, Absences: cAway, Rank: 3, Prev: &Standing{Rank: 9, Quote: 20, Thursdays: 50}},
		},
	})
	a, b, c := byID(res["a"]), byID(res["b"]), byID(res["c"])

	for _, id := range []string{"eisbaer", "fruehling", "herbst", "vierGewinnt", "pause", "retter", "mohikaner", "tabellenfuehrer", "titelverteidiger", "urgestein", "hundertschaft"} {
		if !a[id].Earned {
			t.Errorf("a: %s fehlt (%s)", id, a[id].Progress)
		}
	}
	// 40. Anwesenheit dieses Jahres = 100. insgesamt.
	if got := a["hundertschaft"].EarnedOn; !got.Equal(all[39]) {
		t.Errorf("Hundertschaft am %s, erwartet %s", iso(got), iso(all[39]))
	}
	if !b["pendler"].Earned || a["pendler"].Earned {
		t.Errorf("Pendler: b=%v a=%v", b["pendler"].Earned, a["pendler"].Earned)
	}
	for _, id := range []string{"mohikaner", "tabellenfuehrer", "titelverteidiger", "eisbaer"} {
		if b[id].Earned {
			t.Errorf("b hat %s", id)
		}
	}
	if c["titelverteidiger"].Earned || c["urgestein"].Earned {
		t.Error("c: Vorjahr Platz 9 / 20 % reicht nicht")
	}
}

// Ein Tag, an dem niemand kam, ist nicht der „schwächste Donnerstag“.
func TestWeakestIgnoresEmptyDays(t *testing.T) {
	all := thursdays(season2026)
	empty := all[3]
	res := EvaluateYear(Year{
		Season: season2026, AsOf: day("2026-12-31"), Thursdays: all,
		Members: []Member{
			{ID: "a", Start: season2026.Start, Absences: []time.Time{empty}},
			{ID: "b", Start: season2026.Start, Absences: []time.Time{empty, all[5]}},
		},
	})
	if !byID(res["a"])["mohikaner"].Earned || byID(res["b"])["mohikaner"].Earned {
		t.Error("schwächster Donnerstag sollte all[5] sein (nur a da)")
	}
}
