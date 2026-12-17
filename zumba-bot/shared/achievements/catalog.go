// Package achievements bewertet die Abzeichen (Achievements) eines Mitglieds
// in einem Stammtischjahr: 41 Abzeichen in vier Stufen, von leicht (Bronze)
// bis legendär. Die Stufe richtet sich danach, wie viel vom Jahr man da sein
// muss – nicht danach, wie viele es geschafft haben.
//
// Gezählt wird wie in der Rangliste (shared/store/queries/leaderboard.sql):
// Donnerstage ab dem effektiven Start des Mitglieds bis zum Stichtag,
// Sperrtage zählen nicht und unterbrechen keine Serie, anwesend ist, wer
// nicht abgesagt hat.
//
// Zwei Arten der Wertung: Instant-Abzeichen gelten, sobald die Bedingung
// einmal erfüllt war (Zählungen, Serien, Termine, volle Monate) – sie gehen
// nicht mehr verloren. YearEnd-Abzeichen (Quoten, ohne Strafe, Podest …)
// können im Lauf des Jahres kippen und werden erst am Jahresende vergeben;
// vorher meldet die Auswertung nur, ob das Mitglied auf Kurs ist.
package achievements

// Tier ist die Seltenheitsstufe eines Abzeichens.
type Tier int

const (
	Bronze Tier = iota
	Silver
	Gold
	Legendary
)

// Tiers in der Anzeige-Reihenfolge.
var Tiers = []Tier{Bronze, Silver, Gold, Legendary}

// Label ist der deutsche Name der Stufe.
func (t Tier) Label() string {
	switch t {
	case Silver:
		return "Silber"
	case Gold:
		return "Gold"
	case Legendary:
		return "Legendär"
	default:
		return "Bronze"
	}
}

// Difficulty beschreibt die Stufe in einem Satz.
func (t Tier) Difficulty() string {
	switch t {
	case Silver:
		return "mehr als die Hälfte des Jahres, zwei feste Termine oder eine Serie"
	case Gold:
		return "drei Viertel des Jahres, lange Serien, ganze Jahreszeiten"
	case Legendary:
		return "fast jeder Donnerstag oder über Jahre ganz oben"
	default:
		return "ein einzelner Termin oder knapp die Hälfte des Jahres"
	}
}

// Stars ist die Zahl der Sterne auf dem Band des Aufnähers (1–4).
func (t Tier) Stars() int { return int(t) + 1 }

// Judgement sagt, wann ein Abzeichen vergeben wird.
type Judgement int

const (
	// Instant: sobald die Bedingung einmal erfüllt ist, für immer.
	Instant Judgement = iota
	// YearEnd: erst am Jahresende, vorher nur „auf Kurs“.
	YearEnd
)

// Def ist ein Abzeichen des Katalogs. ID ist zugleich der Schlüssel des
// Bildes (Motiv und Farben).
type Def struct {
	ID        string
	Name      string
	Tagline   string
	Condition string
	Tier      Tier
	Judged    Judgement
}

// Mindestzahl gezählter Donnerstage für Quote-Abzeichen – sonst holt sich
// jemand mit 3 von 3 schon die höchste Quote.
const MinThursdaysForQuote = 20

// Catalog sind alle Abzeichen, nach Stufe sortiert.
var Catalog = []Def{
	{ID: "strichliste", Name: "Strichliste", Tagline: "Der Wirt macht schon Striche.", Condition: "20 Donnerstage im Jahr da", Tier: Bronze},
	{ID: "weste", Name: "Weiße Weste", Tagline: "Nichts auf dem Kerbholz.", Condition: "Ganzes Jahr ohne Strafe", Tier: Bronze, Judged: YearEnd},
	{ID: "sitzfleisch", Name: "Sitzfleisch", Tagline: "Kommt öfter, als man denkt.", Condition: "Quote mindestens 40 %", Tier: Bronze, Judged: YearEnd},
	{ID: "letzteRunde", Name: "Letzte Runde", Tagline: "Wenn die Glocke läutet, sitzt du.", Condition: "Am letzten Donnerstag des Jahres da", Tier: Bronze},
	{ID: "viererbande", Name: "Viererbande", Tagline: "Vier Wochen, vier Halbe.", Condition: "4 Donnerstage in Folge da", Tier: Bronze},
	{ID: "vollmond", Name: "Vollmond", Tagline: "Einmal rund, ohne Lücke.", Condition: "Einen Kalendermonat jeden Donnerstag da", Tier: Silver},
	{ID: "ozapft", Name: "O’zapft is", Tagline: "Beim Anstich schon am Fass.", Condition: "Am ersten Donnerstag des Jahres da", Tier: Bronze},
	{ID: "totgeglaubte", Name: "Totgeglaubte leben länger", Tagline: "Abgetaucht, aufgetaucht, bestellt.", Condition: "Nach 5 oder mehr Fehl-Donnerstagen in Folge wieder da", Tier: Bronze},
	{ID: "dochDabei", Name: "Doch dabei!", Tagline: "Kommando zurück – Bier her!", Condition: "Am selben Donnerstag erst abgesagt, dann doch gekommen", Tier: Bronze},
	{ID: "fruehaufsteher", Name: "Frühaufsteher", Tagline: "Der Wirt weiß es vor dem ersten Kaffee.", Condition: "3× vor 8 Uhr abgesagt", Tier: Bronze},

	{ID: "halbe", Name: "A Halbe", Tagline: "Halb voll, nie halb leer.", Condition: "Quote mindestens 50 % – keine Nachzahlung", Tier: Silver, Judged: YearEnd},
	{ID: "biergarten", Name: "Biergartenwetter", Tagline: "Wenn’s warm ist, ist er da.", Condition: "Mindestens 6 Donnerstage im Juli und August da", Tier: Silver},
	{ID: "zweiteLuft", Name: "Zweite Luft", Tagline: "Spät gezündet, dann gebrannt.", Condition: "Zweite Jahreshälfte mindestens 20 Punkte besser als die erste", Tier: Silver, Judged: YearEnd},
	{ID: "vollerDeckel", Name: "Voller Deckel", Tagline: "Kein Platz mehr für Striche.", Condition: "30 Donnerstage im Jahr da", Tier: Gold},
	{ID: "gutEingeschenkt", Name: "Gut eingeschenkt", Tagline: "Zwei Drittel, kein Tropfen weniger.", Condition: "Quote mindestens 60 %", Tier: Gold, Judged: YearEnd},
	{ID: "mondsuechtig", Name: "Mondsüchtig", Tagline: "Drei Monde ohne Ausrede.", Condition: "3 Kalendermonate ohne Lücke", Tier: Silver},
	{ID: "hochsaison", Name: "Hochsaison", Tagline: "Ein Quartal Vollgas.", Condition: "In einem Quartal des Jahres mindestens 75 %", Tier: Silver},
	{ID: "stammplatz", Name: "Stammplatz", Tagline: "Dein Stuhl kennt dich schon.", Condition: "10 Donnerstage in Folge da", Tier: Silver},
	{ID: "vierJahreszeiten", Name: "Vier Jahreszeiten", Tagline: "Bei Schnee und Sonnenschein.", Condition: "In jedem Quartal des Jahres mindestens 50 %", Tier: Silver, Judged: YearEnd},
	{ID: "zapfenstreich", Name: "Zapfenstreich", Tagline: "Vom Anstich bis zur letzten Runde.", Condition: "Am ersten und am letzten Donnerstag des Jahres da", Tier: Silver},
	{ID: "mohikaner", Name: "Letzter Mohikaner", Tagline: "Einer muss ja die Stellung halten.", Condition: "Da am schwächsten besuchten Donnerstag des Jahres", Tier: Silver, Judged: YearEnd},
	{ID: "pause", Name: "Nach der Pause", Tagline: "Kaum ist zu, ist er wieder da.", Condition: "3× da am ersten Donnerstag nach einem Sperrtag", Tier: Silver},
	{ID: "pendler", Name: "Pendler", Tagline: "Mal so, mal so.", Condition: "6 Donnerstage in Folge abwechselnd da und weg", Tier: Silver},

	{ID: "inventar", Name: "Inventar", Tagline: "Gehört inzwischen zur Einrichtung.", Condition: "15 Donnerstage in Folge da", Tier: Gold},
	{ID: "sommermaerchen", Name: "Sommermärchen", Tagline: "Kein Sommerdonnerstag verpasst.", Condition: "Alle Donnerstage im Juli und August da", Tier: Gold},
	{ID: "nachtschwaermer", Name: "Nachtschwärmer", Tagline: "Ein halbes Jahr ohne Lücke.", Condition: "6 Kalendermonate ohne Lücke", Tier: Gold},
	{ID: "stockerl", Name: "Stockerl", Tagline: "Rauf aufs Treppchen.", Condition: "Am Jahresende unter den ersten drei der Rangliste", Tier: Gold, Judged: YearEnd},
	{ID: "randvoll", Name: "Randvoll", Tagline: "Bis zum Eichstrich und drüber.", Condition: "Quote mindestens 75 %", Tier: Gold, Judged: YearEnd},
	{ID: "nieImKeller", Name: "Nie im Keller", Tagline: "Nicht einmal kurz abgerutscht.", Condition: "Quote ab dem 5. Donnerstag nie unter 50 %", Tier: Gold, Judged: YearEnd},
	{ID: "eisbaer", Name: "Eisbär", Tagline: "Bei Glatteis trotzdem da.", Condition: "Den ganzen Winter (Dez–Feb) da, höchstens eine Absage", Tier: Gold},
	{ID: "fruehling", Name: "Frühlingsgefühle", Tagline: "Blüht im März richtig auf.", Condition: "Den ganzen Frühling (März–Mai) da, höchstens eine Absage", Tier: Gold},
	{ID: "herbst", Name: "Herbststurm", Tagline: "Lässt sich nicht wegwehen.", Condition: "Den ganzen Herbst (Sep–Nov) da, höchstens eine Absage", Tier: Gold},
	{ID: "vierGewinnt", Name: "Vier gewinnt", Tagline: "Jede Jahreszeit einmal rund.", Condition: "In jeder Jahreszeit einen vollen Monat da", Tier: Gold},
	{ID: "retter", Name: "Retter der Runde", Tagline: "Wenn alle schwänzen, kommt er.", Condition: "10× da, als weniger als die Hälfte da war", Tier: Gold},
	{ID: "tabellenfuehrer", Name: "Tabellenführer", Tagline: "Ganz oben ist die Luft dünn.", Condition: "Ab dem 10. Donnerstag 5 Wochen in Folge Platz 1", Tier: Gold},
	{ID: "urgestein", Name: "Urgestein", Tagline: "War schon immer da.", Condition: "Zwei Stammtischjahre in Folge jeweils mindestens 65 %", Tier: Gold, Judged: YearEnd},
	{ID: "hundertschaft", Name: "Hundertschaft", Tagline: "Fünf Kästen voller Donnerstage.", Condition: "100 Donnerstage da, über alle Stammtischjahre", Tier: Gold},

	{ID: "goldenerDeckel", Name: "Goldener Deckel", Tagline: "Den hängt der Wirt an die Wand.", Condition: "40 Donnerstage im Jahr da", Tier: Legendary},
	{ID: "denkmal", Name: "Denkmal", Tagline: "Der Wirt überlegt, eine Plakette anzuschrauben.", Condition: "20 Donnerstage in Folge da", Tier: Legendary},
	{ID: "schaumkrone", Name: "Schaumkrone", Tagline: "Die Krone des Stammtischs.", Condition: "Quote mindestens 85 %", Tier: Legendary, Judged: YearEnd},
	{ID: "titelverteidiger", Name: "Titelverteidiger", Tagline: "Wer oben ist, bleibt oben.", Condition: "Zwei Stammtischjahre in Folge unter den ersten drei", Tier: Legendary, Judged: YearEnd},
}

// ByID liefert ein Abzeichen des Katalogs.
func ByID(id string) (Def, bool) {
	for _, d := range Catalog {
		if d.ID == id {
			return d, true
		}
	}
	return Def{}, false
}
