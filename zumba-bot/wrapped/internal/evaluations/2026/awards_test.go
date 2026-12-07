package eval2026

import (
	"testing"
	"time"

	"github.com/michael/stammtisch-wrapped/pkg/models"
)

// testThursdays liefert n aufeinanderfolgende Donnerstage ab dem 04.12.2025.
func testThursdays(n int) []time.Time {
	start := time.Date(2025, 12, 4, 0, 0, 0, 0, time.UTC)
	out := make([]time.Time, n)
	for i := range out {
		out[i] = start.AddDate(0, 0, 7*i)
	}
	return out
}

// absentOn baut Absagen an den angegebenen Donnerstag-Indizes.
func absentOn(ths []time.Time, category string, idx ...int) []models.Cancellation {
	out := make([]models.Cancellation, len(idx))
	for i, k := range idx {
		out[i] = models.Cancellation{Date: ths[k], Category: category}
	}
	return out
}

func awardByID(awards []models.Award, id string) *models.Award {
	for i := range awards {
		if awards[i].ID == id {
			return &awards[i]
		}
	}
	return nil
}

func winnerNames(a *models.Award) []string {
	if a == nil {
		return nil
	}
	names := make([]string, len(a.Winners))
	for i, w := range a.Winners {
		names[i] = w.Name
	}
	return names
}

func TestCalculateAwards(t *testing.T) {
	ths := testThursdays(16)
	since := ths[0]
	user := func(id int, name string, rank int) models.UserStats {
		return models.UserStats{User: models.User{ID: id, Name: name}, Rank: rank, Since: since}
	}

	// Anna & Ben: nie gefehlt, gleichauf auf Platz 1.
	anna, ben := user(1, "Anna", 1), user(2, "Ben", 1)
	anna.AttendanceRate, ben.AttendanceRate = 100, 100
	anna.MaxAttendanceStreak, ben.MaxAttendanceStreak = 16, 16

	// Chris: 6 Donnerstage am Stück weg (Index 2–7), danach wieder da.
	chris := user(3, "Chris", 4)
	chris.Cancellations = absentOn(ths, "arbeit", 2, 3, 4, 5, 6, 7)
	chris.MaxCancellationStreak, chris.MaxCancellationStreakEnd = 6, ths[7]

	// Dora: 4 am Stück weg (Index 1–4) und zurück → Comeback, weil Chris Phantom ist.
	dora := user(4, "Dora", 3)
	dora.Cancellations = absentOn(ths, "kreativ", 1, 2, 3, 4)
	dora.MaxCancellationStreak, dora.MaxCancellationStreakEnd = 4, ths[4]

	// Emil: erste Hälfte voll da, zweite Hälfte halb → Absturz; vier
	// einzelne Absagen → Der Unberechenbare.
	emil := user(5, "Emil", 5)
	emil.Cancellations = absentOn(ths, "freizeit", 8, 10, 12, 14)
	emil.MaxCancellationStreak, emil.MaxCancellationStreakEnd = 1, ths[14]

	// Fritz: steigt erst im zweiten Halbjahr ein und fehlt dort oft – ohne
	// gezählte Donnerstage im ersten Halbjahr kein Absturz.
	fritz := user(6, "Fritz", 6)
	fritz.Since = ths[9]
	fritz.Cancellations = absentOn(ths, "arbeit", 10, 11)

	users := []models.UserStats{anna, ben, dora, chris, emil, fritz}
	strafen := models.StrafenStats{UserTotals: []models.StrafenUserTotal{
		{UserName: "Chris", Total: 30}, {UserName: "Emil", Total: 30}, {UserName: "Dora", Total: 25},
	}}

	awards := CalculateAwards(users, ths, strafen)

	cases := []struct {
		id    string
		want  []string
		value int
		shame bool
	}{
		{"koenig", []string{"Anna", "Ben"}, 100, false},
		{"streak", []string{"Anna", "Ben"}, 16, false},
		{"comeback", []string{"Dora"}, 4, false},
		{"phantom", []string{"Chris"}, 6, true},
		{"strafen", []string{"Chris", "Emil"}, 30, true},
		{"absturz", []string{"Emil"}, 50, true},
		{"wackel", []string{"Emil"}, 4, true},
	}
	for _, c := range cases {
		a := awardByID(awards, c.id)
		if a == nil {
			t.Errorf("%s: nicht vergeben", c.id)
			continue
		}
		if got := winnerNames(a); !equalStrings(got, c.want) {
			t.Errorf("%s: Gewinner %v, erwartet %v", c.id, got, c.want)
		}
		if a.Value != c.value {
			t.Errorf("%s: Wert %d, erwartet %d", c.id, a.Value, c.value)
		}
		if a.Shame != c.shame {
			t.Errorf("%s: Shame %v, erwartet %v", c.id, a.Shame, c.shame)
		}
	}
	// Kreativster Absager und Absage-Weltmeister gibt es nicht mehr.
	for _, id := range []string{"kreativ", "absagen"} {
		if a := awardByID(awards, id); a != nil {
			t.Errorf("%s: abgeschafft, vergeben an %v", id, winnerNames(a))
		}
	}
}

func TestCalculateAwardsFallbacks(t *testing.T) {
	ths := testThursdays(16)
	since := ths[0]
	a := models.UserStats{User: models.User{ID: 1, Name: "Anna"}, Rank: 1, Since: since}
	b := models.UserStats{User: models.User{ID: 2, Name: "Ben"}, Rank: 2, Since: since,
		CancellationCount: 2, Cancellations: absentOn(ths, "arbeit", 7, 8)}
	b.MaxCancellationStreak, b.MaxCancellationStreakEnd = 2, ths[8]

	awards := CalculateAwards([]models.UserStats{a, b}, ths, models.StrafenStats{})

	// Unter den Schwellen gibt es keine Gewinner statt Zufallssieger.
	for _, id := range []string{"phantom", "comeback", "strafen", "wackel", "rising", "absturz"} {
		if a := awardByID(awards, id); a != nil {
			t.Errorf("%s: unerwartet vergeben an %v", id, winnerNames(a))
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 20 Donnerstage ab 04.12.2025: Dez 4, Jan 5, Feb 4, Mär 4, Apr 3.
// Ben fehlt nur im Dezember → 4 perfekte Monate. Anna fehlt einmal im
// Januar und einmal im März → 3, aber den besten Winter (12 von 13).
// Chris steigt am 12.02. ein: Februar zählt mit 3 Donnerstagen, für den
// Winter reicht es nicht.
func TestPerfektionistUndWintersoldat(t *testing.T) {
	ths := testThursdays(20)
	anna := models.UserStats{User: models.User{ID: 1, Name: "Anna"}, Rank: 1, Since: ths[0], Cancellations: absentOn(ths, "arbeit", 4, 13)}
	ben := models.UserStats{User: models.User{ID: 2, Name: "Ben"}, Rank: 2, Since: ths[0], Cancellations: absentOn(ths, "arbeit", 0, 1, 2)}
	chris := models.UserStats{User: models.User{ID: 3, Name: "Chris"}, Rank: 3, Since: ths[10]}

	perfekt := perfekteMonate([]models.UserStats{anna, ben, chris}, ths)
	if perfekt[1] != 3 || perfekt[2] != 4 || perfekt[3] != 3 {
		t.Errorf("perfekte Monate = %v, want Anna 3, Ben 4, Chris 3", perfekt)
	}
	winter := winterQuoten([]models.UserStats{anna, ben, chris}, ths)
	if winter[1] != 92 || winter[2] != 77 {
		t.Errorf("Winter-Quoten = %v, want Anna 92, Ben 77", winter)
	}
	if _, ok := winter[3]; ok {
		t.Errorf("Chris hat nur 3 Winter-Donnerstage, darf keine Quote haben")
	}

	awards := CalculateAwards([]models.UserStats{anna, ben, chris}, ths, models.StrafenStats{})
	if got := winnerNames(awardByID(awards, "perfekt")); !equalStrings(got, []string{"Ben"}) {
		t.Errorf("perfekt: Gewinner %v, erwartet [Ben]", got)
	}
	if got := winnerNames(awardByID(awards, "winter")); !equalStrings(got, []string{"Anna"}) {
		t.Errorf("winter: Gewinner %v, erwartet [Anna]", got)
	}
}

// 10 Donnerstage, drei Mitglieder. An Tag 1 und 2 fehlt nur Ben, an Tag 3
// fehlen Ben und Chris (zählt nicht). Chris fehlt in den letzten 8 fünfmal.
// Dora steigt erst an Tag 5 ein: für den Endspurt nicht im Rennen, an Tag
// 5 aber mitgezählt.
func TestSpielverderberUndEndspurt(t *testing.T) {
	ths := testThursdays(10)
	anna := models.UserStats{User: models.User{ID: 1, Name: "Anna"}, Rank: 1, Since: ths[0]}
	ben := models.UserStats{User: models.User{ID: 2, Name: "Ben"}, Rank: 2, Since: ths[0], Cancellations: absentOn(ths, "arbeit", 1, 2, 3)}
	chris := models.UserStats{User: models.User{ID: 3, Name: "Chris"}, Rank: 3, Since: ths[0], Cancellations: absentOn(ths, "arbeit", 3, 4, 6, 8, 9)}
	dora := models.UserStats{User: models.User{ID: 4, Name: "Dora"}, Rank: 4, Since: ths[5], Cancellations: absentOn(ths, "arbeit", 5, 7)}
	users := []models.UserStats{anna, ben, chris, dora}

	luecke := einzigeLuecke(users, ths)
	// Ben: Tag 1, 2; Chris: Tag 4 (Dora noch nicht dabei); Dora: Tag 7.
	// Tag 5: nur Dora fehlt → Dora; Tag 6, 8, 9: nur Chris fehlt.
	if luecke[2] != 2 || luecke[3] != 4 || luecke[4] != 2 {
		t.Errorf("einzige Lücke = %v, want Ben 2, Chris 4, Dora 2", luecke)
	}
	endspurt := endspurtFehltage(users, ths)
	if endspurt[3] != 5 || endspurt[2] != 2 {
		t.Errorf("Endspurt = %v, want Chris 5, Ben 2", endspurt)
	}
	if _, ok := endspurt[4]; ok {
		t.Errorf("Dora ist erst seit Tag 5 dabei und darf im Endspurt nicht mitlaufen")
	}

	awards := CalculateAwards(users, ths, models.StrafenStats{})
	if got := winnerNames(awardByID(awards, "spielverderber")); !equalStrings(got, []string{"Chris"}) {
		t.Errorf("spielverderber: Gewinner %v, erwartet [Chris]", got)
	}
	if got := winnerNames(awardByID(awards, "endspurt")); !equalStrings(got, []string{"Chris"}) {
		t.Errorf("endspurt: Gewinner %v, erwartet [Chris]", got)
	}
}

// 12 Donnerstage, fünf Mitglieder. Die beiden leersten Abende (Tag 10, 11:
// drei fehlen) fallen aus den 10 vollsten raus. Emil fehlt an Tag 0, 1, 2
// (volle Abende) → 3 verpasst; Anna nur an den leeren Tagen → 0.
func TestFomoKandidat(t *testing.T) {
	ths := testThursdays(12)
	mk := func(id int, name string, weg ...int) models.UserStats {
		return models.UserStats{User: models.User{ID: id, Name: name}, Rank: id, Since: ths[0], Cancellations: absentOn(ths, "arbeit", weg...)}
	}
	users := []models.UserStats{
		mk(1, "Anna", 10, 11), mk(2, "Ben", 10, 11), mk(3, "Chris", 10, 11),
		mk(4, "Dora"), mk(5, "Emil", 0, 1, 2),
	}
	fomo := fomoFehltage(users, ths)
	if fomo[5] != 3 || fomo[1] != 0 {
		t.Errorf("FOMO = %v, want Emil 3, Anna 0", fomo)
	}
	awards := CalculateAwards(users, ths, models.StrafenStats{})
	if got := winnerNames(awardByID(awards, "fomo")); !equalStrings(got, []string{"Emil"}) {
		t.Errorf("fomo: Gewinner %v, erwartet [Emil]", got)
	}
}
