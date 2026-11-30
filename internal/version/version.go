// Package version carries the build metadata injected by the Dockerfile.
package version

import "runtime"

// Version and Commit are replaced at link time:
//
//	-X github.com/ivancarlosti/webgam/internal/version.Version=<tag>
//	-X github.com/ivancarlosti/webgam/internal/version.Commit=<sha>
var (
	Version = "dev"
	Commit  = "unknown"
)

// Info is the build metadata exposed by GET /api/version and the session view.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
}

// Current returns the metadata of the running binary.
func Current() Info {
	return Info{Version: Version, Commit: Commit, Go: runtime.Version()}
}
