# Papierkorb und Mehrfachauswahl – Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Videos mehrfach auswählen, in `.Trash` neben dem Video verschieben, wiederherstellen und nach Rückfrage endgültig löschen.

**Architecture:** Der Zustand „im Papierkorb“ folgt aus dem Pfad. Ein neues Paket `internal/trash` ist die einzige Stelle, die unter `VH_MEDIA_ROOT` schreibt; es nutzt `os.Root` und teilt sich mit dem Scanner eine Sperre. In der Oberfläche ist der Papierkorb ein Schalter `trash` im Routenzustand, unabhängig von der Ansicht.

**Tech Stack:** Go 1.27, SQLite, Svelte 5, Vitest. Keine neuen Abhängigkeiten.

**Spec:** `docs/superpowers/specs/2026-12-28-papierkorb-design.md`

## Global Constraints

- Oberflächentexte, Logs, Fehlermeldungen deutsch; Bezeichner englisch.
- Ordnername exakt `.Trash`; Nummerierung ` (2)`, ` (3)` … vor der Endung.
- Nie überschreiben; endgültig löschen nur, wenn `trashed` gilt.
- Commits nur auf Wunsch des Nutzers, ohne Hinweis auf Claude.

## Review Focus

1. Gleicher Name liegt schon in `.Trash` oder am Ursprungsort: nummerieren, nichts überschreiben (Task 3).
2. Einlesen läuft während des Verschiebens: Video wird nicht „fehlend“ und nicht doppelt (Task 2).
3. Ordner schreibgeschützt: verständliche Meldung, Datei und Datenbank unverändert (Task 3).
4. Letztes Video eines Ordners in den Papierkorb: Löschbremse greift nicht fälschlich (Task 2).
5. Vorschau entsteht gerade: nach Verschieben neu versuchen, nach Löschen keine Reste (Task 1, 3).

---

### Task 1: Datenbank

**Files:** Create `internal/db/migrations/0003_trash.sql`, `internal/db/trash.go`, `internal/db/trash_test.go`; Modify `internal/db/videos.go`, `internal/db/library.go`, `internal/db/library_test.go`, `internal/preview/queue.go`, `internal/preview/queue_test.go`

**Interfaces – Produces:**
- `const TrashDir = ".Trash"`; `Video.Trashed bool`, `Video.OrigName string`; `Query.Trashed bool`
- `(d *DB) TrashVideo(id int64, rel, origName string) error`, `(d *DB) DeleteVideo(id int64) error`
- `(d *DB) ListSizes(q Query) ([]VideoSize, error)` mit `VideoSize{ID, Size int64}`
- `FolderCounts(trashed bool)`, `ListTags(trashed bool)`
- `FinishPreview` verlangt zusätzlich unveränderten Pfad

- [x] Tests: Pfad `Urlaub/.Trash/x.mp4` ergibt `Dir=="Urlaub"`, `Trashed`; Listen, Ordner- und Tagzahlen trennen beide Bereiche; `MoveVideo` zurück behält Tags und leert `OrigName`; `DeleteVideo` entfernt Zeile, Suchindex und ungenutzte Tags, zweites Mal `ErrNotFound`; `ListSizes` ignoriert Seitengrenzen; `FinishPreview` nach Verschieben liefert false; Warteschlange löscht den Vorschauordner eines gelöschten Videos.
- [x] Rot sehen, umsetzen, grün: `go test ./internal/db ./internal/preview`

### Task 2: Einlesen

**Files:** Modify `internal/scan/scanner.go`, `internal/scan/scanner_test.go`

**Interfaces – Produces:** `Scanner.Files FileGuard` mit `Lock`, `Unlock`, `Moved(id)` (Sperre für Datei + Datenbank)

- [x] Tests: `.Trash/x.mp4` wird mit `Trashed` eingelesen, `.Trash/sub/y.mp4` nicht; von Hand nach `.Trash` verschobenes Video behält seine ID; alle Videos im Papierkorb ergibt keinen übersprungenen Wurzelordner; Verschieben mitten im Lauf (auch bei geänderter Datei) hinterlässt weder „fehlend“ noch Duplikat.
- [x] Rot, umsetzen (Bewegtes gilt als gesehen, geänderte Dateidaten nur bei unverändertem Pfad speichern), grün.

### Task 3: Paket trash, API

**Files:** Create `internal/trash/trash.go`, `internal/trash/trash_test.go`, `internal/api/trash.go`, `internal/api/trash_test.go`; Modify `internal/api/router.go`, `internal/api/library.go`, `internal/playback/session.go`, `cmd/videohub/main.go`

**Interfaces – Produces:**
- `trash.Bin{DB, MediaRoot, CacheDir, Files, Log}` mit `Trash(id) error`, `Restore(id) error`, `Delete(id) error`; Fehlertexte sind für die Oberfläche geeignet
- `(m *playback.Manager) StopVideo(id int64)`; `api.Deps.Trash *trash.Bin`
- `POST /api/trash`, `/api/trash/restore`, `/api/trash/delete` mit `{"ids":[…]}` → `{"done":[id],"failed":[{"id","name","error"}]}`
- `GET /api/videos/ids` (gleiche Filter wie die Liste) → `[{"id","size"}]`; `trash=1` bei `/api/videos`, `/api/videos/ids`, `/api/folders`, `/api/tags`; DTO-Feld `trashed`

- [x] Tests: Hin und zurück behält Inhalt, ID und Name; Namenskollision in beide Richtungen; Löschen außerhalb des Papierkorbs verweigert; schreibgeschützter Ordner; fehlende Datei; Symlink; teilweiser Erfolg über die API.
- [x] Rot, umsetzen, grün.

### Task 4: Oberfläche

**Files:** Create `web/src/lib/selection.ts`, `web/src/lib/format.ts` (je mit Test), `web/src/components/SelectionBar.svelte`, `web/src/components/ConfirmDialog.svelte`; Modify `lib/api.ts`, `lib/route.ts`, `lib/gallery.ts`, `components/{Gallery,Toolbar,VideoCard,Layout,PlayerOverlay}.svelte`

**Interfaces – Produces:** `RouteState.trash: boolean` (`?trash=1`); `gallery.remove(ids)`; `createSelection()` mit `toggle(item)`, `range(items, id)`, `set(items)`, `clear()`; `formatSize(bytes)`

- [x] Vitest für Route, Auswahl, `gallery.remove`, `formatSize`; rot, umsetzen, grün; `npm run check`, `npm run build`.
- [x] Im Browser mit Testvideos durchspielen.

### Task 5: Dokumentation

- [x] README, `compose.yaml`, `compose.release.yaml`, `CLAUDE.md`, Hinweis im ursprünglichen Entwurf.
