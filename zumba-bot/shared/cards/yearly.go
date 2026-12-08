package cards

import "slices"

// Der Jahresbericht hat einen eigenen, kleinen Katalog: festliche Designs
// (Feuerwerk & Co.), die nur am letzten Donnerstag des Stammtischjahres
// statt des Wochenreports kommen. Er ist vom Wochenreport-Katalog getrennt –
// die IDs überschneiden sich nicht, ein Wochenreport-Design taugt nicht für
// den Jahresbericht und umgekehrt. Gewählt wird genau ein Design (Admin-UI
// „Bild-Designs", Karte „Jahresbericht"), eine Warteschlange braucht es für
// einen Bericht im Jahr nicht.

// YearlyDefault ist das Design des Jahresberichts, solange keines gewählt ist.
const YearlyDefault = "feuerwerk"

// Formate des Jahresberichts. Standard ist das Bild; ohne Renderer oder bei
// einem Render-Fehler geht er als Text raus.
const (
	FormatImage = "image"
	FormatText  = "text"
)

// yearlyCatalog in Anzeige-Reihenfolge. Ein neues Design braucht hier einen
// Eintrag und im Bot ein Template (ein Test im Bot prüft beides).
var yearlyCatalog = []Style{
	{"feuerwerk", "Feuerwerk"},
	{"raketen", "Raketenbatterie"},
	{"gala", "Gala"},
	{"gala-bordeaux", "Gala Bordeaux"},
	{"konfetti", "Konfetti"},
	{"geschaeftsbericht", "Geschäftsbericht"},
}

// YearlyCatalog liefert alle Designs des Jahresberichts (Kopie).
func YearlyCatalog() []Style { return slices.Clone(yearlyCatalog) }

// KnownYearly meldet, ob id ein Design des Jahresberichts ist.
func KnownYearly(id string) bool {
	return slices.ContainsFunc(yearlyCatalog, func(s Style) bool { return s.ID == id })
}

// YearlyLabel liefert die Anzeige eines Jahresbericht-Designs (unbekannt →
// die ID selbst).
func YearlyLabel(id string) string {
	for _, s := range yearlyCatalog {
		if s.ID == id {
			return s.Label
		}
	}
	return id
}

// YearlyStyle löst die gespeicherte Wahl auf: leer oder unbekannt (etwa nach
// dem Entfernen eines Designs) → YearlyDefault.
func YearlyStyle(gewaehlt string) string {
	if KnownYearly(gewaehlt) {
		return gewaehlt
	}
	return YearlyDefault
}

// YearlyFormat löst das gespeicherte Format auf: nur ein ausdrückliches
// "text" gilt, alles andere ist das Bild.
func YearlyFormat(gewaehlt string) string {
	if gewaehlt == FormatText {
		return FormatText
	}
	return FormatImage
}
