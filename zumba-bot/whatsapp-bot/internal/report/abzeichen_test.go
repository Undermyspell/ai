package report

import (
	"strings"
	"testing"
	"time"

	"github.com/michael/zumba-shared/achievements"

	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

func unlock(member, id string) achievements.Unlock {
	d, ok := achievements.ByID(id)
	if !ok {
		panic(id)
	}
	return achievements.Unlock{MemberID: member, Def: d}
}

// Jedes Design zeigt den Block „Neu freigeschaltet“ mit Aufnäher und die
// Mini-Aufnäher hinter dem Namen – und ohne Neues nichts davon.
func TestCardStylesShowUnlocks(t *testing.T) {
	rows := []store.Stat{
		{UserID: "a", Name: "Anna", Attendance: 26, Away: 5, Percent: 83.9, Streak: 9},
		{UserID: "b", Name: "Börni", Attendance: 10, Away: 21, Percent: 32.3, Streak: -4},
	}
	asOf := time.Date(2026, 8, 6, 0, 0, 0, 0, time.UTC)
	neu := []achievements.Unlock{unlock("a", "denkmal"), unlock("b", "strichliste")}
	for _, s := range CardStyles() {
		html, err := BuildCardHTMLByStyle(s.ID, rows, nil, asOf, "2026", true, nil, neu)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		low := strings.ToLower(html)
		for _, want := range []string{"neu freigeschaltet", `class="abz-row leg"`, "denkmal", `class="abz-mini"`, `id="bc-z-a-denkmal"`, `id="bc-m-b-strichliste"`} {
			if !strings.Contains(low, strings.ToLower(want)) {
				t.Errorf("%s: %q fehlt", s.ID, want)
			}
		}
		plain, err := BuildCardHTMLByStyle(s.ID, rows, nil, asOf, "2026", true, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(plain), "neu freigeschaltet") || strings.Contains(plain, `class="abz-mini"`) {
			t.Errorf("%s: Block oder Marker ohne neue Abzeichen", s.ID)
		}
	}
}

func TestAbzeichenBlockText(t *testing.T) {
	names := map[string]string{"a": "Anna", "b": "Börni"}
	got := AbzeichenBlock([]achievements.Unlock{unlock("a", "denkmal"), unlock("b", "strichliste")}, names)
	for _, want := range []string{"NEU FREIGESCHALTET", "🏆 Anna – *Denkmal* (Legendär ★★★★)", "• Börni – *Strichliste* (Bronze ★)"} {
		if !strings.Contains(got, want) {
			t.Errorf("Text ohne %q:\n%s", want, got)
		}
	}
	if AbzeichenBlock(nil, names) != "" {
		t.Error("leerer Block ohne Neues erwartet")
	}
}

// Viele Neue (Jahresstart): eine Zeile je Mitglied, nicht je Abzeichen.
func TestCardNeuGroupsWhenMany(t *testing.T) {
	var neu []achievements.Unlock
	for _, id := range []string{"ozapft", "strichliste", "viererbande", "vollmond", "stammplatz"} {
		neu = append(neu, unlock("a", id), unlock("b", id))
	}
	rows, marks := cardNeu(neu, map[string]string{"a": "Anna", "b": "Börni"})
	if len(rows) != 2 || !strings.Contains(rows[0].Bedingung, "5 neue Abzeichen") {
		t.Errorf("rows = %+v", rows)
	}
	if !strings.Contains(string(marks["Anna"]), "+2") {
		t.Errorf("Mini-Marker ohne +2: %s", marks["Anna"])
	}
}
