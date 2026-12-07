// Package beitrag ist der Stammtisch-Beitrag: jeder Stammtisch kostet 2 €.
// Wer an einem Stammtisch fehlt, zahlt dessen 2 € am Jahresende nach – aber
// nur, wer im Stammtischjahr öfter gefehlt hat, als er da war. Der
// Jahresbericht des Bots weist die Nachzahlung je Mitglied aus.
//
// Einzige Kopie der Regel (shared-Modul), wie penalty für die Strafen.
package beitrag

// ProStammtisch ist der Beitrag je Stammtisch in ganzen Euro.
const ProStammtisch = 2

// Nachzahlung ist der Betrag in Euro, den ein Mitglied mit da Anwesenheiten
// und weg Absagen am Jahresende nachzahlt: 2 € je Absage, wenn es öfter
// gefehlt hat als es da war – sonst nichts. Gleichstand heißt nichts
// nachzahlen.
func Nachzahlung(da, weg int) int {
	if weg <= da {
		return 0
	}
	return weg * ProStammtisch
}
