package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"hash/fnv"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/michael/zumba-shared/beitrag"
	"github.com/michael/zumba-shared/cards"
	"github.com/michael/zumba-shared/penalty"
	"github.com/michael/zumba-shared/serien"
	"github.com/michael/zumba-whatsapp-bot/internal/store"
)

// yearly.go baut den Jahresbericht: am letzten Donnerstag des Stammtischjahres
// kommt er statt des Wochenreports – als Bild-Karte in einem der festlichen
// Jahres-Designs (Katalog shared/cards, YearlyCatalog) oder als Text. Er zeigt
// die Abschlusstabelle mit allen Infos je Mitglied, die Nachzahlung des
// Stammtisch-Beitrags (shared/beitrag: 2 € je Absage über den Anwesenheiten,
// also (gefehlt − da) × 2 €) und die Strafen.

//go:embed jahr-feuerwerk.tmpl
var jahrFeuerwerkSrc string

//go:embed jahr-raketen.tmpl
var jahrRaketenSrc string

//go:embed jahr-gala.tmpl
var jahrGalaSrc string

//go:embed jahr-gala-bordeaux.tmpl
var jahrGalaBordeauxSrc string

//go:embed jahr-konfetti.tmpl
var jahrKonfettiSrc string

//go:embed jahr-geschaeftsbericht.tmpl
var jahrGeschaeftsberichtSrc string

// YearlyCardStyles listet die Designs des Jahresberichts in Katalog-Reihenfolge
// (IDs und Labels wie shared/cards.YearlyCatalog).
func YearlyCardStyles() []CardStyle {
	return []CardStyle{
		{ID: "feuerwerk", Label: "Feuerwerk", tmpl: parseCard("feuerwerk", jahrFeuerwerkSrc), fonts: withAnton},
		{ID: "raketen", Label: "Raketenbatterie", tmpl: parseCard("raketen", jahrRaketenSrc), fonts: fontMix(withAnton, withBarlow)},
		{ID: "gala", Label: "Gala", tmpl: parseCard("gala", jahrGalaSrc), fonts: fontMix(withPlayfair, withAnton)},
		{ID: "gala-bordeaux", Label: "Gala Bordeaux", tmpl: galaVariante("gala-bordeaux", jahrGalaBordeauxSrc), fonts: fontMix(withPlayfair, withAnton)},
		{ID: "konfetti", Label: "Konfetti", tmpl: parseCard("konfetti", jahrKonfettiSrc), fonts: withCaveat},
		{ID: "geschaeftsbericht", Label: "Geschäftsbericht", tmpl: parseCard("geschaeftsbericht", jahrGeschaeftsberichtSrc), fonts: fontMix(withBarlow, withSpaceMono)},
	}
}

// galaVariante ist die Gala-Karte mit anderen Farben: das Gala-Template, in
// dem die Variante nur den Block "farben" neu definiert.
func galaVariante(name, farbenSrc string) *template.Template {
	return template.Must(parseCard(name, jahrGalaSrc).Parse(farbenSrc))
}

// YearlyNote steht über dem Text des Jahresberichts.
const YearlyNote = "🎆 *Automatischer Jahresbericht – letzter Donnerstag des Stammtischjahres*\n\n"

// yearlyUser ist ein Mitglied in der Abschlusstabelle.
type yearlyUser struct {
	Medal      string // 🥇/🥈/🥉, sonst leer (dann zählt Rank)
	Rank       int
	Name       string
	Attendance int
	Away       int
	Percent    string  // formatiert, ohne %-Zeichen
	PercentVal float64 // Balkenbreite
	Quote      int     // Percent gerundet
	Streak     int
	StreakAbs  int
	StreakTag  string // "🔥+4" / "❄️-2" / leer
	// Längste Serie des Jahres in beide Richtungen (Donnerstage in Folge da
	// bzw. weg; 0 = nie), nur mit Rekorden (yearlyData.Bestwerte).
	BestDa   int
	BestWeg  int
	Top3     bool
	NameLang bool // mehr als 10 Zeichen

	// Nachzahlung des Beitrags in Euro (0 = nichts); Zahlt = Nachzahlung > 0.
	// Ueberhang = Absagen über den Anwesenheiten, für die gezahlt wird.
	Nachzahlung int
	Ueberhang   int
	Zahlt       bool

	// Raketenbatterie: X = Startplatz in Prozent der Breite, Hoehe =
	// Steighöhe in Prozent (= Quote, mindestens ein Stummel).
	X     float64
	Hoehe float64
}

// konfettiStueck ist ein Schnipsel im Kopf des Konfetti-Designs. Lage und
// Farbe kommen aus einem Zufall mit festem Startwert (Jahr), damit dieselben
// Daten dasselbe Bild ergeben.
type konfettiStueck struct {
	X, Y  float64 // Prozent
	W, H  int     // px
	Dreh  int     // Grad
	Farbe string
	Rund  bool
}

type yearlyData struct {
	Year     string // "2026"
	Zeitraum string // "01.12.2025 – 30.11.2026"
	Datum    string // Stichtag "26.11.2026" (im Bot-Test: höchstens heute)

	Total       int // Stammtische
	Mitglieder  int
	AvgPercent  int
	TotalAttend int
	TotalAway   int

	GoatName    string
	GoatPercent string
	GoatQuote   int

	// Beste Serie / längste Pause des Jahres mit Zeitraum (wie cardData).
	MaxStreak      int
	MaxStreakNames string
	MaxStreakZeit  string
	MaxFlame       string
	MinStreak      int
	MinStreakNames string
	MinStreakZeit  string
	MinIce         string

	// Bestwerte: die Tabelle kennt je Mitglied die längste Serie (BestDa,
	// BestWeg) – nur mit Rekorden; ohne (DB-Fehler) nur die laufende Serie.
	Bestwerte bool

	Users []yearlyUser
	// Kurs: die Mitglieder vom letzten zum ersten Platz – der steigende
	// "Kursverlauf" im Geschäftsbericht.
	Kurs []yearlyUser

	// Nachzahlung des Beitrags: wer zahlt (höchster Betrag zuerst), Summe.
	Beitrag       int
	Nachzahler    []yearlyUser
	NachzahlSumme int

	Strafen  []cardStrafe
	OffenSum int

	Konfetti []konfettiStueck

	// heiss/kalt: dieselben Highlights für den WhatsApp-Text.
	heiss, kalt highlight

	Fonts cardFonts
	Logo  template.URL
	Bot   template.URL
}

// BuildYearlyCardHTML baut die Karte des Jahresberichts im gewählten Design
// (unbekannt/leer → cards.YearlyDefault). asOf ist der Stichtag: live der
// letzte Donnerstag des Jahres, im Bot-Test höchstens heute – gerechnet wird
// mit den Daten bis dahin.
func BuildYearlyCardHTML(style string, season store.Season, rows []store.Stat, entries []penalty.Entry, asOf time.Time, rek *Rekorde) (string, error) {
	styles := YearlyCardStyles()
	style = cards.YearlyStyle(style)
	sel := styles[0]
	for _, s := range styles {
		if s.ID == style {
			sel = s
			break
		}
	}
	data := yearlyBase(season, rows, asOf, rek)
	data.Strafen, data.OffenSum, _ = cardStrafen(entries, asOf)
	data.Logo, data.Bot = logoURL(), botURL()
	sel.fonts(&data.Fonts)
	if sel.ID == "konfetti" {
		data.Konfetti = konfetti(data.Year, 64)
	}

	var buf bytes.Buffer
	if err := sel.tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("Jahresbericht-Template %q: %w", sel.ID, err)
	}
	return buf.String(), nil
}

// yearlyBase rechnet alles aus, was Text und Karten gemeinsam brauchen.
func yearlyBase(season store.Season, rows []store.Stat, asOf time.Time, rek *Rekorde) yearlyData {
	label := season.Label
	if label == "" {
		label = fmt.Sprint(asOf.Year())
	}
	data := yearlyData{
		Year:    label,
		Datum:   fmtDateLong(asOf),
		Beitrag: beitrag.ProStammtisch,
	}
	if !season.Start.IsZero() && !season.End.IsZero() {
		data.Zeitraum = season.Start.Format("02.01.2006") + " – " + season.End.Format("02.01.2006")
	}
	if len(rows) == 0 {
		return data
	}

	a := analyze(rows)
	data.Total = a.total
	data.Mitglieder = len(a.users)
	data.AvgPercent = a.avgPercent
	data.GoatName = a.mvp.Name
	data.GoatPercent = fmtNum(a.mvp.Percent)
	data.GoatQuote = int(math.Round(a.mvp.Percent))
	data.heiss, data.kalt = highlights(rek, a)
	if h := data.heiss; h.Laenge > 0 {
		data.MaxStreak, data.MaxStreakNames, data.MaxStreakZeit, data.MaxFlame = h.Laenge, h.Namen, h.Zeit, hotEmoji(h.Laenge)
	}
	if h := data.kalt; h.Laenge > 0 {
		data.MinStreak, data.MinStreakNames, data.MinStreakZeit, data.MinIce = h.Laenge, h.Namen, h.Zeit, coldEmoji(-h.Laenge)
	}

	var best map[string]serien.Bestwerte
	if rek != nil {
		best = rek.JeMitglied
	}
	data.Bestwerte = best != nil

	n := len(a.users)
	for i, u := range a.users {
		medal := ""
		if u.rank <= 3 {
			medal = u.medal
		}
		nach := beitrag.Nachzahlung(u.Attendance, u.Away)
		yu := yearlyUser{
			Medal: medal, Rank: u.rank, Name: u.Name,
			Attendance: u.Attendance, Away: u.Away,
			Percent: fmtNum(u.Percent), PercentVal: u.Percent, Quote: int(math.Round(u.Percent)),
			Streak: u.Streak, StreakAbs: abs(u.Streak),
			StreakTag: strings.TrimSpace(hotTag(u.Streak) + coldTag(u.Streak)),
			// Die laufende Serie ist Teil der Bestwerte: nie kürzer als sie.
			BestDa:   max(best[u.UserID].Da, u.Streak),
			BestWeg:  max(best[u.UserID].Weg, -u.Streak),
			Top3:     u.rank <= 3,
			NameLang: utf8.RuneCountInString(u.Name) > 10,

			Nachzahlung: nach,
			Ueberhang:   beitrag.Ueberhang(u.Attendance, u.Away),
			Zahlt:       nach > 0,
			X:           raketenX(i, n),
			Hoehe:       math.Max(6, u.Percent),
		}
		data.Users = append(data.Users, yu)
		data.TotalAttend += u.Attendance
		data.TotalAway += u.Away
		if yu.Zahlt {
			data.Nachzahler = append(data.Nachzahler, yu)
			data.NachzahlSumme += nach
		}
	}
	for i := len(data.Users) - 1; i >= 0; i-- {
		data.Kurs = append(data.Kurs, data.Users[i])
	}
	// Höchster Betrag zuerst; bei Gleichstand bleibt die Ranglisten-Reihenfolge.
	sort.SliceStable(data.Nachzahler, func(i, j int) bool {
		return data.Nachzahler[i].Nachzahlung > data.Nachzahler[j].Nachzahlung
	})
	return data
}

// raketenX verteilt die Startplätze der Raketen mit Rand gleichmäßig über
// die Breite (Prozent).
func raketenX(i, n int) float64 {
	if n < 2 {
		return 50
	}
	return 4 + float64(i)/float64(n-1)*92
}

// konfettiFarben: Party-Farben plus Biergold.
var konfettiFarben = []string{"#ff4d8d", "#ffc93c", "#00b8a9", "#7b5cff", "#ff7a1a", "#f59e0b", "#3ec1ff"}

// konfetti streut n Schnipsel über den Kopf der Karte – deterministisch je
// Jahr (FNV-Hash als Startwert, einfacher LCG).
func konfetti(seed string, n int) []konfettiStueck {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	x := h.Sum32() | 1
	next := func(bis int) int {
		x = x*1664525 + 1013904223
		return int((x >> 8) % uint32(bis))
	}
	out := make([]konfettiStueck, n)
	for i := range out {
		k := konfettiStueck{
			X:     float64(next(1000)) / 10,
			Y:     float64(next(1000)) / 10,
			W:     6 + next(9),
			H:     3 + next(5),
			Dreh:  next(180),
			Farbe: konfettiFarben[next(len(konfettiFarben))],
			Rund:  next(5) == 0,
		}
		if k.Rund {
			k.H = k.W
		}
		out[i] = k
	}
	return out
}

// BuildYearly baut den Jahresbericht als WhatsApp-Text: Kopf mit dem
// Stammtischjahr, Kennzahlen, Abschlusstabelle (Zeilen wie im Wochenreport),
// Nachzahlung, Strafenblock (siehe StrafenBlock) und Fußzeile.
func BuildYearly(season store.Season, rows []store.Stat, strafenBlock string, asOf time.Time, rek *Rekorde) string {
	d := yearlyBase(season, rows, asOf, rek)
	var b strings.Builder
	b.WriteString(YearlyNote)
	b.WriteString(fmt.Sprintf("🎆 *JAHRESBERICHT %s* 🎆\n", d.Year))
	b.WriteString(fmt.Sprintf("_Weihnachtsfeier → Weihnachtsfeier · %s_\n", d.Zeitraum))
	if len(d.Users) == 0 {
		b.WriteString("\n_Keine Daten._")
		b.WriteString("\n\n🤖🍺 *Automatisch erstellt vom Zumba-Bot*")
		return b.String()
	}

	b.WriteString(fmt.Sprintf("\n📊 *%d* Stammtische · Ø *%d%%* Quote\n", d.Total, d.AvgPercent))
	b.WriteString(fmt.Sprintf("🍻 *%d* Besuche · 🚫 *%d* Absagen\n", d.TotalAttend, d.TotalAway))
	b.WriteString(fmt.Sprintf("🐐 *GOAT des Jahres:* %s (%s%%)\n", d.GoatName, d.GoatPercent))
	b.WriteString(serienZeilen(rek, d.heiss, d.kalt))

	b.WriteString("\n── *ABSCHLUSSTABELLE* ──\n\n")
	lines := make([]string, 0, len(d.Users))
	for _, u := range d.Users {
		medal := u.Medal
		if medal == "" {
			medal = fmt.Sprintf("%d ", u.Rank)
		}
		streak := ""
		if u.StreakTag != "" {
			streak = " " + u.StreakTag
		}
		lines = append(lines, fmt.Sprintf("%s *%s* %s %d-%d (%s%%)%s",
			medal, u.Name, barChart(u.PercentVal, 6), u.Attendance, u.Away, u.Percent, streak))
	}
	b.WriteString(strings.Join(lines, "\n"))

	b.WriteString("\n\n")
	b.WriteString(NachzahlungBlock(d))
	if strafenBlock != "" {
		b.WriteString("\n\n")
		b.WriteString(strafenBlock)
	}
	b.WriteString("\n\n🤖🍺 *Automatisch erstellt vom Zumba-Bot*")
	return b.String()
}

// NachzahlungBlock rendert den Abschnitt zur Nachzahlung des Beitrags.
func NachzahlungBlock(d yearlyData) string {
	var b strings.Builder
	b.WriteString("── 💶 *NACHZAHLUNG* ──\n")
	b.WriteString(fmt.Sprintf("_%d € je Absage über den Anwesenheiten (gefehlt − da)_\n", d.Beitrag))
	if len(d.Nachzahler) == 0 {
		b.WriteString("\n_Niemand muss nachzahlen_ 🎉")
		return b.String()
	}
	for _, u := range d.Nachzahler {
		b.WriteString(fmt.Sprintf("\n💶 *%s* – %d € (%dx gefehlt, %dx da → %d zu viel)", u.Name, u.Nachzahlung, u.Away, u.Attendance, u.Ueberhang))
	}
	b.WriteString(fmt.Sprintf("\n\n*Summe:* %d € für die Kasse", d.NachzahlSumme))
	return b.String()
}

// fmtDateLong rendert "26.11.2026".
func fmtDateLong(t time.Time) string { return t.Format("02.01.2006") }
