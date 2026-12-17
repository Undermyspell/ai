package achievements

import "testing"

func TestNewSince(t *testing.T) {
	all := thursdays(season2026)
	y := Year{Season: season2026, AsOf: all[3], Thursdays: all,
		Members: []Member{{ID: "a", Start: season2026.Start}, {ID: "b", Start: season2026.Start, Absences: all[:4]}}}
	got := NewSince(y, all[2])
	// a: 4. Donnerstag in Folge → Viererbande; der erste Donnerstag (O’zapft
	// is) war schon vorher erreicht und taucht nicht wieder auf.
	if len(got) != 1 || got[0].MemberID != "a" || got[0].ID != "viererbande" {
		t.Fatalf("NewSince = %+v, erwartet nur a/viererbande", got)
	}
	// Erste Woche des Jahres: Stichtag davor liegt vor dem Jahr.
	first := NewSince(Year{Season: season2026, AsOf: all[0], Thursdays: all, Members: y.Members}, all[0].AddDate(0, 0, -7))
	if len(first) != 1 || first[0].ID != "ozapft" {
		t.Fatalf("erste Woche = %+v, erwartet O’zapft is für a", first)
	}
	// Vollmond: am 25.12. läuft der Dezember noch, am 8.1. ist er vorbei.
	jan := NewSince(Year{Season: season2026, AsOf: day("2026-01-08"), Thursdays: all, Members: y.Members[:1]}, day("2025-12-25"))
	found := false
	for _, u := range jan {
		found = found || u.ID == "vollmond"
	}
	if !found {
		t.Errorf("Vollmond nicht in der Woche nach Monatsende: %+v", jan)
	}
}
