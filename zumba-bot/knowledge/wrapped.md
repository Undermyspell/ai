# Wrapped — fachliche Beschreibung

Der Jahresrückblick des Stammtischs, inspiriert von Spotify Wrapped: eine
mobile-first Slide-Show, die das Stammtisch-Jahr in Zahlen, Rankings, Awards
und Gossip erzählt. Zielgruppe: die Gruppe selbst, geteilt via WhatsApp.
Läuft im Cluster unter eigenem Hostnamen (siehe Staging-Values), Route `/2026`.

## Auswertungszeitraum

„Wrapped 2026" = **01.12.2025 – 30.11.2026**. Der Zeitraum steht nicht mehr im
Code, sondern in `public.seasons` (Label `2026`) — dieselbe Quelle, aus der
Bot und Admin-UI ihr Jahr beziehen. Fehlt die Zeile, greift ein fest
verdrahteter Fallback mit genau diesen Daten (`fallbackSeason2026`).

Zukünftige Donnerstage zählen nie mit (Kappung auf „heute") — die Seite ist
also unterjährig jederzeit aufrufbar und wächst mit. Sperrtage sind überall
herausgerechnet, Startdaten auf den Jahresstart geklemmt. Jeder Jahrgang ist
als eigenständiges Paket gedacht (2027 kommt als eigener Ordner neben 2026,
ersetzt es nicht) — nur der Zeitraum ist geteilt.

## Bedienung (Story-Mechanik)

- **Kein Autoplay** (seit 12/2026): jede Slide bleibt stehen, bis man
  weiterschaltet. Unten hüpft ein goldener Pfeil nach unten = weiter,
  darüber ein kleiner Pfeil nach oben = zurück (auf der ersten bzw. letzten
  Slide ausgeblendet). Fortschritt oben als ein Segment je Slide.
- Der Seitenwechsel läuft senkrecht wie der Pfeil: weiter = die alte Slide
  sinkt nach unten weg, die neue kommt von oben; zurück umgekehrt. Auch die
  Inhalte einer Slide kommen von oben herein.
- Außerdem: Tippen rechts = weiter, **links = zurück**, waagerecht wischen
  (senkrecht scrollt lange Slides), Pfeiltasten am Desktop.
- Reduzierte Bewegung des Betriebssystems wird respektiert (Animationen aus).

## Gestaltung

Seit 12/2026 im **Gala-Stil des Jahresberichts** („Jahresstatistik“):
Bordeaux und Gold (wie das Jahresbericht-Design „Gala Bordeaux“, seit 08.12.2026;
vorher Schwarz und Gold), Art-déco-Rahmen mit Rauten um die ganze Story, feine
Goldstrahlen hinter jeder Slide, Playfair Display für Titel, Anton für Zahlen,
Jost für Text. Ein Nacht-Look ohne Hell/Dunkel-Umschalter. Inszeniert als Show:
große Zahlen, gestaffelte Auftritte, Goldregen im Finale. Die Kapitel tragen
Töne aus der Gala-Palette – Gold, Hellgold, Saphir (kühl, „weg“), Smaragd,
Rubin, Sekt.

**Plätze wie im Sport:** Gleichplatzierte teilen sich den Platz, danach
entfallen Plätze (1, 2, 2, **4**) – in der Rangliste (gleiche Quote und gleich
viele Anwesenheiten), bei den Donnerstagen (gleich viele am Tisch) und bei den
Top-Zahlern der Strafenkasse (gleicher Betrag). Dieselbe Regel wie in Bot und
Admin-UI.

## Die Slides (Stand 12/2026, 27 Stück)

1. **Intro** — Titel
2. **Jahreszahlen** — Donnerstage, Mitglieder, Zusagen, Absagen, Ø-Quote
   (animierte Zähler)
3. **Ranking** (Intro + 3 Slides) — alle 15 nach Anwesenheitsquote in
   Fünfergruppen (Plätze wie im Sport), mit Titel (z. B. „Stammtisch-König", „Der Spontane"),
   FunFact und Spruch pro Person
4. **Streaks** — Top 3 längste Anwesenheits- und Absage-Serien, mit Zeitraum
   **Serien-Zeitstrahl** — je Mitglied die längste Serie (Gold) und die
   längste Pause (Rubin) als Balken auf einer gemeinsamen Jahresachse mit
   Monatsmarken, dazu Länge und Zeitraum
5. **Ausreden-Forensik** — 📖 Romanautor (längste Absage), 🪨 Minimalist
   (kürzeste), 😂 Emoji-König (inkl. Lieblings-Emoji der Gruppe)
6. **Jahreskalender** — Heatmap: Anwesenheitsquote pro Monat (Farbe) +
   Absagenzahl, bester/schlechtester Monat. Die Monate kommen aus dem
   Stammtischjahr in `seasons` – 2026 sind das 13 (Dez ’25 bis Dez ’26)
7. **Muffel des Jahres** — ☀️ Sommermuffel (meiste Absagen Jun–Aug),
   ❄️ Wintermuffel (Dez–Feb)
   **Monatsanfang gegen Monatsende** — Quote und Ø am Tisch je Monatsabschnitt (1.–7.,
   8.–14., 15.–21., ab 22.); Überschrift vergleicht erste Woche und
   Monatsende. Dazu 💸 Monatsend-Sparer / 🤑 Monatsend-Spezl: größter
   Unterschied erste gegen letzte Woche je Mitglied (je mindestens 3
   Donnerstage, ab 15 Punkten – sonst bleibt der Platz leer)
8. **Legendärste / einsamste Donnerstage** — Top 3 und Flop 3 nach
    Anwesenden, mit Datum
9. **Volle Hütte** — wie oft waren ALLE da (mit Datumsliste; Empty-State,
    falls nie)
10. **Die Unzertrennlichen** (eigene Slide) — die fünf Paare, die am
    häufigsten gemeinsam am Tisch saßen, mit Anteil an den Donnerstagen, an
    denen beide schon dabei sein konnten
    **Dynamische Duos** — 👯 Absage-Zwillinge (meiste gemeinsame Fehltage),
    🔄 Wachablösung (viele Absagen, nie am selben Tag), 🏓 Ping-Pong-Duo
    (längste strikte Wechsel-Serie)
11. **Verdächtige Duos („Ermittlungsakte")** — 🧲 Magnet & Schreck (B fehlt
    auffällig oft, wenn A da ist), 🕵️ Alibi-Duo (gleicher Tag, gleiche
    Ausreden-Kategorie), 📋 Copy-Paste-Duo (wortgleiche Ausrede zweier
    Personen), ☠️ Todesduo (fehlen beide, bricht der Abend messbar ein)
    **Wer zieht wen mit?** — je Mitglied: wie viele andere im Schnitt am
    Tisch saßen, wenn es da war, gegen die Donnerstage, an denen es fehlte
    (ab Eintritt, je mindestens 3). Die Balken zeigen den Abstand zum
    Schnitt aller – in Ferienwochen fehlen viele gemeinsam, das rohe Plus
    ist deshalb fast immer positiv.
12. **Einsatz-Typen** — 🏛️ Dreamteam (bestes Trio), 🦸 Retter in der Not
    (kommt bei leerer Bude), 🐑 Mitläufer (kommt nur bei voller)
13. **KI-Zusammenfassung** — einer von drei vorformulierten Jahres-Absätzen
14. **Strafenkasse** (Intro + Slide) — Kassenstand mit Zähler,
    Maß-Umrechnung (5 €/Maß), Top-3-Zahler mit Einzelstrafen und Zeiträumen
    **Kassensturz** — Strafen plus Nachzahlung des Beitrags
    (`shared/beitrag`, wie im Jahresbericht: (gefehlt − da) × 2 €) als
    Gesamtsumme in € und Maß, Anteil der Strafen, die fünf größten Beiträge
15. **Awards** (Intro + zwei Slides) — erst die **Schmähpreise**, dann die
    **Ehrenpreise**. Jede Karte zeigt Gewinner *und* Wert („14 Donnerstage
    am Stück da", „50 € · 10 Maß"); bei Gleichstand teilen sich alle den
    Award, wie bei den Plätzen. Unter der Schwelle bleibt ein Preis leer
    statt an einen Zufallssieger zu gehen.
    - Ehrenpreise: 👑 Stammtisch-König (alle auf Platz 1), 🔥 Streak-Meister
      (längste Anwesenheitsserie), 🦅 Comeback des Jahres (längste beendete
      Absage-Serie ab 3 – nicht an das Phantom), 🌟 Rising Star (Quote
      2. vs. 1. Halbjahr, mindestens +10 Punkte), 💯 Der Perfektionist
      (meiste Kalendermonate ohne Absage; ein Monat zählt ab 3 Donnerstagen
      ab Eintritt, Preis ab 2 Monaten), ❄️ Der Wintersoldat (beste Quote
      Dez–Feb, ab 6 Winter-Donnerstagen und 50 %)
    - Schmähpreise: 👻 Phantom des Jahres (längste Absage-Serie ab 3),
      💸 Strafen-Champ (höchste Strafensumme), 📉 Absturz des Jahres
      (Quote 2. vs. 1. Halbjahr, mindestens −10 Punkte), 🎢 Der Unberechenbare
      (meiste getrennte Absage-Phasen, ab 3), 🧨 Der Spielverderber
      (wie oft jemand als Einziger fehlte – sonst wäre volle Hütte gewesen;
      gezählt wird nur, wer an dem Tag schon dabei war), 🏁 Der
      Endspurt-Verweigerer (meiste Absagen in den letzten 8 gezählten
      Donnerstagen, ab 4; nur wer an allen 8 schon dabei war), 🍾 Der
      FOMO-Kandidat (wie oft jemand bei den 10 vollsten Abenden fehlte, ab
      3; Gleichstand an der Grenze: früheres Datum zählt).
    - Seit 12/2026 abgeschafft: 🎨 Kreativster Absager und sein Ersatz
      📵 Absage-Weltmeister – die Ausreden-Kategorie „kreativ" trifft fast
      jeden, die meisten Absagen wiederholen nur die Rangliste.
    - Halbjahresvergleich zählt nur Donnerstage ab Eintritt und braucht je
      Halbjahr mindestens 4 – ein Späteinsteiger stürzt nicht ab, weil er
      im ersten Halbjahr noch gar nicht dabei war.
16. **Finale** — Goldregen + **„Als Bild teilen"**: ein Hochformat-Bild
    (1080×1920, für Status/Story) im Gala-Stil, aufgebaut wie Spotify
    Wrapped: Top 5 Stammtischler (mit Quote) und Top 5 Serien (längste
    Anwesenheits-Serie je Mitglied, mit Zeitraum) nebeneinander, darunter
    Absagen mit der häufigsten Ausrede, Kasse (Strafen + Nachzahlung),
    Donnerstage mit Ø-Quote und Besuche. Am Handy über den
    System-Share-Dialog, am Desktop als Download.

## Signal-Gates statt erfundener Stories

Jede „Gossip"-Karte hat eine Mindestschwelle (z. B. Ping-Pong erst ab 4
Wochen Wechsel, Todesduo nur wenn der Einbruch über den mechanischen
Zwei-Personen-Effekt hinausgeht, Rising Star nur ab +10 Punkten). Gibt es
kein echtes Signal, entfällt die Karte — und eine Slide ganz ohne Karten
wird gar nicht gezeigt. Lieber weniger Slides als erfundene Muster.

## Link-Vorschau (Open Graph)

Wird der Wrapped-Link geteilt, zeigt WhatsApp eine Karte wie bei Spotify
Wrapped: Bild, Titel („Stammtisch Wrapped 2026 🍻 · Jahresstatistik“) und
eine Beschreibung mit den Eckzahlen. Die Seite liefert dafür Open-Graph-Tags
mit absoluten Adressen des aktuellen Aufrufs (hinter dem Tunnel die
öffentliche https-Adresse, aus `X-Forwarded-Proto` und Host); auch der nackte
Tunnel-Link (`/`) zeigt die Seite direkt, ohne Weiterleitung.

Das Bild (`/2026/vorschau.jpg`, 1200×630, Gala-Stil: Emblem im Goldfächer,
„2026 · Jahresstatistik“, Donnerstage, Besuche, Kasse) zeichnet der
renderer-service (`RENDERER_URL`) einmal je Datenstand; als JPEG bleibt es
klein genug für WhatsApp. Namen stehen bewusst nicht drauf – die Vorschau soll
neugierig machen. Ohne Renderer verweist sie aufs Emblem. Die Bildadresse
trägt `?v=` mit den Zahlen, damit WhatsApp nach einer Änderung kein altes Bild
aus dem Cache zeigt.

## Datenquelle & Fallback

Rechnet live auf der `zumba`-Datenbank (read-only). Ohne DB-Verbindung
fällt die App **stillschweigend auf Mock-Daten** zurück (15 fiktive
Mitglieder, deterministisch) — gut für Entwicklung, aber: eine hübsche Seite
beweist keine echten Daten. Kontrolle über das Log („Connected to
PostgreSQL" vs. „Using mock data").

## Geplant

- **Personalisierung** (`?wer=…`): eigene „DEIN Jahr"-Sequenz pro Person —
  nächster größerer Schritt.
- **Wrapped 2027**: Timing-Auswertungen dank `created_at` (kurzfristigste
  Absage, Frühwarner vs. Last-Minute, Domino-Effekt).
