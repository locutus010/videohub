# Papierkorb und Mehrfachauswahl – Entwurf

Stand: 2026-12-28. Vom Nutzer freigegeben, ausdrücklich mit „Wiederherstellen“.

## Absicht

Beim Durchsehen der Sammlung aufräumen können, ohne auf dem Server Dateien zu suchen: mehrere
Videos auswählen, in den Papierkorb legen, dort prüfen, wiederherstellen oder endgültig löschen.

## Ziele

- **Mehrfachauswahl:** „Auswählen“ blendet Häkchen ein. Ein Klick auf eine Karte markiert, statt
  abzuspielen; Umschalt+Klick markiert einen Bereich; „Alle“ markiert alle Treffer der aktuellen
  Ansicht, auch noch nicht geladene. Ein Wechsel von Ansicht oder Filter leert die Auswahl.
- **In den Papierkorb:** Die Datei wandert in den Unterordner `.Trash` des Ordners, in dem sie liegt.
  Ohne Rückfrage, weil umkehrbar. Ist der Name dort belegt, wird nummeriert (`Film (2).mkv`).
- **Umschalter Bibliothek | Papierkorb:** behält Ordner, Favoriten usw. bei; unter „Alle“ erscheint
  der gesamte Papierkorb. Videos, die der Nutzer selbst in ein `.Trash` gelegt hat, erscheinen nach
  dem Einlesen ebenfalls. Abspielen geht auch aus dem Papierkorb.
- **Wiederherstellen:** zurück in den Ordner über `.Trash`, unter dem ursprünglichen Namen; ist der
  belegt, wird nummeriert.
- **Endgültig löschen:** nur aus `.Trash`, nur nach Rückfrage mit Anzahl und Gesamtgröße.
- Bewertung, Favorit, Tags, Position und Vorschau bleiben im Papierkorb erhalten und verschwinden
  erst beim endgültigen Löschen.
- Eine laufende HLS-Sitzung des betroffenen Videos wird vorher beendet.
- Scheitern einzelne Videos, werden die übrigen trotzdem verarbeitet und die gescheiterten mit
  Grund genannt. Fehlende Schreibrechte und `:ro` ergeben eine verständliche Meldung.

## Nicht-Ziele

Automatisches Leeren nach Frist, Mitverschieben von Untertiteln, Umbenennen oder Verschieben in
andere Ordner.

## Anti-Ziele

- Eine Datei wird überschrieben oder außerhalb von `.Trash` gelöscht.
- Nutzerdaten gehen verloren, weil Einlesen und Verschieben sich in die Quere kommen.

## Rahmenbedingungen

- Löst die Regel „Videoordner werden nie beschrieben“ ab. Neu: Unter `VH_MEDIA_ROOT` schreibt
  ausschließlich `internal/trash`, und nur diese drei Vorgänge. Dateiinhalte werden nie verändert.
- Der Nutzer entfernt am Server `:ro` und gibt UID 10001 Schreibrecht auf die **Verzeichnisse**.
  Ohne das funktioniert alles andere weiter.

## Ansätze

1. **Umbenennen in `.Trash` je Ordner (gewählt).** Vom Nutzer so vorgegeben; bleibt im selben
   Dateisystem und ist deshalb sofort fertig, egal wie groß das Video ist.
2. Ein zentraler Papierkorb: müsste zwischen Platten kopieren.
3. Nur eine Markierung in der Datenbank: kein `.Trash` auf der Platte, `:ro` könnte bleiben, aber
   nicht das Gewünschte.

## Festlegungen beim Bau

- `videos.trashed` wird immer aus dem Pfad abgeleitet (letzter Ordner ist `.Trash`); `dir` ist auch
  für Videos im Papierkorb der ursprüngliche Ordner. `videos.orig_name` merkt sich den Namen vor
  einer Nummerierung.
- Unterordner von `.Trash` werden nicht eingelesen, Verknüpfungen (Symlinks) nicht verschoben.
- Einlesen und Papierkorb teilen sich eine Sperre für die kurzen Abschnitte „Datei + Datenbank“.
