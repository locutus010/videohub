// Package web bettet die gebaute Oberfläche (web/dist) in die Binärdatei ein.
//
// web/dist/.gitkeep ist eingecheckt, damit `go build` und `go test ./...` auch
// vor `npm --prefix web run build` funktionieren (go:embed verlangt das Verzeichnis).
// Ohne Build liefert der Server dann nur einen Hinweis statt der Oberfläche.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
