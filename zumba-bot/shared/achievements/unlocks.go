package achievements

import (
	"sort"
	"time"
)

// Unlock ist ein Abzeichen, das ein Mitglied neu erreicht hat.
type Unlock struct {
	MemberID string
	Def
}

// NewSince liefert die Abzeichen, die zum Stichtag y.AsOf erreicht sind, zum
// Stichtag since aber noch nicht – für den Wochenreport „Neu freigeschaltet“
// (since = Donnerstag davor). Zustandslos: kein Speichern, im Dry-Run
// identisch. Volle Monate tauchen damit in der Woche nach Monatsende auf,
// Jahresend-Abzeichen erst am Jahresende. Sortiert: seltenste Stufe zuerst,
// dann nach Mitglied in der Reihenfolge von y.Members.
func NewSince(y Year, since time.Time) []Unlock {
	now := EvaluateYear(y)
	y.AsOf = since
	before := EvaluateYear(y)
	order := map[string]int{}
	for i, m := range y.Members {
		order[m.ID] = i
	}
	var out []Unlock
	for _, m := range y.Members {
		had := map[string]bool{}
		for _, r := range before[m.ID] {
			had[r.ID] = r.Earned
		}
		for _, r := range now[m.ID] {
			if r.Earned && !had[r.ID] {
				out = append(out, Unlock{MemberID: m.ID, Def: r.Def})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier > out[j].Tier
		}
		return order[out[i].MemberID] < order[out[j].MemberID]
	})
	return out
}
