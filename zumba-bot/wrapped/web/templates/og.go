package templates

// OG sind die Open-Graph-Angaben einer Seite: daraus bauen WhatsApp & Co.
// die Link-Vorschau (Bild, Titel, Beschreibung). URL und Image müssen
// absolut sein – der Handler setzt sie aus der Adresse, unter der die Seite
// gerade aufgerufen wird (LAN oder öffentlicher Tunnel).
type OG struct {
	Title       string
	Description string
	URL         string
	Image       string
	ImageAlt    string
}
