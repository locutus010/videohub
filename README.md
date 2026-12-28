# Videohub

Selbst gehostete Videobibliothek für den Browser: Ordner einlesen, Vorschaubilder und
Hover-Vorschauen, Tags, Weiterschauen, Abspielen mit automatischer Umwandlung. Die Grafikkarte
(NVIDIA) wird **nur** zum Abspielen von 4K-HEVC genutzt (inkl. HDR-nach-SDR-Tone-Mapping);
Vorschauen entstehen auf dem Prozessor. Ein Nutzer, ein Passwort. Der Inhalt der
Videodateien wird nie verändert; in die Videoordner schreibt nur der Papierkorb.

## Voraussetzungen

- Docker mit Compose.
- NVIDIA-Treiber auf dem Host (`nvidia-smi` funktioniert).
- **NVIDIA Container Toolkit**, damit Container die GPU sehen:

  ```bash
  # Paketquelle laut https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html
  sudo apt-get install -y nvidia-container-toolkit
  sudo nvidia-ctk runtime configure --runtime=docker
  sudo systemctl restart docker
  ```

  Prüfen:

  ```bash
  docker run --rm --gpus all debian:bookworm-slim nvidia-smi
  ```

  Erscheint die Tabelle mit der Grafikkarte, passt alles.

### Ohne GPU bzw. ohne Container Toolkit

Beide Compose-Dateien reservieren eine NVIDIA-Grafikkarte (`deploy.resources.reservations.devices`).
Ohne Container Toolkit startet der Container damit **nicht**. In diesem Fall den kompletten
`deploy:`-Block aus `compose.yaml` bzw. `compose.release.yaml` (bzw. aus dem Portainer-Stack)
entfernen und `VH_GPU=off` setzen. Videohub läuft dann vollständig auf dem Prozessor; 4K-HEVC wird
auf 1080p umgewandelt.

### Ältere NVIDIA-Treiber

Das Image enthält `jellyfin-ffmpeg8`. Neuere ffmpeg-Versionen setzen für NVENC/NVDEC einen
entsprechend neuen Treiber voraus. Meldet Videohub trotz funktionierendem `nvidia-smi` keine GPU,
kann ein Image mit älterem Jellyfin-ffmpeg helfen:

```bash
docker build --build-arg JELLYFIN_FFMPEG=jellyfin-ffmpeg7 -t videohub:dev .
```

Welche Treiberversion eine bestimmte Karte (etwa eine GTX 1070) mindestens braucht, ist hier nicht
geprüft; im Zweifel den Treiber aktualisieren oder `jellyfin-ffmpeg7` ausprobieren.

## Videoordner einbinden

Jedes direkte Unterverzeichnis von `/media` im Container ist ein Wurzelordner; sein Name ist der
Anzeigename. In `compose.yaml` bzw. `compose.release.yaml` steht je Wurzelordner eine Zeile:

```yaml
volumes:
  - /srv/videohub/data:/data
  - ${VH_MEDIA_FILME:-/srv/videos/filme}:/media/Filme
  - /srv/videos/serien:/media/Serien
```

Der Host-Pfad links ist frei wählbar (oder per `VH_MEDIA_FILME` in einer `.env`). Wer den
Papierkorb nicht nutzt, hängt `:ro` an die Zeile an; dann kann Videohub dort nichts verändern.

Der Container läuft als Nutzer mit **UID 10001**. Die Videos müssen für ihn lesbar sein (Dateien
mindestens `o+r`, Verzeichnisse `o+rx`, oder Gruppe/ACL für UID 10001), sonst erscheinen sie mit
Lesefehler bzw. gar nicht.

Der Datenordner (`/data`, Datenbank und Vorschauen) muss ihm **gehören**, einmalig am Host:

```bash
mkdir -p /srv/videohub/data
chown -R 10001:10001 /srv/videohub/data
```

Fehlt das, bricht der Start mit „Datenordner /data ist nicht beschreibbar“ und genau diesem
Hinweis ab.

Der Port im Container ist immer 8080. Ist 8080 am Host belegt, nur die linke Seite ändern:
`"8888:8080"` → erreichbar unter `http://<Host>:8888`.

### Papierkorb

Über „Auswählen“ lassen sich mehrere Videos markieren und in den Papierkorb legen. Videohub
verschiebt sie dabei in den Unterordner `.Trash` des Ordners, in dem sie liegen. Der Umschalter
„Papierkorb“ zeigt sie an; dort kann man sie wiederherstellen oder nach Rückfrage endgültig
löschen. Etwas anderes schreibt Videohub nie in die Videoordner. Automatisch geleert wird nichts,
und Begleitdateien wie Untertitel bleiben liegen.

Dafür braucht UID 10001 Schreibrecht auf die **Verzeichnisse** (nicht auf die Dateien), und der
Ordner darf nicht mit `:ro` eingebunden sein. Am Host, je Videoordner einmal:

```bash
find /srv/videos/filme -type d -exec setfacl -m u:10001:rwx,d:u:10001:rwx {} +
```

Das setzt das Paket `acl` und ein Dateisystem mit ACL-Unterstützung voraus. Der zweite Teil (`d:`)
gilt für Ordner, die später dazukommen. Neu angelegte `.Trash`-Ordner gehören UID 10001. Fehlt das
Recht, meldet Videohub das beim Verschieben; die Videos bleiben dann, wo sie sind.

## Starten

Aus dem Quellbaum (baut das Image, führt dabei alle Tests aus):

```bash
docker compose up -d --build
```

Aus dem veröffentlichten Image: `compose.release.yaml` verwenden
(`docker compose -f compose.release.yaml up -d`).

### Portainer

Stacks, Web editor: Inhalt von `compose.release.yaml` einfügen, Host-Pfade der Videoordner
anpassen, Umgebungsvariablen (siehe unten) im Stack setzen, Deploy. Das Image `:latest` wird bei
jedem Push auf `main` automatisch neu gebaut; zum Aktualisieren im Stack „Re-pull image“ und neu
ausrollen. Wer nur bewusst aktualisieren will, trägt eine feste Release-Marke ein. Die GPU-
Reservierung (`deploy.resources.reservations.devices`) setzt das Container Toolkit voraus; ohne
Toolkit den `deploy:`-Block entfernen (siehe oben).

## Erster Start

Die Oberfläche ist unter `http://<Host>:8080` erreichbar. Ist `VH_PASSWORD` nicht gesetzt, fragt
eine Einrichtungsseite beim ersten Aufruf nach dem Passwort; alternativ `VH_PASSWORD` setzen.

Danach liest Videohub die Ordner ein und erzeugt Vorschaubilder und Hover-Vorschauen. **Dieser
erste Durchlauf dauert bei großen Sammlungen Stunden** (Vorschauen laufen auf dem Prozessor, mit
`VH_PREVIEW_WORKERS` Videos gleichzeitig). Die Bibliothek ist währenddessen schon benutzbar; fehlende
Vorschauen erscheinen nach und nach. Spätere Scans erzeugen nur Neues.

## Umgebungsvariablen

Alle optional.

| Variable | Standard |
|---|---|
| `VH_MEDIA_ROOT` | `/media` (jedes direkte Unterverzeichnis ist ein Wurzelordner) |
| `VH_DATA_DIR` | `/data` |
| `VH_PORT` | `8080` (Port im Container; am Host stattdessen das Port-Mapping ändern) |
| `VH_PASSWORD` | leer (dann Einrichtungsseite) |
| `VH_SCAN_INTERVAL` | `1h` |
| `VH_FFMPEG` / `VH_FFPROBE` | `/usr/lib/jellyfin-ffmpeg/ffmpeg` bzw. `ffprobe`, falls vorhanden, sonst aus `PATH` |
| `VH_PREVIEW_WORKERS` | `2` |
| `VH_GPU` | `auto` (`off` schaltet die GPU ab) |

## Entwicklung

Siehe `CLAUDE.md`. Kurz: `go test ./...`, `npm --prefix web test`, `npm --prefix web run build`.
GPU-Test gegen das Image: `docker build --target gputest -t videohub-gputest .` und
`docker run --rm --gpus all videohub-gputest /playback.test -test.run GPU -test.v`.
