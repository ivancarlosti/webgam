// Package version carries the build metadata injected with -ldflags at build
// time. The values default to "dev" so a plain `go build` still works.
package version

import "runtime"

// These variables are set by the Dockerfile:
//
//	-ldflags "-X github.com/ivancarlosti/webgam/internal/version.Version=$VERSION
//	          -X github.com/ivancarlosti/webgam/internal/version.Commit=$COMMIT"
var (
	// Version is the release tag, without the leading "v".
	Version = "dev"
	// Commit is the git SHA the binary was built from.
	Commit = "unknown"
)

// Info is the build metadata reported by the health and version endpoints.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
}

// Current returns the metadata of the running binary.
func Current() Info {
	return Info{Version: Version, Commit: Commit, Go: runtime.Version()}
}
