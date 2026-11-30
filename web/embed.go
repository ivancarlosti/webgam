// Package web embeds the compiled SPA and exposes it as an fs.FS.
package web

import (
	"embed"
	"io/fs"
)

// dist is produced by `npm run build` (Vite). The placeholder .gitkeep keeps the
// directory present so a clean checkout still compiles; in that case the files
// are missing and FS reports an error, which the server treats as "API only".
//
//go:embed all:dist
var dist embed.FS

// FS returns the SPA rooted at the dist directory.
func FS() (fs.FS, error) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, err
	}
	return sub, nil
}
