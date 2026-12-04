// Package web puts the built React app (web/dist) inside the Go binary,
// so deploying Hearth means copying one file.
package web

import (
	"embed"
	"io/fs"
)

// all: includes dist/.gitkeep, which keeps this compiling before the first
// `npm run build` (go:embed refuses a folder with nothing to embed).
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built web app. Before `make build` it holds only .gitkeep.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the folder is embedded at compile time, so this can't happen
	}
	return sub
}
