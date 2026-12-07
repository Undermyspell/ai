package viewbuilder

import (
	"strings"
	"testing"
	"time"

	"github.com/michael/stammtisch-wrapped/pkg/models"
)

func do(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// sechs Donnerstage ab 04.12.2025; attendees = Anwesende des Tages.
func insightThursdays(attendees ...int) []models.ThursdayStat {
	out := make([]models.ThursdayStat, len(attendees))
	for i, a := range attendees {
		out[i] = models.ThursdayStat{Date: do("2025-12-04").AddDate(0, 0, 7*i), Attendees: a, Total: 3}
	}
	return out
}

func absage(name string, i int) models.Cancellation {
	return models.Cancellation{UserName: name, Date: do("2025-12-04").AddDate(0, 0, 7*i)}
}

// Die Nachzahlung zählt nur den Überhang: 23 da, 25 weg → 4 €.
func TestKassensturzStrafenPlusNachzahlung(t *testing.T) {
	users := []models.UserStats{
		{User: models.User{Name: "Anna"}, AttendanceCount: 40, CancellationCount: 3},
		{User: models.User{Name: "Börni"}, AttendanceCount: 23, CancellationCount: 25},
		{User: models.User{Name: "Chris"}, AttendanceCount: 10, CancellationCount: 30},
	}
	strafen := models.StrafenStats{TotalSum: 55, UserTotals: []models.StrafenUserTotal{{UserName: "Chris", Total: 30}, {UserName: "Anna", Total: 25}}}
	kv := buildKassensturz(strafen, users)
	if kv.Nachzahlung != 4+40 || kv.Gesamt != 55+44 || kv.Mass != 99/euroPerMass {
		t.Fatalf("Kassensturz = %+v", kv)
	}
	if len(kv.Top) != 3 || kv.Top[0].Name != "Chris" || kv.Top[0].Gesamt != 70 || kv.Top[0].StrafenW+kv.Top[0].NachW != 100 {
		t.Fatalf("Top = %+v", kv.Top)
	}
	if kv.Top[2].Name != "Börni" || kv.Top[2].Nachzahlung != 4 {
		t.Errorf("Börni: %+v", kv.Top[2])
	}
}

// Kommt Anna, sitzen im Schnitt mehr andere am Tisch.
func TestZugkraft(t *testing.T) {
	users := []models.UserStats{{User: models.User{Name: "Anna"}}, {User: models.User{Name: "Börni"}}, {User: models.User{Name: "Chris"}}}
	// Anna fehlt an 3 Tagen (dort kommt sonst nur einer), ist an 3 Tagen da (dort kommen alle).
	canc := []models.Cancellation{absage("Anna", 3), absage("Anna", 4), absage("Anna", 5), absage("Börni", 3), absage("Börni", 4), absage("Börni", 5)}
	th := insightThursdays(3, 3, 3, 1, 1, 1)
	zv := buildZugkraft(buildPresence(canc, users, th), th)
	if len(zv.Rows) != 2 { // Chris war nie weg → kein Vergleich
		t.Fatalf("Rows = %+v", zv.Rows)
	}
	if zv.Rows[0].Delta != "+1,0" || zv.Rows[0].Mit != "2,0" || zv.Rows[0].Ohne != "1,0" || !zv.Rows[0].Positiv {
		t.Errorf("Anna = %+v", zv.Rows[0])
	}
	if !strings.HasPrefix(zv.Headline, "Kommt ") || !strings.HasSuffix(zv.Headline, "kommen 1,0 mehr.") {
		t.Errorf("Headline = %q", zv.Headline)
	}
}

// Paare zählen nur ab dem späteren Eintritt der beiden.
func TestUnzertrennliche(t *testing.T) {
	users := []models.UserStats{
		{User: models.User{Name: "Anna"}},
		{User: models.User{Name: "Börni"}},
		{User: models.User{Name: "Chris"}, Since: do("2025-12-25")}, // ab dem 4. Donnerstag
	}
	canc := []models.Cancellation{absage("Börni", 0)}
	th := insightThursdays(3, 3, 3, 3, 3, 3)
	duos := buildUnzertrennliche(buildPresence(canc, users, th))
	if len(duos) != 3 || duos[0].A != "Anna" || duos[0].B != "Börni" || duos[0].Zusammen != 5 || duos[0].Quote != 83 {
		t.Fatalf("Duos = %+v", duos)
	}
	for _, d := range duos[1:] {
		if d.Zusammen != 3 || d.Quote != 100 {
			t.Errorf("mit Chris: %+v", d)
		}
	}
}

func TestTimelineLage(t *testing.T) {
	th := insightThursdays(3, 3, 3, 3, 3)
	users := []models.UserStats{
		{User: models.User{Name: "Anna"}, MaxAttendanceStreak: 5, MaxAttendanceStreakStart: th[0].Date, MaxAttendanceStreakEnd: th[4].Date},
		{User: models.User{Name: "Börni"}, MaxAttendanceStreak: 2, MaxAttendanceStreakStart: th[0].Date, MaxAttendanceStreakEnd: th[1].Date,
			MaxCancellationStreak: 2, MaxCancellationStreakStart: th[3].Date, MaxCancellationStreakEnd: th[4].Date},
	}
	tv := buildTimeline(users, th)
	if len(tv.Rows) != 2 || tv.Rows[0].Name != "Anna" || tv.Rows[0].Da.Left != 0 || tv.Rows[0].Da.Width != 100 {
		t.Fatalf("Rows = %+v", tv.Rows)
	}
	if w := tv.Rows[1].Weg; w.Left != 75 || w.Width != 25 || w.Range == "" {
		t.Errorf("Börni Pause = %+v", w)
	}
	if len(tv.Months) != 2 || tv.Months[0].Label != "Dez" || tv.Months[1].Label != "Jan" {
		t.Errorf("Monate = %+v", tv.Months)
	}
}
