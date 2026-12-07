// Package beitrag ist der Stammtisch-Beitrag: jeder Stammtisch kostet 2 €.
// Am Jahresende zahlt nach, wer im Stammtischjahr öfter gefehlt hat, als er
// da war – und zwar 2 € für jede Absage über den Anwesenheiten (den
// Überhang): 23 da, 25 gefehlt → 2 × 2 € = 4 €. Der Jahresbericht des Bots
// weist die Nachzahlung je Mitglied aus.
//
// Einzige Kopie der Regel (shared-Modul), wie penalty für die Strafen.
package beitrag

// ProStammtisch ist der Beitrag je Stammtisch in ganzen Euro.
const ProStammtisch = 2

// Ueberhang ist die Zahl der Absagen über den Anwesenheiten (weg − da);
// 0, wenn ein Mitglied mindestens so oft da war, wie es gefehlt hat.
func Ueberhang(da, weg int) int {
	if weg <= da {
		return 0
	}
	return weg - da
}

// Nachzahlung ist der Betrag in Euro, den ein Mitglied mit da Anwesenheiten
// und weg Absagen am Jahresende nachzahlt: 2 € je Absage des Überhangs.
func Nachzahlung(da, weg int) int {
	return Ueberhang(da, weg) * ProStammtisch
}
