# Videohub

Selbst gehostete Videobibliothek für den Browser: Ordner einlesen, Vorschaubilder und
Hover-Vorschauen, Tags, Weiterschauen, Abspielen mit automatischer Umwandlung. Die Grafikkarte
(NVIDIA) wird **nur** zum Abspielen von 4K-HEVC genutzt (inkl. HDR-nach-SDR-Tone-Mapping);
Vorschauen entstehen auf dem Prozessor. Ein Nutzer, ein Passwort. Die Videoordner werden nie
verändert.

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

  Erscheint die Tabelle mit der Grafikkarte, passt alles. Ohne Toolkit (oder mit `VH_GPU=off`)
  läuft Videohub trotzdem; 4K-HEVC wird dann auf dem Prozessor umgewandelt.

## Videoordner einbinden

Jedes direkte Unterverzeichnis von `/media` im Container ist ein Wurzelordner; sein Name ist der
Anzeigename. In `compose.yaml` bzw. `compose.release.yaml` steht je Wurzelordner eine Zeile:

```yaml
volumes:
  - videohub-data:/data
  - ${VH_MEDIA_FILME:-/srv/videos/filme}:/media/Filme:ro
  - /srv/videos/serien:/media/Serien:ro
```

Der Host-Pfad links ist frei wählbar (oder per `VH_MEDIA_FILME` in einer `.env`). `:ro` bleibt
stehen: Videohub schreibt dort ohnehin nie, der Schreibschutz macht es zusätzlich sicher.

## Starten

Aus dem Quellbaum (baut das Image, führt dabei alle Tests aus):

```bash
docker compose up -d --build
```

Aus dem veröffentlichten Image: `compose.release.yaml` verwenden
(`docker compose -f compose.release.yaml up -d`).

### Portainer

Stacks, Web editor: Inhalt von `compose.release.yaml` einfügen, Host-Pfade der Videoordner
anpassen, Umgebungsvariablen (siehe unten) im Stack setzen, Deploy. Das Image trägt eine feste
Versionsnummer; zum Aktualisieren die Marke hochsetzen und den Stack neu ausrollen. Die GPU-
Reservierung (`deploy.resources.reservations.devices`) setzt das Container Toolkit voraus.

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
| `VH_PORT` | `8080` |
| `VH_PASSWORD` | leer (dann Einrichtungsseite) |
| `VH_SCAN_INTERVAL` | `1h` |
| `VH_FFMPEG` / `VH_FFPROBE` | `/usr/lib/jellyfin-ffmpeg/ffmpeg` bzw. `ffprobe`, falls vorhanden, sonst aus `PATH` |
| `VH_PREVIEW_WORKERS` | `2` |
| `VH_GPU` | `auto` (`off` schaltet die GPU ab) |

## Entwicklung

Siehe `CLAUDE.md`. Kurz: `go test ./...`, `npm --prefix web test`, `npm --prefix web run build`.
GPU-Test gegen das Image: `docker build --target gputest -t videohub-gputest .` und
`docker run --rm --gpus all videohub-gputest /playback.test -test.run GPU -test.v`.
