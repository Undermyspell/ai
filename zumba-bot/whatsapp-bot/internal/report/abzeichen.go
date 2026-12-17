package report

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/michael/zumba-shared/achievements"
	"github.com/michael/zumba-shared/badges"
)

// Abzeichen im Wochenreport: der Block „Neu freigeschaltet“ zwischen
// Rangliste und Strafen und je Mitglied kleine Aufnäher hinter dem Namen –
// beides nur in der Woche, in der das Abzeichen erreicht wurde. Welche das
// sind, liefert achievements.NewSince (Stand heute minus Stand vor einer
// Woche); der Bot speichert dafür nichts.
//
// Jedes Design bettet den Block in die Hülle seines Strafen-Blocks ein (gleiche
// Klasse, gleiche Überschrift-Klasse) – so passt er sich ohne eigenes Styling
// an. Die Zeilen und Mini-Aufnäher kommen aus den gemeinsamen Bausteinen
// unten (abzStyle, abzZeilen); TestCardStylesShowUnlocks prüft, dass jedes
// Design sie einbindet.

// maxAbzZeilen: mehr Zeilen fasst der Block je Mitglied zusammen (Jahresstart,
// Monatsende).
const maxAbzZeilen = 8

// maxMini: so viele Mini-Aufnäher hinter einem Namen, der Rest als „+n“.
const maxMini = 3

const abzPartials = `{{define "abzStyle"}}<style>
.abz .abz-row{display:flex;align-items:center;gap:12px;padding:5px 6px;border-top:1px solid color-mix(in srgb,currentColor 16%,transparent)}
.abz .abz-row:first-of-type{border-top:0}
.abz .abz-row svg{flex:none;filter:drop-shadow(0 2px 2px rgba(0,0,0,.3))}
.abz .abz-wer{font-weight:700;min-width:96px}
.abz .abz-was{flex:1;display:grid;line-height:1.15;text-align:left}
.abz .abz-was small{opacity:.72;font-size:.78em}
.abz .abz-st{letter-spacing:2px;white-space:nowrap}
.abz .abz-row.leg{background:linear-gradient(90deg,rgba(217,165,32,.3),rgba(217,165,32,.08));border-radius:8px;border-top:0;margin:2px 0}
.abz-mini{display:inline-flex;gap:2px;vertical-align:middle;margin-left:6px;font-size:.7em;align-items:center}
.abz-mini svg{display:block}
</style>{{end}}{{define "abzZeilen"}}{{range .Neu}}<div class="abz-row{{if .Legendaer}} leg{{end}}">{{.SVG}}<span class="abz-wer">{{.Wer}}</span><span class="abz-was"><b>{{.Name}}{{if .Legendaer}} · Legendär{{end}}</b><small>{{.Bedingung}}</small></span><span class="abz-st">{{.Sterne}}</span></div>{{end}}{{end}}`

// cardAbzeichen ist eine Zeile des Blocks „Neu freigeschaltet“.
type cardAbzeichen struct {
	SVG       template.HTML
	Wer       string
	Name      string
	Bedingung string
	Sterne    string
	Legendaer bool
}

// svg ist der Aufnäher als HTML. Er besteht nur aus Konstanten und Zahlen
// (shared/badges), daher unbedenklich.
func svg(id string, tier achievements.Tier, uid string, size int) template.HTML {
	return template.HTML(badges.SVG(id, tier, badges.SafeUID(uid), size)) // #nosec G203 – nur Konstanten
}

// cardNeu baut die Zeilen des Blocks und die Mini-Aufnäher je Mitglied
// (Schlüssel: Name wie in der Rangliste). names ordnet MemberID → Name zu.
func cardNeu(neu []achievements.Unlock, names map[string]string) ([]cardAbzeichen, map[string]template.HTML) {
	if len(neu) == 0 {
		return nil, nil
	}
	mini := map[string][]achievements.Unlock{}
	var order []string
	for _, u := range neu {
		if _, ok := mini[u.MemberID]; !ok {
			order = append(order, u.MemberID)
		}
		mini[u.MemberID] = append(mini[u.MemberID], u)
	}
	marks := map[string]template.HTML{}
	for _, id := range order {
		var b strings.Builder
		b.WriteString(`<span class="abz-mini">`)
		for i, u := range mini[id] {
			if i == maxMini {
				fmt.Fprintf(&b, "+%d", len(mini[id])-maxMini)
				break
			}
			b.WriteString(string(svg(u.ID, u.Tier, fmt.Sprintf("m-%s-%s", id, u.ID), 24)))
		}
		b.WriteString(`</span>`)
		marks[names[id]] = template.HTML(b.String()) // #nosec G203 – nur SVG aus Konstanten
	}

	var rows []cardAbzeichen
	if len(neu) <= maxAbzZeilen {
		for _, u := range neu {
			rows = append(rows, cardAbzeichen{
				SVG: svg(u.ID, u.Tier, "z-"+u.MemberID+"-"+u.ID, 58), Wer: names[u.MemberID], Name: u.Name,
				Bedingung: u.Condition, Sterne: strings.Repeat("★", u.Tier.Stars()), Legendaer: u.Tier == achievements.Legendary,
			})
		}
		return rows, marks
	}
	// Zu viele für eine Zeile je Abzeichen: eine Zeile je Mitglied, das
	// seltenste vorn (neu ist schon nach Stufe sortiert).
	for _, id := range order {
		us := mini[id]
		top := us[0]
		var namen []string
		for _, u := range us {
			namen = append(namen, u.Name)
		}
		rows = append(rows, cardAbzeichen{
			SVG: svg(top.ID, top.Tier, "z-"+id+"-"+top.ID, 58), Wer: names[id], Name: strings.Join(namen, ", "),
			Bedingung: fmt.Sprintf("%d neue Abzeichen", len(us)), Sterne: strings.Repeat("★", top.Tier.Stars()),
			Legendaer: top.Tier == achievements.Legendary,
		})
		if len(us) == 1 {
			rows[len(rows)-1].Bedingung = top.Condition
		}
	}
	return rows, marks
}

// AbzeichenBlock ist der Text-Block „Neu freigeschaltet“ für den
// Wochenreport ohne Bild; leer, wenn es nichts Neues gibt.
func AbzeichenBlock(neu []achievements.Unlock, names map[string]string) string {
	if len(neu) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("── 🏅 *NEU FREIGESCHALTET* ──\n")
	for _, u := range neu {
		mark := "•"
		if u.Tier == achievements.Legendary {
			mark = "🏆"
		}
		fmt.Fprintf(&b, "\n%s %s – *%s* (%s %s)", mark, names[u.MemberID], u.Name, u.Tier.Label(), strings.Repeat("★", u.Tier.Stars()))
	}
	return b.String()
}
