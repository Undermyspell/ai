# Admin-UI — fachliche Beschreibung

Die Pflege-Oberfläche für die Stammtisch-Daten. Zielgruppe: der Organisator
(eine Person). Erreichbar im Heimnetz, hinter einem Login.

## Login

Ein Benutzer (`admin`), ein Passwort. Ohne gültige Sitzung führt jeder Pfad
außer Login, Healthcheck und statischen Dateien auf die Anmeldeseite; nach dem
Anmelden geht es an der ursprünglich gewünschten Stelle weiter.

Die Sitzung steckt in einem signierten Cookie — HttpOnly (kein Zugriff aus
JavaScript), SameSite=Strict (wird bei Aufrufen von fremden Seiten nicht
mitgeschickt) und Secure (nur über https). Der Server hält keinen
Sitzungsspeicher; die Signatur macht das Cookie fälschungssicher, die
Laufzeit endet nach sieben Tagen. Weil das Cookie Secure ist, läuft die Seite
im Cluster über https (Traefik-Default-Zertifikat, der Browser warnt einmalig)
und http leitet dorthin um.

Passwort und Signatur-Schlüssel liegen als SealedSecret `admin-ui-secrets` im
Repo. Fehlt das Secret, startet der Pod nicht — lieber kein Admin-UI als
eines ohne Anmeldung. Lokal ist der Login aus, solange kein Passwort gesetzt
ist.

## Aufbau

Oben eine Bordeaux-Kopfleiste mit dem Stammtisch-Wappen und sechs Bereichen:
**Übersicht · Donnerstage · Runde · Kasse · Bot ▾ · Labor ▾**. Bereiche mit
mehreren Seiten zeigen diese als Reiter im Seitenkopf (Donnerstage: Übersicht,
Sperrtage, Stammtischjahre; Runde: Mitglieder, Abzeichen, Abzeichen erklärt; Bot: Bot-Test, Verlauf, Tisch-Erinnerung,
Bild-Designs, KI-Modell; Labor: Synthetics, Whatsapp, Manuell, ML-Test, Doku).
Bot und Labor klappen zusätzlich an der Kopfleiste ein Menü mit allen
Werkzeugen auf. Rechts daneben: Tunnel-Status (führt zu *Öffentlich*), das
Stammtischjahr, Mitgliedersuche, Hell/Dunkel und Abmelden.

Die Arbeitsfläche nutzt die volle Fensterbreite; am Handy wandern die Bereiche in
eine Leiste am unteren Rand (Start, Donnerstage, Runde, Kasse, Mehr).
Hell/Dunkel folgt der Systemeinstellung, bis man umschaltet; die Wahl merkt
sich der Browser.

## Was man damit macht

### Anwesenheiten korrigieren
Dashboard, Donnerstage (Kacheln + Matrix Mitglieder × Donnerstage) und
Mitglieder. Anwesenheit lässt sich überall pro Person/Tag umschalten – in der
Matrix, im Mitglieder-Verlauf und im Bottom-Sheet „Donnerstag bearbeiten", das
sich von jedem Donnerstag aus öffnet (Übersicht: „Absage eintragen“ am nächsten
Donnerstag; am Desktop zeigt *Donnerstage* den gewählten Tag rechts im Panel).
Fachlich heißt das: eine Absage-Zeile anlegen oder löschen (Anwesenheit per
Default, es gibt nur Absagen). Typische Fälle:
jemand hat mündlich abgesagt, jemand stand trotz Absage plötzlich da,
Bot hat eine Nachricht falsch klassifiziert.

Manuell angelegte Absagen tragen seit 08/2026 ebenfalls einen
`created_at`-Zeitpunkt (den Klick-Zeitpunkt — nicht den einer echten
WhatsApp-Absage; für Timing-Auswertungen entsprechend mit Vorsicht genießen).

### Sperrtage pflegen
Donnerstage, an denen kein Stammtisch stattfindet (Feiertage, Sommerpause).
Ein Jahreskalender zeigt alle Donnerstage des Stammtischjahres; Klick sperrt
bzw. gibt frei. Feiertage, die auf einen Donnerstag fallen, schlägt die Seite
vor. Nur Donnerstage sind zulässig — die Eingabe validiert das. Gesperrte Tage
verschwinden aus sämtlichen Auswertungen (Statistik, Strafen, Wrapped).

### Stammtischjahre pflegen (`/stammtischjahre`)
Zeigt alle Stammtischjahre mit Zeitraum, Zahl der Donnerstage und Status
(läuft / kommt / abgeschlossen) und ersetzt das Pflegen von `seasons` per SQL:

- **Beginn verschieben** — nur für ein Jahr, das noch nicht begonnen hat, und
  nur auf ein Datum in der Zukunft. Das Vorjahr endet automatisch am Tag
  davor, es entsteht weder Lücke noch Überlappung. Vergangene Grenzen sind
  fest, sonst änderten sich abgeschlossene Auswertungen und Strafen-Serien.
- **Nächstes Jahr anlegen** — schließt lückenlos an das letzte an und dauert
  ein Jahr. Erst möglich, wenn das letzte gepflegte Jahr läuft: so steht
  höchstens ein Jahr im Voraus fest. Ist das laufende Jahr das letzte, warnt
  die Seite, dass danach Bot und Admin-UI ohne Jahr dastehen.

Die Admin-UI zeigt Änderungen sofort, der Bot nach spätestens 10 Minuten
(Jahres-Cache). Löschen gibt es bewusst nicht.

### Abzeichen (`/abzeichen`)
41 Abzeichen (Achievements) je Mitglied und Stammtischjahr, in vier Stufen
Bronze, Silber, Gold, Legendär. Die Stufe richtet sich danach, wie viel vom
Jahr man da sein muss. Nur lesen, der Jahres-Umschalter wählt das Jahr.

- **`/abzeichen`** — alle Mitglieder mit Zahl der Abzeichen je Stufe und
  ihren drei seltensten, dazu das seltenste und häufigste Abzeichen des Jahres.
- **`/abzeichen/{userId}`** — alle Abzeichen eines Mitglieds: erreichte
  farbig mit Datum, offene ausgegraut mit Fortschritt, dazu wie viele es haben.
- **`/abzeichen/erklaert`** — Regeln, Stufen und alle Bedingungen.

Gezählt wird wie in der Rangliste. Zählungen, Serien, feste Termine und volle
Monate gelten sofort und bleiben; Quoten, Podest, „ohne Strafe“, „nie unter
50 %“ und „Zweite Luft“ werden erst am Jahresende vergeben, vorher heißt es
„auf Kurs“. Quote-Abzeichen erst ab 20 gezählten Donnerstagen. Manche Abzeichen
hängen an der ganzen Runde (schwächster Donnerstag, Retter, Tabellenführer ab
dem 10. Donnerstag), an den Sperrtagen (Nach der Pause) oder an früheren Jahren
(Titelverteidiger und Urgestein am Vorjahr, Hundertschaft über alle Jahre). Die
Ansicht `?ansicht=abzeichen` zeigt je Abzeichen, wer es hat. „Doch dabei!“
(erst ab-, dann zugesagt, aus `ml_messages`) und „Frühaufsteher“ (Absage vor 8 Uhr,
nur am Donnerstag selbst eingetragen) brauchen Daten, die erst ab Mitte 2026
vollständig sind. Neue Abzeichen kündigt der Wochenreport an
([whatsapp-bot.md](whatsapp-bot.md)). Die Regeln
stehen in `shared/achievements`, die Bilder (Aufnäher im Scherenschnitt-Stil, `shared/badges`:
ein Stern pro Stufe auf dem Band, ab Silber zweite Stichreihe, Gold mit
Goldfaden, Legendär mit Lorbeer) in `shared/badges` – Admin-UI und Bot nutzen sie.

### Strafen verwalten (`/strafen`)
Vollständige Strafenverwaltung, Regeln siehe [strafen.md](strafen.md):

- **No-Show-Strafen anlegen** (nicht abgemeldet und nicht erschienen,
  Default 50 €, Betrag frei wählbar).
- **Begleichen** — Strafe ist bezahlt. Wirkt zugleich als Reset-Punkt für
  laufende Fehltage-Serien.
- **Löschen** (soft) — Strafe war unberechtigt. Verschwindet aus allen
  Reports, bleibt aber als Reset-Marker bestehen.
- **Am Donnerstag fällig** — Vorschau für „was passiert nächsten
  Donnerstag?": die Strafenlage zum nächsten Donnerstag mit den schon
  eingetragenen Absagen, verglichen mit heute. Gespeichert wird dabei nichts.
  (Einen frei wählbaren Stichtag gibt es nur im Bot-Test beim Wochenreport.)

Wichtig: Fehltage-Strafen entstehen nie im Admin-UI — sie werden automatisch
vom Bot erkannt. Das UI zeigt auch erkannte, noch nicht persistierte
Kandidaten an.

### Bot-Test (`/bot-test`)
Spielwiese gegen den echten Bot ohne WhatsApp, als Chat-Simulation:

- **Szenario** — Statistik, Absage, Zusage, Wochenreport, Jahresbericht oder
  Tisch-Erinnerung. Die ersten drei schicken eine Beispielnachricht durch die
  komplette Verarbeitung, der Wochenreport löst den Donnerstagsreport aus
  (mit dem letzten Donnerstag des Stammtischjahres als Stichtag zeigt er den
  Jahresbericht), der **Jahresbericht** ruft `POST /yearly-report` am Bot auf:
  statt des Stichtags wählt man das **Stammtischjahr** (vorgewählt das
  jüngste abgeschlossene; gerechnet wird mit den Daten bis zu seinem letzten
  Donnerstag, beim laufenden Jahr bis heute), dazu Format (vorgewählt Bild) und
  Jahresbericht-Design („Wie live" = die Wahl auf *Bild-Designs*);
  die Tisch-Erinnerung die Bitte an den Wirt, unseren Tisch freizuhalten
  (`POST /wirt-reminder` am Bot). Bei ihr entfallen Ausgabe und Stichtag; in
  der Vorschau wird die eigene Nummer markiert, nicht der Wirt – als Namen
  zeigt WhatsApp die Markierung nur in der Testgruppe. Der Wirt
  selbst wird im Admin-UI nicht gepflegt – seine Nummer liegt als `WIRT_JID`
  im SealedSecret des Bots. Die Auswahl **Nachricht** bestimmt den Text:
  „Wie live" (was am Donnerstag rausginge), „Standard" (die feste Nachricht)
  oder „✨ Neu (KI)" – dann schreibt das Modell jetzt einen neuen Text. Unter
  einem neu geschriebenen Text steht **„Für heute übernehmen"** (bzw. „Für
  Do., 26.11."): er wird zum Entwurf des nächsten Versands, ersetzt den
  vorgenerierten und hebt eine Ablehnung auf. Dry-Run, „An mich" und
  „Testgruppe" gelten für alle drei.
- **Nachricht** — steht als Sprechblase im Chat und lässt sich direkt
  bearbeiten; darunter liegt das vollständige Webhook-JSON, ebenfalls frei
  editierbar (entfällt beim Wochenreport).
- **Ausgabe** — „💬 Nachricht" (Text, inkl. alternativer Statistik-Designs)
  oder „🖼️ Bild" (PNG-Karte mit Design-Auswahl). Entfällt bei
  Absage/Zusage, weil dort nur klassifiziert wird.
- **Versand** — Dry-Run, „An mich" (Vorschau an die eigene Nummer) oder
  „Testgruppe" (Vorschau in eine eigens angelegte WhatsApp-Gruppe, am Bot als
  `PREVIEW_GROUP_JID` hinterlegt), dazu ein optionaler Stichtag.

Danach antwortet der Bot im Chat (Antworttext bzw. Bild, bei Absage/Zusage
die Klassifikation samt DB-Wirkung), daneben zeigt ein Verarbeitungspfad,
welche Schritte gelaufen sind. Die Modi „An mich“ und „Testgruppe“
verschicken entsprechend Text oder Bild an die Testnummer bzw. in die
Testgruppe — nie an die Stammtisch-Gruppe.

### Verlauf (`/trace`)

Die Gruppen-Events der letzten drei Wochen (nur donnerstags), je Event der
Verarbeitungspfad als Graph und die Roh-Payload. **„Erneut verarbeiten"**
schickt ein Event nochmal durch den Bot (nach Rückfrage): gleiche Prüfungen,
es entscheidet die aktuelle Einstellung unter KI-Modell, eine erkannte
Ab-/Zusage gilt für den Tag der Nachricht. Gesendet wird nichts; für
„statistik" gibt es den Knopf nicht. Das Ergebnis steht direkt darunter, der
neue Durchlauf erscheint als eigener Eintrag (🔁) mit Verweis aufs Original.
Details: [whatsapp-bot → Nachverarbeitung](whatsapp-bot.md#nachverarbeitung).

### KI-Modell (`/ki-modell`)

Welches Modell die Gruppen-Nachrichten klassifiziert. Oben der Schalter
**„Wer entscheidet?"**: Gemini (LLM) oder das eigene Modell – Tabelle
`classifier_entscheider`, Standard Gemini, gilt ab der nächsten Nachricht.
Darunter der Weg einer Nachricht: bei Gemini Hauptmodell → bei Fehler
Fallback → Label, beim eigenen Modell Modell (mit Schwelle) → bei Ausfall
Gemini → Label; der jeweils andere läuft ohne Wirkung mit. Die Seitenspalte
„Eigenes Modell" zeigt, was der classifier-service gerade geladen hat (GET
`/info`): Name und Version, Merkmale, Gewichtung, Kopf, Schwelle, Trainingsdaten
und Testwerte, dazu die Übereinstimmung mit Gemini. Darunter je eine Karte
für Gemma 4 31B, Gemini 3.8 Flash und Gemini 3.5 Flash Lite mit den Knöpfen
„Als Hauptmodell" / „Als Fallback". Ein Klick schaltet sofort um (Tabelle
`classifier_models`), der Bot nimmt die Wahl ab der nächsten Nachricht. Das
Modell der jeweils anderen Rolle ist gesperrt – gleich gesetzt gäbe es keinen
Fallback. Jede Karte zeigt die Grenzen des kostenlosen Kontingents, die
Seitenspalte rechnet vor, ob es reicht: ein Donnerstag braucht etwa zehn
Aufrufe.

Eine eigene Karte **„Tisch-Erinnerung an den Wirt"** wählt das Modell, das
donnerstags um 10:00 den Text der Erinnerung schreibt – dieselbe Auswahl wie
beim Klassifizieren, aber ohne Gemma (also Gemini 3.8 Flash und Gemini 3.5
Flash Lite). Die Wahl ist unabhängig davon, welches Modell beim
Klassifizieren welche Rolle hat. Gespeichert in `wirt_settings`, gilt ab dem
nächsten Text. Antwortet das gewählte Modell nicht, springen Haupt- und
Fallback-Modell ein; liefert keines etwas Brauchbares, geht die
Standardnachricht raus. Die Kontingent-Rechnung bekommt dafür eine Zeile
„Tisch-Text" (bis zu vier Aufrufe je Lauf).

### Tisch-Erinnerung (`/tisch-erinnerung`)

Die wöchentliche Bitte an den Wirt, den Tisch freizuhalten (Ablauf und Regeln
siehe [whatsapp-bot.md](whatsapp-bot.md)). Den Text schreibt donnerstags um
10:00 ein Sprachmodell, um 16:00 geht er raus.

- **Nächste Erinnerung** — die Nachricht, wie der Wirt sie lesen wird, mit
  Kopf, Markierung („@Wirt") und Fußzeile. Vor 10:00 steht dort die
  Standardnachricht als Fallback, danach der KI-Text mit Modell und Uhrzeit.
- **Ablehnen** — für diesen Donnerstag geht stattdessen die Standardnachricht
  raus. Der abgelehnte Text bleibt durchgestrichen sichtbar, „Doch den
  KI-Text senden" nimmt die Ablehnung zurück. Wer nichts tut, lässt den Text
  durch. Ist kein Text entstanden, nennt die Seite den Grund.
- **Automatischer Versand** — An/Aus. Aus: donnerstags geht nichts an den
  Wirt, bis man wieder einschaltet.
- **Modell für den Text** — nur Anzeige; gewählt wird es unter *KI-Modell*.
- **Ablauf am Donnerstag** und **Verlauf** — was heute schon passiert ist und
  was an den letzten Donnerstagen rausging (KI-Text, Standard, abgelehnt).

Gespeichert wird in `wirt_settings` und `wirt_nachrichten`; der Bot liest
beides vor jedem Lauf. Gesperrt ist die Seite bei offenem Tunnel nicht –
nichts hier verschickt etwas. Einen neuen Text schreiben lassen und
übernehmen geht nur über den (dann gesperrten) Bot-Test.

### Bild-Designs (`/bild-designs`)

Welche Karte der Bot als Bild schickt. Oben der **nächste Wochenreport**
(Datum, welches Design kommt) mit einer Auswahl „Rotation" oder ein
bestimmtes Design – das gilt nur für diesen einen Donnerstag, die
Warteschlange rückt dann eine Woche nach hinten. Darunter die
**Warteschlange**: oben kommt am nächsten Donnerstag, jede Zeile zeigt ihr
Datum. Sortiert wird am Griff ⠿ per Drag & Drop (Maus und Finger) oder mit
↑/↓ auf dem Griff; Häkchen weg nimmt ein Design raus, ein Häkchen unter
„Nicht im Umlauf" stellt es hinten an. Jede Änderung speichert sofort. Nach
jedem Wochenreport wandert das gesendete Design ans Ende. Die Seitenspalte
zeigt den zuletzt gesendeten Report und die nächsten acht Donnerstage.
Gespeichert wird in `card_settings`; der Bot liest die Tabelle vor jeder
Karte. Wie beim KI-Modell gesperrt ist die Seite bei offenem Tunnel nicht –
Speichern verschickt nichts.

Die Karte **Jahresbericht** stellt Design (fünf festliche Designs, Standard
Feuerwerk) und Format (Bild/Text, Standard Bild) des Berichts ein, der am
letzten Donnerstag des Stammtischjahres statt des Wochenreports kommt; sie
nennt den Termin aus den gepflegten Stammtischjahren. In der Woche davor
zeigt die Karte „Nächster Wochenreport" den Jahresbericht und bietet keine
Einmal-Auswahl an; Vorschau und Warteschlange überspringen den Tag (das
oberste Design kommt eine Woche später).

### ML-Daten (`/ml-daten`)

Die Nachrichten fürs eigene Modell, je Quelle ein Reiter im Bereich Labor
(mit der Zahl offener Einträge; das Menü „Labor ▾" führt ebenfalls hin):

- **Synthetics** – generierte Nachrichten fürs Training
  (`ml_synthetic_messages`, befüllt vom Import-Skript; exakte Duplikate blockt
  der eindeutige `text_hash`). Unrealistische lassen sich verwerfen.
- **Whatsapp** – echte Gruppennachrichten, die der Bot bei jeder
  Klassifizierung mitschreibt (`ml_messages`), mit Gemini- und Modell-Label
  als Kontext. Das Testset.
- **Manuell** – selbst geschriebene Prüffälle von `/ml-test`
  (`ml_test_messages`).

Jede Zeile hat drei Label-Knöpfe (Zusage · Absage · invalid); ein Label lässt
sich jederzeit ändern. „Offen" heißt: in dieser Runde noch nicht von Hand
gelabelt (`labeled_at` leer) – ein Label aus einer früheren Prüfung steht
gestrichelt als Vorschlag dabei, geht also beim Neu-Labeln nicht verloren.
Filter nach Status, Label und Freitext. Whatsapp-Zeilen zeigen die
Modellversion und, wenn das eigene Modell entschieden hat, einen Hinweis darauf. „Gelabelte ausblenden" (Haken, der
Browser merkt ihn sich) lässt eine Zeile direkt nach dem Label verschwinden. Tastatur: Zeile anklicken, dann 1/2/3
(0 = verwerfen), ↑/↓ blättert, nach dem Label springt es zur nächsten Zeile.
Die frühere Seite `/ml-shadow` leitet auf den Whatsapp-Reiter um.

### ML-Test (`/ml-test`)

Nachricht eintippen → der classifier-service klassifiziert sie, sie landet als
Prüffall in `ml_test_messages`. Die Bewertung lässt sich jederzeit ändern.

### Öffentlich (`/public`)

Schaltet Wrapped und das Admin-UI über ngrok ins Internet — für den Moment, in
dem man den Wrapped-Link in die Gruppe schickt. Je Ziel eine Karte mit Zustand
(*nicht erreichbar · baut auf · öffentlich erreichbar · baut ab · Fehler*),
Adresse samt Kopierknopf und Laufzeit. Beim Einschalten wählt man
2, 8 oder 24 Stunden; danach schließt der Tunnel von selbst, spätestens nachts
um drei.

Neben „Kopieren" liegt **„📱 Aufs Handy"**: schickt die Adresse per WhatsApp an
die eigene Nummer — praktisch, wenn man am Rechner freischaltet und den Link
vom Telefon aus weitergeben will. Den Versand macht der whatsapp-bot
(`/notify`), dessen Empfänger fest auf der Vorschau-Nummer steht; aus dem
Admin-UI heraus ist die Gruppe darüber nicht erreichbar. Zwei Klicks
hintereinander werden gebremst (5 Sekunden), damit ein Doppelklick nicht zwei
Nachrichten schickt.

Für **Wrapped** ist die Nachricht zum Weiterleiten in die Gruppe gemacht: ein
kurzer Teaser („🍻 Stammtisch Wrapped ist da! …“), der Link auf eigener Zeile
und bis wann er gilt. Der Bot schickt sie mit Link-Vorschau, WhatsApp zeigt
also eine Karte mit dem Wrapped-Vorschaubild, Titel und Beschreibung – auch
nach dem Weiterleiten.

Die Seite fragt den Zustand laufend nach — alle 2 Sekunden, solange etwas auf-
oder abbaut, sonst gemächlicher. Der Aufbau dauert ein paar Sekunden, deshalb
gibt es die Zwischenzustände überhaupt.

Zwei Dinge, die dranhängen:

- **Bot-Test und ML-Test sind gesperrt, solange etwas offen ist** (im Menü
  ausgeblendet, Aufruf gibt 403). Der Preview-Modus des Bot-Tests schickt eine
  echte WhatsApp-Nachricht — das darf niemand auslösen, der zufällig auf der
  öffentlichen Adresse landet.
- **Der Login bremst Fehlversuche exponentiell** (0,5 s, 1 s, 2 s … bis 30 s,
  Rücksetzung nach erfolgreicher Anmeldung oder 15 Minuten Ruhe). Bewusst keine
  Sperre: die ließe sich von außen auslösen, um den Besitzer auszusperren.

Ohne `TUNNEL_URL` (kein ngrok im Cluster) zeigt die Seite nur einen Hinweis.

## Verhalten ohne Datenbank

Ist die DB nicht erreichbar, läuft das UI mit Mock-Daten weiter (nur
Ansicht, sinnvoll für UI-Entwicklung). Eine grün aussehende Seite beweist
also keine funktionierende DB-Anbindung.
