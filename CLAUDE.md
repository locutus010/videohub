# CLAUDE.md

Videohub: selbst gehostete Videobibliothek. Go-Server mit eingebetteter Svelte-Oberfläche
(`web/dist` per `//go:embed`), SQLite, ffmpeg/ffprobe als Fremdprozesse.

## Repo-Struktur

Die Git-Repo-Wurzel ist `/home/locutus010/claude/`, nicht dieses Verzeichnis. Befehle laufen in
`/home/locutus010/claude/videohub/`; Git-Pfade sind relativ zur Wurzel (`videohub/internal/…`).
Branch: `videohub`.

## Befehle

```bash
~/.local/go/bin/go test ./...                       # Go-Tests (brauchen ffmpeg/ffprobe im PATH)
~/.local/go/bin/go test -tags gpu ./internal/playback/   # GPU-Tests: NVIDIA-GPU + Jellyfin-ffmpeg
npm --prefix web ci && npm --prefix web test        # Vitest
npm --prefix web run build                          # baut web/dist (für den Server)
~/.local/go/bin/go run ./cmd/videohub               # Server starten (VH_*-Variablen, siehe README)
docker compose build                                # Image videohub:dev, führt Tests mit aus
```

GPU-Tests nutzen `VH_FFMPEG`/`VH_FFPROBE`, sonst `/usr/lib/jellyfin-ffmpeg/…`, sonst `PATH`;
ohne GPU oder ohne `tonemap_cuda` überspringen sie sich.

## Paket-Schichtung

Untere Pakete kennen die oberen nicht:

```
cmd/videohub        Start, Verdrahtung, Unterbefehl `healthcheck`
internal/api        HTTP-Routen, SPA-Auslieferung
internal/auth       Ein-Passwort-Anmeldung, Sitzungen
internal/playback   Abspiel-Entscheidung (direkt/Remux/Transcode), HLS-Sitzung, GPU-Erkennung
internal/preview    Vorschaubild, Hover-Vorschau, Spul-Leiste (CPU)
internal/trash      Papierkorb: verschieben, wiederherstellen, endgültig löschen
internal/scan       Ordner einlesen, mit DB abgleichen
internal/media      ffprobe, Fingerabdruck, Testvideos
internal/db         SQLite, Migrationen
internal/config     VH_*-Umgebungsvariablen
web/                Svelte-Oberfläche (Vite, Vitest)
```

## Invarianten

- **Unter `VH_MEDIA_ROOT` schreibt nur `internal/trash`**: Videos in den Ordner `.Trash` neben ihnen
  verschieben, zurücklegen und daraus endgültig löschen. Nie überschreiben, nie außerhalb von
  `.Trash` löschen, Dateiinhalte nie ändern. Mit `:ro` läuft alles außer dem Papierkorb.
- **Datei und Datenbank gemeinsam ändern** nur unter der Sperre `scan.FileGuard`, sonst markiert ein
  laufender Scan verschobene Videos als fehlend.
- **GPU nur für 4K-HEVC beim Abspielen** (`Width >= 3200 || Height >= 2000`). Vorschauen und alle
  anderen Umwandlungen laufen auf dem Prozessor.
- **Löschbremse**: ist ein Wurzelordner leer oder nicht eingehängt, werden seine Videos nicht
  alle als fehlend markiert.
- **Eine Abspiel-Sitzung** gleichzeitig; ein neuer Start beendet die alte samt ffmpeg-Prozess und
  räumt den Zwischenspeicher auf.
- ffmpeg/ffprobe immer per `exec.Command` mit Argumentliste, nie über eine Shell; URLs tragen IDs,
  keine Pfade.
- Oberflächentexte, Logs und Fehlermeldungen deutsch, Code-Bezeichner englisch.

## Commits

Conventional Commits mit deutschem Betreff (`feat:`, `fix:`, `test:`, `chore:`, `docs:`).
**Kein `Co-Authored-By`-Trailer, kein Hinweis auf Claude.**

## Veröffentlichung

Das GitHub-Repo `locutus010/videohub` ist **öffentlich** und enthält **nur dieses
Unterverzeichnis** (Dateien auf oberster Ebene). Nachschieben über einen frischen Subtree-Split,
nicht per gewöhnlichem `git push` (wie bei `email-backuparchive`). Vor jedem Push prüfen, dass
nichts Privates enthalten ist (Mailadressen, Zugangsdaten, Server-Adressen, eigene Mediendateien).

```bash
cd /home/locutus010/claude
git branch -D export-github 2>/dev/null
git subtree split --prefix=videohub -b export-github
git push git@github.com:locutus010/videohub.git export-github:main
```

Jeder Push auf `main` baut per `.github/workflows/image.yml` automatisch das Image
`ghcr.io/locutus010/videohub:latest` (nur `linux/amd64`). Eine Release (`gh release create vX.Y.Z`)
erzeugt zusätzlich feste Versionsmarken (`X.Y.Z`, `X.Y`).
