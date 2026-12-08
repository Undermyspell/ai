package web

import (
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/michael/zumba-shared/cards"

	"github.com/michael/zumba-admin-ui/internal/store"
	"github.com/michael/zumba-admin-ui/internal/timeutil"
	"github.com/michael/zumba-admin-ui/web/templates/bilddesigns"
)

// bilddesigns.go: Seite /bild-designs – welche Bild-Designs der Bot im Umlauf
// hat und welche Karte der nächste Wochenreport bekommt. Der Bot liest die
// Einstellungen vor jeder Karte, eine Änderung greift ohne Neustart.

// kartenNow ist die Uhr der Seite (Tests stellen sie).
var kartenNow = time.Now

// vorschauWochen: so viele Donnerstage zeigt die Vorschau.
const vorschauWochen = 8

// jahrTage sind die letzten Donnerstage aller gepflegten Stammtischjahre: an
// ihnen kommt der Jahresbericht statt des Wochenreports.
func jahrTage(seasons []store.Season) []time.Time {
	out := make([]time.Time, 0, len(seasons))
	for _, sn := range seasons {
		out = append(out, sn.LastThursday())
	}
	return out
}

// naechsterJahresbericht ist das Stammtischjahr, dessen Jahresbericht als
// nächstes kommt (letzter Donnerstag am oder nach dem nächsten Report-Termin
// ab now), samt Termin. ok=false: kein solches Jahr gepflegt.
func naechsterJahresbericht(seasons []store.Season, now time.Time) (store.Season, time.Time, bool) {
	ab := cards.NextReport(now)
	var (
		best  store.Season
		tag   time.Time
		found bool
	)
	for _, sn := range seasons {
		lt := sn.LastThursday()
		if tagVor(lt, ab) {
			continue
		}
		if !found || tagVor(lt, tag) {
			best, tag, found = sn, lt, true
		}
	}
	return best, tag, found
}

// tagVor vergleicht nur Kalenderdaten (DATE kommt als UTC, der Termin lokal).
func tagVor(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC).Before(time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC))
}

func bildDesignsVM(cs store.CardSettings, now time.Time, seasons []store.Season) bilddesigns.VM {
	queue := cards.Clean(cs.Rotation)
	var next *cards.Next
	if cs.Naechster != nil {
		next = &cards.Next{Tag: cs.Naechster.Tag, Style: cs.Naechster.Style}
	}

	termin := cards.NextReport(now)
	jahre := jahrTage(seasons)
	wochen := cards.Upcoming(queue, next, termin, vorschauWochen, jahre...)
	vm := bilddesigns.VM{
		Termin:       timeutil.FormatDE(termin) + " · 21:00",
		TerminKurz:   termin.Format("02.01."),
		Kommt:        wochen[0].Style,
		KommtLabel:   cards.Label(wochen[0].Style),
		Fest:         wochen[0].Fest,
		RotationLeer: cs.RotationGesetzt && len(queue) == 0,
		OhneDB:       !cs.RotationGesetzt,
	}
	if vm.Fest {
		vm.FestID = vm.Kommt
	}
	vm.Jahr = jahrVM(cs, now, seasons)
	if wochen[0].Jahr {
		// Am nächsten Donnerstag kommt der Jahresbericht: die Einmal-Auswahl
		// träfe nichts, das oberste Design kommt eine Woche später.
		vm.JahrStatt = true
		vm.Kommt = vm.Jahr.Style
		vm.KommtLabel = "Jahresbericht · " + vm.Jahr.StyleLabel
	}
	vm.RotationKommt = cards.Label(cards.Default)
	if len(queue) > 0 {
		vm.RotationKommt = cards.Label(queue[0])
	}
	if !cs.UpdatedAt.IsZero() {
		vm.Since = cs.UpdatedAt.Local().Format("02.01.2006, 15:04")
	}
	if z := cs.Zuletzt; z != nil {
		vm.Zuletzt = z.Tag.Format("02.01.") + " · " + cards.Label(z.Style)
	}
	for _, id := range cs.Rotation {
		if !cards.Known(id) {
			vm.Unbekannt = append(vm.Unbekannt, id)
		}
	}

	// Erst die Warteschlange in ihrer Reihenfolge – jedes Design mit seinem
	// Donnerstag (eine Einmal-Auswahl und der Jahresbericht schieben alle um
	// eine Woche) –, dann der Rest im Katalog.
	tage := schlangenTage(termin, len(queue), vm.Fest, jahre)
	for i, id := range queue {
		vm.Schlange = append(vm.Schlange, bilddesigns.Design{
			ID: id, Label: cards.Label(id), Platz: i + 1,
			Datum: tage[i].Format("02.01."),
		})
	}
	for _, s := range cards.Catalog() {
		if !slices.Contains(queue, s.ID) {
			vm.Frei = append(vm.Frei, bilddesigns.Design{ID: s.ID, Label: s.Label})
		}
	}
	for _, s := range cards.Catalog() {
		vm.Alle = append(vm.Alle, bilddesigns.Design{ID: s.ID, Label: s.Label})
	}

	for _, w := range wochen {
		if w.Jahr {
			vm.Wochen = append(vm.Wochen, bilddesigns.Woche{Datum: w.Tag.Format("02.01."), Label: "Jahresbericht · " + vm.Jahr.StyleLabel, Jahr: true})
			continue
		}
		vm.Wochen = append(vm.Wochen, bilddesigns.Woche{Datum: w.Tag.Format("02.01."), Label: cards.Label(w.Style), Fest: w.Fest})
	}
	return vm
}

// schlangenTage sind die Donnerstage, an denen die n Designs der
// Warteschlange der Reihe nach drankommen: ab termin wöchentlich, ohne den
// Tag einer Einmal-Auswahl (fest = sie gilt für termin) und ohne die Tage
// des Jahresberichts.
func schlangenTage(termin time.Time, n int, fest bool, jahre []time.Time) []time.Time {
	out := make([]time.Time, 0, n)
	for w := 0; len(out) < n; w++ {
		tag := termin.AddDate(0, 0, 7*w)
		if (fest && w == 0) || slices.ContainsFunc(jahre, func(j time.Time) bool { return cards.SameDay(j, tag) }) {
			continue
		}
		out = append(out, tag)
	}
	return out
}

// jahrVM ist die Karte „Jahresbericht": wann er kommt, in welchem Design und
// Format.
func jahrVM(cs store.CardSettings, now time.Time, seasons []store.Season) bilddesigns.JahrVM {
	style := cards.YearlyStyle(cs.YearlyStyle)
	vm := bilddesigns.JahrVM{
		Style:      style,
		StyleLabel: cards.YearlyLabel(style),
		Format:     cards.YearlyFormat(cs.YearlyFormat),
		Gewaehlt:   cards.KnownYearly(cs.YearlyStyle),
	}
	for _, s := range cards.YearlyCatalog() {
		vm.Designs = append(vm.Designs, bilddesigns.Design{ID: s.ID, Label: s.Label})
	}
	if sn, tag, ok := naechsterJahresbericht(seasons, now); ok {
		vm.Label = sn.Label
		vm.Termin = timeutil.FormatDE(tag) + " · 21:00"
		vm.TerminKurz = tag.Format("02.01.")
	}
	return vm
}

func (s *Server) handleBildDesigns(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.CardSettings(r.Context())
	if err != nil {
		s.fail(w, "card settings", err)
		return
	}
	m := s.meta("Bild-Designs", "bilddesigns")
	m.HeadNote = "Bild-Designs"
	m.HeadSub = "Welche Karte der Bot donnerstags um 21:00 schickt."
	s.render(w, r, m, bilddesigns.Page(bildDesignsVM(cs, kartenNow(), s.seasonsOrNil(r))))
}

// seasonsOrNil: die Stammtischjahre für die Termine des Jahresberichts; ein
// Fehler lässt die Seite ohne Termin weiterlaufen.
func (s *Server) seasonsOrNil(r *http.Request) []store.Season {
	seasons, err := s.store.ListSeasons(r.Context())
	if err != nil {
		log.Printf("⚠️  seasons: %v – Jahresbericht ohne Termin", err)
		return nil
	}
	return seasons
}

// handleBildDesignsJahr speichert Design und Format des Jahresberichts.
func (s *Server) handleBildDesignsJahr(w http.ResponseWriter, r *http.Request) {
	style, format := r.FormValue("style"), r.FormValue("format")
	if style != "" && !cards.KnownYearly(style) {
		s.triggerToast(w, "error", "Unbekanntes Design.")
		http.Error(w, "unbekanntes Design", http.StatusUnprocessableEntity)
		return
	}
	if format != "" && format != cards.FormatImage && format != cards.FormatText {
		s.triggerToast(w, "error", "Unbekanntes Format.")
		http.Error(w, "unbekanntes Format", http.StatusUnprocessableEntity)
		return
	}
	if err := s.store.SetYearlyCard(r.Context(), style, format); err != nil {
		s.fail(w, "set yearly card", err)
		return
	}
	style, format = cards.YearlyStyle(style), cards.YearlyFormat(format)
	log.Printf("🎆 Jahresbericht: %s als %s", style, format)
	msg := "Jahresbericht: " + cards.YearlyLabel(style) + " als Bild."
	if format == cards.FormatText {
		msg = "Jahresbericht: als Text (Design " + cards.YearlyLabel(style) + " nur im Bot-Test)."
	}
	s.triggerToast(w, "success", msg)
	s.renderBildDesignsRegion(w, r)
}

func (s *Server) handleBildDesignsRotation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	angehakt := r.Form["style"]
	for _, id := range angehakt {
		if !cards.Known(id) {
			s.triggerToast(w, "error", "Unbekanntes Design.")
			http.Error(w, "unbekanntes Design", http.StatusUnprocessableEntity)
			return
		}
	}
	// Reihenfolge = Reihenfolge im Formular (per Drag & Drop sortiert).
	rotation := cards.Clean(angehakt)
	if err := s.store.SetCardRotation(ctx, rotation); err != nil {
		s.fail(w, "set card rotation", err)
		return
	}
	log.Printf("🎨 Bild-Designs in Rotation: %v", rotation)
	msg := "Gespeichert – oben steht das Design für den nächsten Donnerstag."
	if len(rotation) == 0 {
		msg = "Rotation leer – es kommt immer das Live-Design (Wrapped)."
	}
	s.triggerToast(w, "success", msg)
	s.renderBildDesignsRegion(w, r)
}

func (s *Server) handleBildDesignsNaechster(w http.ResponseWriter, r *http.Request) {
	style := r.FormValue("style")
	if style != "" && !cards.Known(style) {
		s.triggerToast(w, "error", "Unbekanntes Design.")
		http.Error(w, "unbekanntes Design", http.StatusUnprocessableEntity)
		return
	}
	// Der Tag kommt nie aus dem Formular: gewählt wird immer für den
	// nächsten Wochenreport ab jetzt.
	termin := cards.NextReport(kartenNow())
	if style != "" && slices.ContainsFunc(jahrTage(s.seasonsOrNil(r)), func(j time.Time) bool { return cards.SameDay(j, termin) }) {
		// Am letzten Donnerstag des Jahres kommt der Jahresbericht – eine
		// Einmal-Auswahl für den Tag würde der Bot nie senden.
		s.triggerToast(w, "error", "Am "+termin.Format("02.01.")+" kommt der Jahresbericht statt des Wochenreports.")
		http.Error(w, "Jahresbericht-Termin", http.StatusConflict)
		return
	}
	if err := s.store.SetNextCard(r.Context(), termin, style); err != nil {
		s.fail(w, "set next card", err)
		return
	}
	if style == "" {
		log.Printf("🎨 Wochenreport %s: Rotation", termin.Format("02.01."))
		s.triggerToast(w, "success", "Am "+termin.Format("02.01.")+" entscheidet wieder die Rotation.")
	} else {
		log.Printf("🎨 Wochenreport %s: %s (fest gewählt)", termin.Format("02.01."), style)
		s.triggerToast(w, "success", "Am "+termin.Format("02.01.")+" kommt "+cards.Label(style)+".")
	}
	s.renderBildDesignsRegion(w, r)
}

func (s *Server) renderBildDesignsRegion(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.CardSettings(r.Context())
	if err != nil {
		s.fail(w, "card settings", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := bilddesigns.Region(bildDesignsVM(cs, kartenNow(), s.seasonsOrNil(r))).Render(r.Context(), w); err != nil {
		log.Printf("render bild-designs region: %v", err)
	}
}
