// Package badges ist die templ-Hülle um die Aufnäher aus shared/badges
// (dort liegt die Zeichnung, damit Bot und Admin-UI dieselben Bilder nutzen).
package badges

import (
	"context"
	"io"

	"github.com/a-h/templ"

	"github.com/michael/zumba-shared/achievements"
	shared "github.com/michael/zumba-shared/badges"
)

// SVG zeichnet das Abzeichen (siehe shared/badges.SVG).
func SVG(id string, tier achievements.Tier, uid string, size int) string {
	return shared.SVG(id, tier, uid, size)
}

// TierColor ist die Garnfarbe einer Stufe.
func TierColor(t achievements.Tier) string { return shared.TierColor(t) }

// Badge ist SVG als templ-Komponente. Das SVG enthält nur Konstanten und
// Zahlen, daher kein Escaping-Risiko; uid kommt aus dem Code (ID + Zähler).
func Badge(id string, tier achievements.Tier, uid string, size int) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, shared.SVG(id, tier, shared.SafeUID(uid), size))
		return err
	})
}
