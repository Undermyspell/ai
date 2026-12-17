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

// Doch dabei! zählt nur, wenn man an dem Tag wirklich da war; Frühaufsteher
// braucht drei Absagen vor 8 Uhr an gezählten Donnerstagen.
func TestChangedMindAndEarlyBird(t *testing.T) {
	all := thursdays(season2026)
	at := func(d time.Time, h int) time.Time { return d.Add(time.Duration(h) * time.Hour) }
	res := EvaluateYear(Year{
		Season: season2026, AsOf: day("2026-12-31"), Thursdays: all,
		Members: []Member{
			{ID: "a", Start: season2026.Start, ChangedMind: []time.Time{all[5]}},
			{ID: "b", Start: season2026.Start, Absences: []time.Time{all[5], all[6], all[7], all[8]}, ChangedMind: []time.Time{all[5]},
				AbsenceTimes: []time.Time{at(all[5], 6), at(all[6], 7), at(all[7], 18), at(all[8], 5)}},
		},
	})
	a, b := byID(res["a"]), byID(res["b"])
	if !a["dochDabei"].Earned || !a["dochDabei"].EarnedOn.Equal(all[5]) {
		t.Errorf("a: Doch dabei! fehlt: %+v", a["dochDabei"])
	}
	if b["dochDabei"].Earned {
		t.Error("b hat Doch dabei!, obwohl er am Ende doch nicht da war")
	}
	if !b["fruehaufsteher"].Earned || !b["fruehaufsteher"].EarnedOn.Equal(all[8]) {
		t.Errorf("b: Frühaufsteher (6, 7, 5 Uhr) fehlt: %+v", b["fruehaufsteher"])
	}
	if a["fruehaufsteher"].Earned {
		t.Error("a hat Frühaufsteher ohne Absage")
	}
}
