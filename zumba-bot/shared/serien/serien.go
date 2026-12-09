// Package serien findet die Rekord-Serien eines Stammtischjahres: die
// längste Folge besuchter Donnerstage und die längste Folge von Absagen, je
// mit wem und wann. Wochenreport, „statistik“ und Jahresbericht zeigen sie
// als Highlights – die laufende Serie steht ohnehin je Mitglied in der
// Tabelle.
//
// Gezählt wird wie in der Rangliste (shared/store/queries/leaderboard.sql):
// Donnerstage ab dem effektiven Start des Mitglieds bis zum Stichtag,
// Sperrtage zählen nicht und unterbrechen auch keine Serie; anwesend ist,
// wer nicht abgesagt hat. Die Eingabe ist dieselbe wie für die Strafen
// (penalty.Input, auf das Stammtischjahr begrenzt).
package serien

import (
	"fmt"
	"slices"
	"time"

	"github.com/michael/zumba-shared/domain"
	"github.com/michael/zumba-shared/penalty"
)

// Lauf ist eine Serie eines Mitglieds: Laenge Donnerstage von Von bis Bis
// (beide gezählt). Laeuft: sie reicht bis zum letzten gezählten Donnerstag,
// ist also noch nicht vorbei.
type Lauf struct {
	UserID string
	Name   string
	Laenge int
	Von    time.Time
	Bis    time.Time
	Laeuft bool
}

// Rekorde sind die längsten Serien des Jahres: Da = anwesend in Folge, Weg =
// abgesagt in Folge. Bei Gleichstand stehen alle Rekordhalter drin
// (chronologisch nach Beginn); je Mitglied höchstens ein Lauf (der jüngste
// seiner längsten). Leer, wenn es keine solche Serie gab.
//
// JeMitglied hält dazu für jedes Mitglied (Schlüssel UserID) seine eigene
// längste Serie in beide Richtungen – für die Tabelle des Jahresberichts.
type Rekorde struct {
	Da         []Lauf
	Weg        []Lauf
	JeMitglied map[string]Bestwerte
}

// Bestwerte sind die längsten Serien eines Mitglieds im Jahr: Da = anwesend
// in Folge, Weg = abgesagt in Folge (0 = nie).
type Bestwerte struct {
	Da  int
	Weg int
}

// Finde berechnet die Rekorde bis einschließlich bis (Tagesbasis). bis
// sollte höchstens heute sein – spätere Donnerstage zählten sonst als
// besucht.
func Finde(in penalty.Input, bis time.Time) Rekorde {
	ende := domain.DateOnly(bis)
	gesperrt := map[time.Time]bool{}
	for _, d := range in.Excluded {
		gesperrt[domain.DateOnly(d)] = true
	}

	r := Rekorde{JeMitglied: make(map[string]Bestwerte, len(in.Users))}
	for _, u := range in.Users {
		weg := map[time.Time]bool{}
		for _, d := range u.Absences {
			weg[domain.DateOnly(d)] = true
		}
		da, ab := laengste(u, donnerstage(u.EffectiveStart, ende, gesperrt), weg)
		r.Da = rekord(r.Da, da)
		r.Weg = rekord(r.Weg, ab)
		r.JeMitglied[u.UserID] = Bestwerte{Da: da.Laenge, Weg: ab.Laenge}
	}
	sortiere := func(l []Lauf) {
		slices.SortStableFunc(l, func(a, b Lauf) int { return a.Von.Compare(b.Von) })
	}
	sortiere(r.Da)
	sortiere(r.Weg)
	return r
}

// donnerstage sind die gezählten Donnerstage von start bis ende.
func donnerstage(start, ende time.Time, gesperrt map[time.Time]bool) []time.Time {
	d := domain.DateOnly(start)
	d = d.AddDate(0, 0, (int(time.Thursday)-int(d.Weekday())+7)%7)
	var out []time.Time
	for ; !d.After(ende); d = d.AddDate(0, 0, 7) {
		if !gesperrt[d] {
			out = append(out, d)
		}
	}
	return out
}

// laengste liefert den jüngsten längsten Anwesenheits- und Abwesenheitslauf
// eines Mitglieds (Laenge 0 = keiner).
func laengste(u penalty.UserData, tage []time.Time, weg map[time.Time]bool) (da, ab Lauf) {
	da = Lauf{UserID: u.UserID, Name: u.Name}
	ab = Lauf{UserID: u.UserID, Name: u.Name}
	for i := 0; i < len(tage); {
		fehlt := weg[tage[i]]
		j := i
		for j+1 < len(tage) && weg[tage[j+1]] == fehlt {
			j++
		}
		l := Lauf{UserID: u.UserID, Name: u.Name, Laenge: j - i + 1, Von: tage[i], Bis: tage[j], Laeuft: j == len(tage)-1}
		ziel := &da
		if fehlt {
			ziel = &ab
		}
		if l.Laenge >= ziel.Laenge { // ">=": bei gleicher Länge der jüngere
			*ziel = l
		}
		i = j + 1
	}
	return da, ab
}

// rekord nimmt l in die Liste der Rekordhalter auf, wenn er mindestens so
// lang ist wie der bisherige Rekord.
func rekord(liste []Lauf, l Lauf) []Lauf {
	if l.Laenge == 0 {
		return liste
	}
	switch {
	case len(liste) == 0 || l.Laenge > liste[0].Laenge:
		return []Lauf{l}
	case l.Laenge == liste[0].Laenge:
		return append(liste, l)
	}
	return liste
}

// Zeitraum ist der Zeitraum eines Laufs, kurz und eindeutig über den
// Jahreswechsel: "12.3.–11.6.26", "4.12.25–8.1.26", laufend "seit 12.3.26".
func (l Lauf) Zeitraum() string {
	jahr := func(t time.Time) string { return fmt.Sprintf("%02d", t.Year()%100) }
	tag := func(t time.Time) string { return fmt.Sprintf("%d.%d.", t.Day(), int(t.Month())) }
	if l.Laeuft {
		return "seit " + tag(l.Von) + jahr(l.Von)
	}
	if l.Laenge == 1 {
		return tag(l.Von) + jahr(l.Von)
	}
	von := tag(l.Von)
	if l.Von.Year() != l.Bis.Year() {
		von += jahr(l.Von)
	}
	return von + "–" + tag(l.Bis) + jahr(l.Bis)
}
