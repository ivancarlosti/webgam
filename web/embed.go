// Package webui embeds the built single page application. The Dockerfile (and
// `npm run build`) writes the Vite output into dist before `go build` runs; a
// checkout that never built the SPA still compiles because dist keeps a
// tracked placeholder. Vite empties outDir, so the placeholder lives in
// web/public as well and lands back in dist on every build.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var assets embed.FS

// FS returns the SPA rooted at the dist folder.
func FS() (fs.FS, error) {
	return fs.Sub(assets, "dist")
}
