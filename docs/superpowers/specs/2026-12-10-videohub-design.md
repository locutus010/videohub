# Videohub – Design

Stand: 2026-12-10 · Status: Entwurf zur Freigabe

## 1. Absicht und Warum

Videohub ist eine schlanke, maßgeschneiderte Videoverwaltung mit Abspieler für den
eigenen Heimserver. Sie läuft als Docker-Container auf dem Server, bedient wird sie
im Browser am Client.

**Warum:** Stash kann das Grundsätzliche, ist dem Nutzer aber zu überladen. Gewünscht
ist eine eigene Lösung, die genau die Funktionen hat, die er nutzt, und sich dabei
**schnell wie eine App** anfühlt.

**Erfolg heißt:** Der Nutzer öffnet Videohub, stöbert flüssig durch seine Ordner,
sieht beim Drüberfahren sofort, was in einem Video steckt, findet über Suche, Tags,
Sterne und Favoriten jedes Video wieder und spielt jedes seiner Videos im Browser ab.
Das gilt auch für MPG, HEVC, 4K und HDR.

## 2. Ziele

1. **Ordneransicht:** Die eingebundenen Verzeichnisse werden als Baum bzw. Navigation
   angezeigt, die Videos eines Ordners als Galerie mit Vorschaubild.
2. **Hover-Vorschau:** Beim Überfahren eines Videos mit der Maus läuft ein kurzes
   Vorschauvideo aus **ca. 20 Ausschnitten**, gleichmäßig über das Video verteilt.
3. **Abspielen im Browser:** Ein Klick spielt das Video ab, auch wenn das Format
   nicht browsertauglich ist (dann wandelt der Server beim Abspielen um, siehe §6).
4. **Vorschaubild-Leiste beim Spulen:** Fährt man mit der Maus über die Zeitleiste
   des Players, sieht man ein Vorschaubild der Stelle.
5. **Favoriten:** ein Video als Favorit markieren, eigene Favoriten-Ansicht.
6. **Sterne-Bewertung:** 1–5 Sterne pro Video.
7. **Tags:** frei vergebbare Tags pro Video, Filtern nach Tags.
8. **Suche über alle Ordner:** nach Dateiname und Tags, kombinierbar mit Filtern
   (Sterne, Favorit, Tag, Ordner).
9. **Zuletzt angesehen:** eigene Liste, mit **Weiterschauen** an der zuletzt
   gesehenen Position.
10. **HDR:** HDR-Videos werden erkannt. Kann der Browser HDR, bekommt er das Original,
    sonst eine SDR-Fassung mit korrekter Farbanpassung (Tone-Mapping). Im Player
    lässt sich die Fassung per Schalter erzwingen.
11. **App-Gefühl:** kein Neuladen der Seite bei Ordnerwechsel, Suche oder Filter.
    Die Galerie scrollt endlos, die Scrollposition bleibt beim Zurückgehen erhalten.
    Sterne, Favoriten und Tags ändern sich sofort (optimistisch). Der Player öffnet
    sich als Ebene über der Galerie, nach dem Schließen ist man an derselben Stelle.
12. **Einfaches Passwort** als Zugangsschutz.

## 3. Nicht-Ziele

- Mehrere Benutzer oder getrennte Benutzerdaten. Es gibt genau einen Nutzer.
- Zugriff von außerhalb des Heimnetzes, Reverse Proxy oder TLS als Teil des Projekts.
- Metadaten aus dem Netz (Scraper), Darsteller, Studios, Szenen-Marker, Plugins,
  Fremdschnittstellen (also nicht das, was Stash überladen macht).
- Verwalten der Dateien selbst: Videohub benennt nicht um, verschiebt nicht, löscht nicht.
  (Seit 2026-12-28 mit einer Ausnahme, dem Papierkorb: `2026-12-28-papierkorb-design.md`.)
- Mobile Apps oder ein Smart-TV-Client. Ziel ist der Browser am PC.
- Dauerhaftes Vorab-Umwandeln der ganzen Sammlung in browsertaugliche Formate.
- Übernahme von Daten oder Vorschauen aus Stash (vom Nutzer verneint).
- Sonderbehandlung von Dolby Vision (laut Nutzer keine solchen Dateien vorhanden).

## 4. Anti-Ziele (wäre ein Fehlschlag, auch wenn es technisch läuft)

- **Videohub verändert oder beschädigt Videodateien.** Die Videoordner werden nur
  lesend eingebunden (`:ro`).
- **Es wird so überladen wie Stash.** Jede Funktion über die Liste in §2 hinaus
  braucht einen ausdrücklichen Wunsch.
- **Es fühlt sich träge an.** Galerie und Navigation müssen ohne spürbare Wartezeit
  reagieren, auch bei 5000 Videos.
- **HDR-Videos erscheinen blass oder grau.** Das gilt für die Wiedergabe genauso wie
  für Vorschaubilder, Hover-Vorschauen und Spul-Leiste.
- **Die Galerie ist unbenutzbar, bis alle Vorschauen erzeugt sind.**

## 5. Rahmenbedingungen

| Punkt | Wert |
|---|---|
| Server | Intel Core i5-10600KF (keine integrierte Grafik, also kein Quick Sync), NVIDIA GTX 1070 (Pascal) |
| Speicher | Videos liegen auf NVMe |
| Sammlung | bis ca. 5000 Videos |
| Formate | überwiegend MPG (MPEG-2), MP4, MKV; einige 4K; wenige AV1 und HEVC 4K, teils HDR |
| Nutzer | einer, nur im Heimnetz |
| Client | angenommen Chrome, Edge oder Firefox am PC |
| Betrieb | Docker, Compose-Stack für Portainer, Image über GitHub Releases nach ghcr.io (wie bei `email-backuparchive`) |
| Voraussetzung am Host | NVIDIA-Treiber + NVIDIA Container Toolkit (Einrichtung kommt in die Anleitung) |
| **GPU-Nutzung** | **Die GTX 1070 wird ausschließlich beim Abspielen von 4K-HEVC verwendet** (Vorgabe des Nutzers). Alles andere, auch die Vorschau-Erzeugung, läuft auf dem Prozessor. Kein anderes Programm nutzt die Karte. |

**Was die GTX 1070 kann (NVDEC/NVENC, Pascal), relevant nur für 4K-HEVC:**
- Entschlüsseln in Hardware: MPEG-2, H.264, HEVC (auch 10-Bit, 4K).
- Erzeugen in Hardware: H.264 und HEVC.
- **AV1 kann sie nicht entschlüsseln.** AV1 spielen aktuelle Browser selbst ab. Muss
  AV1 trotzdem umgewandelt werden, übernimmt das der Prozessor.

**Prozessor i5-10600KF (6 Kerne / 12 Threads):** macht die Vorschau-Erzeugung und alle
Umwandlungen außer 4K-HEVC, also MPEG-2, Remux, HEVC unter 4K und AV1. Bis 1080p
schafft er das mit schnellen x264-Voreinstellungen in Echtzeit.

## 6. Lösungswege (Approaches)

Allen Wegen gemeinsam: Docker-Container mit GPU-Zugriff, Jellyfin-ffmpeg, SQLite,
Videoordner nur lesend, Video.js v10 als Player.

| Weg | Aufbau | Abwägung |
|---|---|---|
| 1 | Python mit serverseitig erzeugten Seiten und gezieltem JavaScript | Am wenigsten Code, gleicher Aufbau wie `email-backuparchive`. Seite lädt bei Navigation neu, ein echtes App-Gefühl lässt sich kaum erreichen. |
| 2 | Python-Server (FastAPI) + Svelte-App | Echtes App-Gefühl, passt zur Sprache des anderen Projekts. Für Medienserver aber unüblich. |
| **3** | **Go-Server + Svelte-App** | **Gewählt.** Echtes App-Gefühl. Der übliche Aufbau für selbst gehostete Medienserver (Stash, PhotoPrism, Navidrome), mit vielen Vorbildern und erprobten Bausteinen. Eine neue Sprache neben den Python-Projekten, und der Geschwindigkeitsvorteil ist hier kaum spürbar, weil die schwere Arbeit ffmpeg macht. |

**Entscheidung des Nutzers:** Weg 3. Ausschlaggebend waren das App-Gefühl und dass
Go mit einer eigenen Browser-App der gebräuchliche Aufbau für so ein Projekt ist.
Der Nutzer pflegt den Code nicht selbst.

**Player:** Vidstack und Plyr werden nicht mehr eigenständig weiterentwickelt, ihre
Entwickler bauen gemeinsam **Video.js v10** (laut Mux stabil seit 2026-10-01). Daher
fiel die Wahl auf Video.js v10 mit hls.js. **Risiko:** Laut der eigenen Roadmap ist der
volle Funktionsgleichstand mit Vidstack und Plyr erst für Ende 2026 angepeilt. Bei der
Planung ist zu prüfen, ob v10 HLS und Vorschaubild-Leiste (WebVTT-Thumbnails) schon
sauber kann. **Ausweichlösung:** Video.js v8, das beides sicher kann und sich später
umstellen lässt.

## 7. Vom Nutzer entschieden

- Weg 3: Go-Server + Svelte-Oberfläche, als Docker-Container.
- Funktionsumfang wie in §2.
- Hover-Vorschau aus ca. 20 über das Video verteilten Ausschnitten.
- Vorschaubild-Leiste beim Spulen.
- GPU nur für das Abspielen von 4K-HEVC, alles andere auf dem Prozessor.
- Kein Import aus Stash, kein Dolby Vision.
- HDR-Verhalten wie in Ziel 10 (automatisch, mit Schalter zum Erzwingen).
- Einzelnutzer, Heimnetz, einfaches Passwort.
- Player: Video.js v10 (mit Ausweichlösung v8, siehe §6).

## 8. Entwurf

### 8.1 Gesamtbild

```
Browser (Svelte-App, Video.js)
   │  JSON-REST  +  Datei-/HLS-Streams  +  Vorschau-Dateien
   ▼
Go-Server (ein Programm)
   ├─ HTTP: API, ausgelieferte Svelte-App, Streaming
   ├─ Scanner: liest Videoordner ein (ffprobe), erkennt neu/geändert/fehlend
   ├─ Job-Warteschlange: Vorschauen erzeugen (ffmpeg auf CPU)
   ├─ Transcoder: HLS-Umwandlung beim Abspielen (GPU nur bei 4K-HEVC, sonst CPU)
   └─ SQLite
Dateisystem
   ├─ /media/...   Videoordner, nur lesend (ein oder mehrere Mounts)
   └─ /data        Datenbank, Vorschau-Cache, Transcode-Zwischenspeicher
```

Das Docker-Image wird mehrstufig gebaut: Die Svelte-App wird mit Node/Vite gebaut und
ins Go-Programm eingebettet (`embed`). Das laufende Image enthält das Go-Programm und
Jellyfin-ffmpeg, aber kein Node.

### 8.2 Einlesen der Sammlung (Scanner)

- Konfigurierte Wurzelordner (z. B. per Umgebungsvariable oder Einstellungsseite),
  jeder als eigener Eintrag in der Navigation.
- Erkannt werden Video-Dateiendungen (mindestens `.mp4 .m4v .mkv .mpg .mpeg .avi
  .mov .wmv .webm .ts`).
- Pro Datei: `ffprobe` für Dauer, Auflösung, Video- und Audio-Codec, Container,
  Bitrate und HDR-Merkmale (Transferfunktion PQ/HLG, Farbraum BT.2020, Bittiefe).
- **Identität eines Videos:** Pfad plus ein schneller Fingerabdruck (Dateigröße und
  Hash über Anfang und Ende der Datei). So bleiben Sterne, Tags und Favoriten erhalten,
  wenn eine Datei verschoben oder umbenannt wird.
- Fehlende Dateien werden als „fehlt“ markiert und nicht sofort gelöscht, damit die
  Benutzerdaten nicht verloren gehen, wenn eine Platte kurz nicht eingehängt ist.
- Ein Scan läuft beim Start, auf Knopfdruck und periodisch (z. B. stündlich).
  Dateisystem-Überwachung (inotify) ist optional (siehe §9).

### 8.3 Vorschauen (einmalig erzeugt, zwischengespeichert)

Pro Video im Cache unter `/data`:

1. **Vorschaubild** für die Galerie (z. B. ein Bild bei ca. 20 % der Laufzeit, als
   WebP oder JPEG, ca. 320–480 px breit).
2. **Hover-Vorschau:** ca. 20 Ausschnitte zu je ca. 0,75 s, gleichmäßig verteilt,
   zusammengefügt zu einem stummen MP4 (H.264, ca. 320 px breit, ca. 15 s).
   Bei sehr kurzen Videos weniger Ausschnitte.
3. **Spul-Leiste:** Sprite-Bilder (Kachelraster) plus WebVTT-Datei mit den
   Bildpositionen, z. B. ein Bild alle 10 s (bei langen Videos ein größerer Abstand,
   damit die Zahl begrenzt bleibt).

- Erzeugt wird in einer **Hintergrund-Warteschlange ausschließlich auf dem Prozessor**
  (die GPU bleibt laut Vorgabe frei). Die Warteschlange läuft mit niedriger Priorität
  (`nice`) und wird gedrosselt oder pausiert, solange eine Umwandlung zum Abspielen
  läuft, damit die Wiedergabe nicht ruckelt.
- Für die Ausschnitte wird gezielt an die Stellen gesprungen (Seek vor dem Input),
  statt das ganze Video zu entschlüsseln.
- **HDR-Quellen** bekommen bei allen drei Vorschauarten Tone-Mapping nach SDR auf dem
  Prozessor (z. B. `zscale` + `tonemap` oder Jellyfin-ffmpeg-Äquivalent). Wegen der
  kleinen Zielgröße wird vorher verkleinert.
- Die Galerie ist sofort nutzbar. Fehlende Vorschauen zeigen einen Platzhalter und
  erscheinen, sobald sie fertig sind.
- Grobe Erwartung: Der erste Durchlauf über 5000 Videos dauert auf dem Prozessor
  deutlich länger als mit GPU, eher ein bis mehrere Tage, vor allem wegen der
  4K-Dateien. Das ist akzeptabel, weil die Galerie währenddessen nutzbar bleibt.
  Der Cache belegt ca. 5–15 GB.
- Fortschritt der Warteschlange ist in der Oberfläche sichtbar.

### 8.4 Abspielen

Beim Öffnen eines Videos entscheidet der Server, wie es ausgeliefert wird. Der
Browser meldet dazu seine Fähigkeiten (`MediaSource.isTypeSupported` /
`canPlayType`, HDR-Fähigkeit über `matchMedia('(dynamic-range: high)')`).

| Fall | Auslieferung |
|---|---|
| Browser kann Container und Codecs (MP4/H.264, AV1, WebM, …) | **Direkt**: Datei mit HTTP-Range-Anfragen, kein Umwandeln |
| Codecs passen, Container nicht (z. B. MKV mit H.264/AAC) | **Umverpacken** ohne Neu-Kodieren (Remux), als HLS |
| Browser kann AV1, Container oder Ton passt nicht (z. B. MKV mit AV1/Opus) | **Umverpacken** wie oben, aber in fMP4-Segmente (MPEG-TS kann kein AV1); Ton außer AAC wird zu AAC. Ergänzt am 2026-12-30, vorher Umwandeln |
| Codec passt nicht, **4K-HEVC** | **Umwandeln auf der GPU** (NVDEC → NVENC) nach H.264 + AAC, als HLS |
| Codec passt nicht, alles andere (MPEG-2, HEVC unter 4K, AV1 ohne Browser-Unterstützung, …) | **Umwandeln auf dem Prozessor** (x264, schnelle Voreinstellung) nach H.264 + AAC, als HLS |
| HDR-Quelle, Browser/Monitor kann HDR, Codec abspielbar | **Direkt** in HDR |
| HDR-Quelle 4K-HEVC, Browser kann kein HDR | Umwandeln mit **Tone-Mapping** nach SDR H.264 **auf der GPU** (Jellyfin-ffmpeg `tonemap_cuda`), als HLS |
| HDR-Quelle sonst (z. B. AV1 HDR), Browser kann kein HDR | Tone-Mapping auf dem Prozessor; bei 4K ggf. mit verringerter Ausgabeauflösung, damit es in Echtzeit bleibt |

- „4K“ heißt hier: Breite ≥ 3200 px oder Höhe ≥ 2000 px. HEVC darunter wird auf dem
  Prozessor umgewandelt (Auslegung der Vorgabe „GPU ausschließlich bei 4K-HEVC“).

- **HLS beim Umwandeln**, damit auch in umgewandelten Videos frei gespult werden kann:
  Der Server erzeugt Segmente (z. B. 4–6 s) bei Bedarf ab der angefragten Position.
  Springt der Nutzer weit, startet ffmpeg an der neuen Stelle neu.
- **AV1 mit mehr als 30 s zwischen zwei Schlüsselbildern** wird umgewandelt statt umverpackt:
  geschnitten werden kann nur an Schlüsselbildern, die Segmente würden sonst zu groß.
- Pro Sitzung läuft höchstens ein Umwandlungsprozess. Beim Schließen des Players
  oder nach einer Zeit ohne Anfragen wird er beendet und der Zwischenspeicher
  aufgeräumt.
- Schalter im Player: „Original / SDR“ zum Erzwingen der Fassung.
- Die Abspielposition wird regelmäßig (z. B. alle 10 s und beim Schließen)
  gespeichert, das speist „Zuletzt angesehen“ und das Weiterschauen. Als gesehen
  gilt ein Video ab ca. 90 % der Laufzeit.

### 8.5 Datenmodell (SQLite)

- `video`: ID, Pfad, Wurzelordner, Fingerabdruck, Größe, Änderungszeit, Dauer,
  Breite/Höhe, Codecs, Container, HDR-Art, Status (ok/fehlt), Vorschau-Status.
- `tag`: ID, Name (eindeutig, Groß-/Kleinschreibung egal).
- `video_tag`: Zuordnung Video ↔ Tag.
- `user_data` (pro Video): Sterne (0–5), Favorit, letzte Position, zuletzt angesehen
  am, gesehen.
- `settings`: Passwort-Hash und Einstellungen.
- Suche über Dateiname, Ordnerpfad und Tags mit SQLite FTS5.

### 8.6 Oberfläche (Svelte)

```
┌──────────────────────────────────────────────────────────────────┐
│ Videohub   [ Suche … ]    ★ Filter ▾   Tags ▾       ⏳ 312 offen │
├───────────────┬──────────────────────────────────────────────────┤
│ ▸ Favoriten   │ Filme / Urlaub 2024                    Sort: ▾   │
│ ▸ Zuletzt     │ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐     │
│               │ │ ▶    │ │      │ │      │ │      │ │      │     │
│ ▾ Filme       │ └──────┘ └──────┘ └──────┘ └──────┘ └──────┘     │
│   ▸ Urlaub    │ name.mkv name.mp4 …                              │
│   ▸ Konzerte  │ ★★★★☆ ♥  4K HDR   12:34                           │
│ ▸ Serien      │ … endloses Scrollen …                            │
└───────────────┴──────────────────────────────────────────────────┘
```

- Linke Spalte: Favoriten, Zuletzt angesehen, Ordnerbaum der Wurzelordner.
- Galerie-Kachel: Vorschaubild (Hover-Vorschau beim Drüberfahren), Name, Dauer,
  Sterne, Favoriten-Herz, Kennzeichen wie 4K/HDR, Fortschrittsbalken bei
  angefangenen Videos.
- Sortierung: Name, Datum, Dauer, Bewertung, zuletzt angesehen.
- Player als Ebene über der Galerie. Darunter oder daneben: Sterne, Favorit,
  Tags bearbeiten (mit Vorschlägen aus vorhandenen Tags), technische Angaben.
- Zustand (Ordner, Suche, Filter, offenes Video) steht in der URL, sodass Zurück/Vor
  im Browser und Lesezeichen funktionieren.
- Tastenkürzel im Player: Leertaste, Pfeiltasten (Spulen, Lautstärke), F (Vollbild),
  Esc (schließen).
- Dunkles Erscheinungsbild als Vorgabe. Die genaue Gestaltung ist Sache des
  Umsetzers (siehe §9).

### 8.7 Zugang

- Ein Passwort, beim ersten Start gesetzt (z. B. per Umgebungsvariable oder über
  eine Einrichtungsseite), gespeichert als Hash (bcrypt oder argon2).
- Sitzung per Cookie (HttpOnly, SameSite), lange gültig, da nur Heimnetz.
- Alle API- und Stream-Anfragen erfordern eine gültige Sitzung.
- Einfacher Schutz gegen Durchprobieren (Verzögerung nach Fehlversuchen).

### 8.8 Betrieb

- Image `ghcr.io/locutus010/videohub`, gebaut aus GitHub Releases, wie bei
  `email-backuparchive`.
- Zwei Compose-Dateien wie dort: `compose.yaml` (baut aus dem Quellbaum) und
  `compose.release.yaml` (festes Image für Portainer).
- GPU per `deploy.resources.reservations.devices` (NVIDIA, `video,compute,utility`).
- Volumes: Videoordner `:ro`, Named Volume für `/data`.
- Healthcheck im Image.
- README mit Einrichtung des NVIDIA Container Toolkit.
- Fehlt die GPU, läuft Videohub weiter. 4K-HEVC wird dann auf dem Prozessor mit
  verringerter Ausgabeauflösung umgewandelt, und das wird deutlich in Oberfläche und
  Log gemeldet.

## 9. Dem Umsetzer überlassen

- Genaue Gestaltung der Oberfläche (Farben, Schrift, Abstände) im Rahmen von §8.6.
- Wahl der Go-Bibliotheken (Router, SQLite-Treiber, Migrationen) und der
  Svelte-Bibliotheken.
- Exakte ffmpeg-Parameter, Segmentlänge, Bildgrößen, Qualitätsstufen.
- Ob zusätzlich zur periodischen Prüfung eine Dateisystem-Überwachung kommt.
- Anzahl paralleler Vorschau-Jobs auf dem Prozessor (Vorgabe so, dass eine laufende
  Wiedergabe nicht ruckelt; die Wiedergabe hat Vorrang vor der Warteschlange).
- Deinterlacing von MPG-Material (z. B. `yadif`/`bwdif`), wo nötig.
- Teststrategie im Einzelnen. Erwartet sind Tests für Scanner, Entscheidung
  Direkt/Remux/Umwandeln, Datenmodell und API.
- Verzeichnisstruktur des Repos.
