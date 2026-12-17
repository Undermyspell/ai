// Package badges zeichnet die Abzeichen als Aufnäher im Scherenschnitt-Stil:
// runder Stoff-Aufnäher mit Garnrand, darin geschichtetes Papier (Himmel,
// Sonne, drei Hügel) in den Farben des Abzeichens und das Motiv als
// ausgeschnittene Silhouette.
//
// Die Seltenheit zeigt der Rahmen, nicht das Bild: ein Stern pro Stufe auf
// dem Band, ab Silber eine zweite Stichreihe, Gold mit Goldfaden, Legendär
// dazu mit Lorbeerkranz. Das SVG ist vollständig serverseitig gebaut (nur
// Konstanten und Zahlen, keine Eingaben) und trägt seine Filter selbst – so
// kann es auf jeder Seite und beliebig oft stehen.
package badges

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/michael/zumba-shared/achievements"
)

// n formatiert eine Koordinate mit höchstens zwei Nachkommastellen.
func n(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
	if s == "-0" {
		return "0"
	}
	return s
}

// circle ist ein Kreis als Pfad (für zusammengesetzte Motive).
func circle(x, y, r float64) string {
	return fmt.Sprintf("M%s %sa%s %s 0 1 0 %s 0a%s %s 0 1 0 %s 0 ", n(x-r), n(y), n(r), n(r), n(2*r), n(r), n(r), n(-2*r))
}

// star ist ein fünfzackiger Stern mit Außenradius r.
func star(cx, cy, r float64) string {
	var b strings.Builder
	for i := range 10 {
		a := float64(-90+i*36) * math.Pi / 180
		rr := r
		if i%2 == 1 {
			rr = r * 0.42
		}
		if i == 0 {
			b.WriteString("M")
		} else {
			b.WriteString("L")
		}
		b.WriteString(n(cx+rr*math.Cos(a)) + " " + n(cy+rr*math.Sin(a)))
	}
	return b.String() + "Z "
}

// rays sind count Strahlen zwischen r1 und r2 um (cx, cy).
func rays(cx, cy, r1, r2 float64, count int, offset float64) string {
	var b strings.Builder
	for i := range count {
		a := (offset + float64(i)*360/float64(count)) * math.Pi / 180
		fmt.Fprintf(&b, "M%s %sL%s %s ", n(cx+r1*math.Cos(a)), n(cy+r1*math.Sin(a)), n(cx+r2*math.Cos(a)), n(cy+r2*math.Sin(a)))
	}
	return b.String()
}

const (
	mug     = "M10 12h20v26a2 2 0 0 1 -2 2H12a2 2 0 0 1 -2 -2z M30 17h4a4 4 0 0 1 4 4v8a4 4 0 0 1 -4 4h-4 "
	coaster = "M5 24a19 19 0 1 0 38 0a19 19 0 1 0 -38 0 "
)

// motifs sind die Motive im 48er-Raster, je Abzeichen-ID.
var motifs = map[string]string{
	"strichliste":      coaster + "M16 15v18 M21 15v18 M26 15v18 M31 15v18 M13 30l21 -12",
	"weste":            "M17 7l7 6 7 -6 6 4 -2 11v18H13V22l-2 -11z M24 13v27 M28 27l2.5 2.5 5 -5",
	"sitzfleisch":      "M10 13h28v5H10z M14 18l-3 22 M34 18l3 22 M20 18l-1 22 M28 18l1 22 M13 31h22",
	"letzteRunde":      "M14 32c2 -3 2 -6 2 -11a8 8 0 0 1 16 0c0 5 0 8 2 11z M11 32h26 M21 36a3 3 0 0 0 6 0 M24 9v4 M7 17c-1.5 2 -1.5 6 0 8 M41 17c1.5 2 1.5 6 0 8",
	"viererbande":      "M5 14h7l-1 22h-5z M15 14h7l-1 22h-5z M25 14h7l-1 22h-5z M35 14h7l-1 22h-5z M5 18.5h7 M15 18.5h7 M25 18.5h7 M35 18.5h7",
	"halbe":            mug + "M10 26h20 M15 31v3 M20 29.5v5 M25 32v2",
	"vollmond":         circle(21, 26, 14) + circle(16, 22, 3) + circle(26, 31, 2.2) + circle(24, 19, 1.3) + star(39, 9, 4) + star(42, 21, 2.4),
	"biergarten":       circle(15, 15, 6) + rays(15, 15, 9, 12.5, 8, 0) + "M27 23h12l-1.5 17h-9z M27.4 28h11.2",
	"zweiteLuft":       "M5 17h22a5 5 0 1 0 -5 -5 M5 25h30a5 5 0 1 1 -5 5 M5 33h15",
	"vollerDeckel":     coaster + "M13 14v8 M16.5 14v8 M20 14v8 M23.5 14v8 M11 21l14 -6 M25 26v8 M28.5 26v8 M32 26v8 M35.5 26v8 M23 33l14 -6 M14 27v7 M17.5 27v7 M28 14v7",
	"gutEingeschenkt":  mug + "M10 22h20 M15 27v7 M20 25v10 M25 28v5",
	"mondsuechtig":     "M10 18A6 6 0 1 0 10 30A4.5 4.5 0 0 1 10 18z " + circle(24, 24, 6) + "M24 18v12 " + circle(39, 24, 6) + circle(37.5, 22.5, 1.2) + "M5 36h38",
	"hochsaison":       "M8 11h32v29H8z M8 18h32 M16 7v7 M32 7v7 M14 34l6 -6 4 3 9 -9 M28 22h5v5",
	"stammplatz":       "M15 7h18v15H15z M12 22h24v5H12z M14 27v13 M34 27v13 " + star(24, 14.5, 4.6),
	"ozapft":           "M8 13c-2.5 3 -2.5 19 0 22h28c2.5 -3 2.5 -19 0 -22z M16 13c-1.5 4 -1.5 18 0 22 M28 13c1.5 4 1.5 18 0 22 M38.5 24h4.5 M43 21.5v5 M43 30v2.5 M7 40h32",
	"vierJahreszeiten": circle(24, 24, 17) + "M24 7v34 M7 24h34 M15 11v8 M11 15h8 " + circle(32, 15, 2.6) + "M12 35c0 -4 3 -6 7 -6c0 4 -3 6 -7 6z M32 28c2 2 3 4 3 5a3 3 0 0 1 -6 0c0 -1 1 -3 3 -5z",
	"totgeglaubte":     "M24 5c4 7 11 11 11 20a11 11 0 0 1 -22 0c0 -5 3 -9 5 -11c0 4 2 7 4 7c-1 -5 0 -11 2 -16z M24 41c-3 0 -5 -2 -5 -5c0 -3 3 -5 5 -8c2 3 5 5 5 8c0 3 -2 5 -5 5z",
	"inventar":         "M26 6h16v16L22 42L6 26z M17 27l8 -8 M21 31l8 -8 " + circle(35, 13, 2.2),
	"sommermaerchen":   circle(24, 24, 8) + rays(24, 24, 11.5, 19.5, 8, 0) + rays(24, 24, 11.5, 15.5, 8, 22.5),
	"nachtschwaermer":  "M28 12A15 15 0 1 0 34 35A12 12 0 0 1 28 12z " + star(38, 10, 4.5) + star(42, 24, 2.8),
	"zapfenstreich":    circle(24, 24, 17) + "M24 14v10l7 4 M24 9v2 M24 37v2 M9 24h2 M37 24h2",
	"stockerl":         "M5 40V28h12v12 M17 40V19h14v21 M31 40V31h12v9 M3 40h42 " + star(24, 10, 5.5),
	"randvoll":         mug + "M10 15h20 M9 12c0 -3 3 -4 5 -2c1 -3 5 -3 6 0c1 -3 5 -3 6 0c2 -2 5 -1 5 2 M15 21v12 M20 19v16 M25 22v10",
	"nieImKeller":      "M9 34a15 15 0 0 1 30 0 M7 34h4 M37 34h4 M24 19v-4 M13.4 23.4l-2.8 -2.8 M34.6 23.4l2.8 -2.8 M24 34l8 -9 M5 40h38 " + circle(24, 34, 2.2),
	"goldenerDeckel":   coaster + circle(24, 24, 14) + star(24, 24.5, 8.5),
	"denkmal":          "M9 36h30v5H9z M12 31h24v5H12z " + circle(22, 8, 3.2) + "M22 11.5v10 M22 21.5l-4.5 9.5 M22 21.5l4.5 9.5 M22 15l-6.5 5 M22 14l7 -7 M28 1h6v7h-6z M34 2.5h2v4h-2",
	"schaumkrone":      mug + "M7 13c-2 -5 3 -8 6 -6c1 -5 8 -6 10 -1c2 -4 9 -3 9 2c3 0 4 4 1 5 M13 13v6a1.5 1.5 0 0 0 3 0v-3 M18 24v10 M23 22v13 M27 25v7",
	"eisbaer":          snowflake() + circle(24, 24, 3),
	"fruehling":        "M24 26c-6 0 -9 -5 -9 -11l4 3 5 -6 5 6 4 -3c0 6 -3 11 -9 11z M24 26v15 M24 37c-4 -1 -7 -4 -8 -8 M24 34c4 -1 7 -4 8 -7 M12 41h24",
	"herbst":           "M24 5l4 9 7 -3 -2 8 7 2 -7 6 2 6 -8 -3 -3 8 -3 -8 -8 3 2 -6 -7 -6 7 -2 -2 -8 7 3z M24 33v10",
	"vierGewinnt":      "M5 5h38v38H5z " + circle(12, 36, 4.2) + circle(20, 28, 4.2) + circle(28, 20, 4.2) + circle(36, 12, 4.2),
	"mohikaner":        circle(24, 11, 4) + "M24 15v13 M24 19l-7 6 M24 19l7 6 M24 28l-5 12 M24 28l5 12 M26 7l5 -6 M8 41h32",
	"retter":           circle(24, 24, 17) + circle(24, 24, 8.5) + "M24 7v8.5 M24 32.5v8.5 M7 24h8.5 M32.5 24h8.5",
	"pause":            "M6 12h7v24h-7z M17 12h7v24h-7z M29 12l14 12 -14 12z",
	"pendler":          "M24 4v3 M24 7L13 33 " + circle(12, 36, 5) + "M24 7L35 33 M7 41a22 22 0 0 0 34 0 M20 4h8",
	"tabellenfuehrer":  "M14 6h20v11a10 10 0 0 1 -20 0z M14 9h-5a5 5 0 0 0 5 9 M34 9h5a5 5 0 0 1 -5 9 M24 27v7 M16 41h16v-7H16z M21 12h4v9",
	"titelverteidiger": "M24 4l16 6v11c0 11 -7 18 -16 22c-9 -4 -16 -11 -16 -22V10z " + star(17, 22, 5) + star(31, 22, 5),
	"urgestein":        "M3 41l12 -22 7 10 7 -16 16 28z M15 19l3 6 M29 13l3 8 M3 41h42",
	"hundertschaft":    "M5 20h38v21H5z M5 27h38 M11 20v-9 M17 20v-9 M23 20v-9 M29 20v-9 M35 20v-9 M9 11h4 M15 11h4 M21 11h4 M27 11h4 M33 11h4",
}

// snowflake: sechs Arme mit je zwei Ästen.
func snowflake() string {
	var b strings.Builder
	for k := range 6 {
		a := float64(k*60-90) * math.Pi / 180
		fmt.Fprintf(&b, "M24 24L%s %s ", n(24+17*math.Cos(a)), n(24+17*math.Sin(a)))
		bx, by := 24+11*math.Cos(a), 24+11*math.Sin(a)
		for _, side := range []float64{-1, 1} {
			br := a + side*0.75
			fmt.Fprintf(&b, "M%s %sL%s %s ", n(bx), n(by), n(bx+5*math.Cos(br)), n(by+5*math.Sin(br)))
		}
	}
	return b.String()
}

// palettes: Himmel (oben) und Grundton der Hügel je Abzeichen.
var palettes = map[string][2]string{
	"strichliste": {"#f3c98b", "#c98a4a"}, "weste": {"#bfe3ff", "#6fa8dc"}, "sitzfleisch": {"#ffd7a8", "#e39a5b"},
	"letzteRunde": {"#1b2457", "#5b2a6e"}, "viererbande": {"#ffcf5a", "#e08a1e"}, "halbe": {"#fde3a7", "#f1a33c"},
	"vollmond": {"#0d1440", "#2c1a5c"}, "ozapft": {"#dff0ff", "#7aa7d9"}, "totgeglaubte": {"#2a0a12", "#7a1a12"},
	"biergarten": {"#8fd3ff", "#5fae4e"}, "zweiteLuft": {"#a8f0e6", "#3fb3c9"}, "vollerDeckel": {"#f7d9a8", "#d18f4c"},
	"gutEingeschenkt": {"#ffe08a", "#e8901e"}, "mondsuechtig": {"#1a1040", "#4a2a7a"}, "hochsaison": {"#ffb36b", "#e2552b"},
	"stammplatz": {"#e9b98a", "#9a5a2e"}, "vierJahreszeiten": {"#cfe4f7", "#7aa7d9"}, "zapfenstreich": {"#ff9a5a", "#3a1a5c"},
	"inventar": {"#e8dcc4", "#bfa982"}, "sommermaerchen": {"#ffe9a0", "#ff9a3d"}, "nachtschwaermer": {"#070b2a", "#2a1450"},
	"stockerl": {"#3a1a6b", "#1a0d3a"}, "randvoll": {"#ffd36b", "#e07a12"}, "nieImKeller": {"#c9f5c9", "#3fae6a"},
	"goldenerDeckel": {"#fff1b8", "#d9a520"}, "denkmal": {"#bfe6ff", "#c9a27a"}, "schaumkrone": {"#2a0a3a", "#8a1a5a"},
	"eisbaer": {"#dff1ff", "#7fb3e0"}, "fruehling": {"#e6f8d8", "#7cc46a"}, "herbst": {"#ffd9a8", "#c9642a"},
	"vierGewinnt": {"#d8e4ff", "#3a62c9"}, "mohikaner": {"#2a1a3a", "#5a2a6a"}, "retter": {"#cfefff", "#2f7fb5"},
	"pause": {"#f0e6ff", "#8a6ad1"}, "pendler": {"#fff0d0", "#b88a3a"}, "tabellenfuehrer": {"#fff1b8", "#d9a520"},
	"titelverteidiger": {"#ffd6d6", "#a83240"}, "urgestein": {"#e6e1d8", "#7d7266"}, "hundertschaft": {"#ffe7b0", "#a8641f"},
}

// frame ist der Garnrahmen einer Stufe.
type frame struct {
	border, thread, ribbon, starFill string
	secondRing, laurel               bool
}

var frames = map[achievements.Tier]frame{
	achievements.Bronze:    {border: "#8a5a36", thread: "#f0d2a8", ribbon: "#5a3218", starFill: "#ffd447"},
	achievements.Silver:    {border: "#5b6573", thread: "#eef2f6", ribbon: "#2f3a48", starFill: "#ffd447", secondRing: true},
	achievements.Gold:      {border: "#b8860b", thread: "#ffe27a", ribbon: "#7a1a2a", starFill: "#ffd447", secondRing: true},
	achievements.Legendary: {border: "#7a1a2a", thread: "#ffd447", ribbon: "#d9a520", starFill: "#7a1a2a", secondRing: true, laurel: true},
}

// TierColor ist die Garnfarbe einer Stufe – für Beschriftungen neben dem
// Aufnäher.
func TierColor(t achievements.Tier) string { return frames[t].border }

func rgb(hex string) [3]float64 {
	var c [3]float64
	for i := range 3 {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(v)
	}
	return c
}

// mix mischt a mit b zum Anteil t (0 = a, 1 = b).
func mix(a, b string, t float64) string {
	x, y := rgb(a), rgb(b)
	var out strings.Builder
	out.WriteString("#")
	for i := range 3 {
		fmt.Fprintf(&out, "%02x", int(math.Round(x[i]+(y[i]-x[i])*t)))
	}
	return out.String()
}

func luminance(hex string) float64 {
	c := rgb(hex)
	return (0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]) / 255
}

// laurel sind die Lorbeerblätter rings um den Aufnäher (nur Legendär).
func laurel() string {
	var b strings.Builder
	for side, span := range [][2]float64{{118, 236}, {-56, 62}} {
		dir := -1.0
		if side == 1 {
			dir = 1
		}
		for k := range 9 {
			a := (span[0] + (span[1]-span[0])*float64(k)/8) * math.Pi / 180
			px, py := 60+52*math.Cos(a), 56+52*math.Sin(a)
			tx, ty := -math.Sin(a)*dir, math.Cos(a)*dir
			nx, ny := math.Cos(a), math.Sin(a)
			const length, width = 5.5, 2.6
			p0 := n(px-tx*length) + " " + n(py-ty*length)
			p1 := n(px+tx*length) + " " + n(py+ty*length)
			fmt.Fprintf(&b, "M%sQ%s %s %sQ%s %s %sZ ", p0, n(px+nx*width), n(py+ny*width), p1, n(px-nx*width), n(py-ny*width), p0)
		}
	}
	return b.String()
}

var laurelPath = laurel()

// stars sind die Sterne auf dem Band, mittig verteilt.
func stars(count int) string {
	var b strings.Builder
	for i := range count {
		b.WriteString(star(60+(float64(i)-float64(count-1)/2)*13, 102.5, 5))
	}
	return b.String()
}

// SVG zeichnet das Abzeichen id in Stufe tier. uid macht die internen IDs
// (Clip, Filter) eindeutig, wenn dasselbe Abzeichen mehrfach auf einer Seite
// steht. size ist die Breite in Pixeln (Höhe folgt dem Seitenverhältnis).
func SVG(id string, tier achievements.Tier, uid string, size int) string {
	motif, ok := motifs[id]
	pal, okp := palettes[id]
	if !ok || !okp {
		motif, pal = circle(24, 24, 16), [2]string{"#e6e0d8", "#a89a8a"}
	}
	fr := frames[tier]
	sky, base := pal[0], pal[1]
	dark := luminance(sky) < 0.3
	skyT, silhouette, cut := 0.35, mix(base, "#000000", 0.62), mix(base, "#ffffff", 0.6)
	if dark {
		skyT, silhouette, cut = 0.08, mix(base, "#ffffff", 0.85), mix(base, "#000000", 0.3)
	}
	p0 := mix(sky, "#ffffff", skyT)
	p1, p2, p3 := mix(base, "#ffffff", 0.55), mix(base, "#ffffff", 0.2), mix(base, "#000000", 0.2)

	clip, sh1, sh2 := "bc-"+uid, "bp-"+uid, "bq-"+uid
	h := size * 124 / 120
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="badge-svg" viewBox="0 0 120 124" width="%d" height="%d" aria-hidden="true" focusable="false">`, size, h)
	fmt.Fprintf(&b, `<defs><clipPath id="%s"><circle cx="60" cy="56" r="38"/></clipPath>`, clip)
	fmt.Fprintf(&b, `<filter id="%s" x="-10%%" y="-20%%" width="120%%" height="140%%"><feDropShadow dx="0" dy="-1.4" stdDeviation="1.3" flood-color="#000" flood-opacity="0.35"/></filter>`, sh1)
	fmt.Fprintf(&b, `<filter id="%s" x="-20%%" y="-20%%" width="140%%" height="140%%"><feDropShadow dx="0.8" dy="1.6" stdDeviation="1.2" flood-color="#000" flood-opacity="0.4"/></filter></defs>`, sh2)
	if fr.laurel {
		fmt.Fprintf(&b, `<path d="%s" fill="#d9a520" stroke="#8a6a14" stroke-width="0.6"/>`, laurelPath)
	}
	fmt.Fprintf(&b, `<circle cx="60" cy="56" r="46" fill="%s"/>`, fr.border)
	b.WriteString(`<circle cx="60" cy="56" r="45.2" fill="none" stroke="#000" stroke-opacity="0.28" stroke-width="1.6"/>`)
	fmt.Fprintf(&b, `<circle cx="60" cy="56" r="43" fill="none" stroke="%s" stroke-width="1.3" stroke-dasharray="2.2 1.5"/>`, fr.thread)
	if fr.secondRing {
		fmt.Fprintf(&b, `<circle cx="60" cy="56" r="40.6" fill="none" stroke="%s" stroke-width="1.1" stroke-dasharray="1.8 1.4"/>`, fr.thread)
	}
	fmt.Fprintf(&b, `<g clip-path="url(#%s)"><g transform="translate(22 18) scale(0.76)">`, clip)
	fmt.Fprintf(&b, `<rect width="100" height="100" fill="%s"/>`, p0)
	fmt.Fprintf(&b, `<circle cx="74" cy="22" r="11" fill="%s" filter="url(#%s)"/>`, p1, sh2)
	fmt.Fprintf(&b, `<path d="M0 58Q20 46 42 56T80 50T100 54V100H0Z" fill="%s" filter="url(#%s)"/>`, p1, sh1)
	fmt.Fprintf(&b, `<path d="M0 72Q24 62 50 72T100 66V100H0Z" fill="%s" filter="url(#%s)"/>`, p2, sh1)
	fmt.Fprintf(&b, `<path d="M0 86Q30 76 60 86T100 82V100H0Z" fill="%s" filter="url(#%s)"/>`, p3, sh1)
	fmt.Fprintf(&b, `<path d="%s" transform="translate(20 20) scale(1.25)" fill="%s" fill-rule="evenodd" stroke="%s" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" filter="url(#%s)"/>`, motif, silhouette, silhouette, sh2)
	fmt.Fprintf(&b, `<path d="%s" transform="translate(20 20) scale(1.25)" fill="none" stroke="%s" stroke-width="0.9" stroke-linecap="round" stroke-linejoin="round"/>`, motif, cut)
	b.WriteString(`</g></g><circle cx="60" cy="56" r="38" fill="none" stroke="#000" stroke-opacity="0.25" stroke-width="1"/>`)
	fmt.Fprintf(&b, `<path d="M12 92H108L101 102L108 112H12L19 102Z" fill="%s" stroke="#000" stroke-opacity="0.3" stroke-width="0.8" stroke-linejoin="round"/>`, fr.ribbon)
	fmt.Fprintf(&b, `<path d="M18 95H102 M18 109H102" stroke="%s" stroke-width="0.8" stroke-dasharray="1.6 1.2" opacity="0.8"/>`, fr.thread)
	fmt.Fprintf(&b, `<path d="%s" fill="%s"/>`, stars(tier.Stars()), fr.starFill)
	b.WriteString(`</svg>`)
	return b.String()
}

// Badge ist SVG als templ-Komponente. Das SVG enthält nur Konstanten und
// Zahlen, daher kein Escaping-Risiko; uid kommt aus dem Code (ID + Zähler).
func Badge(id string, tier achievements.Tier, uid string, size int) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, SVG(id, tier, safeUID(uid), size))
		return err
	})
}

// safeUID lässt nur Zeichen durch, die in einer SVG-ID unbedenklich sind.
func safeUID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
