// Package icons rendert Lucide-Icons als Inline-SVG (Strichstärke über CSS,
// Farbe über currentColor). Inline statt Icon-Font oder Skript: funktioniert
// ohne JavaScript und übersteht jeden HTMX-Swap.
package icons

import (
	"context"
	"html"
	"io"

	"github.com/a-h/templ"
)

// Icon rendert das Icon name, dekorativ (aria-hidden). Unbekannte Namen
// zeigen ein Fragezeichen statt still zu verschwinden.
func Icon(name string) templ.Component { return IconC(name, "") }

// IconC wie Icon, mit zusätzlicher CSS-Klasse.
func IconC(name, class string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		body, ok := set[name]
		if !ok {
			body = set["circle-help"]
		}
		cls := "ico"
		if class != "" {
			cls += " " + html.EscapeString(class)
		}
		_, err := io.WriteString(w, `<svg class="`+cls+`" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">`+body+`</svg>`)
		return err
	})
}

// Has meldet, ob es das Icon gibt (für Tests).
func Has(name string) bool { _, ok := set[name]; return ok }
