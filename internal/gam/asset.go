package gam

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	assetGLIBC = regexp.MustCompile(`glibc([0-9]+\.[0-9]+)`)
	assetArch  = regexp.MustCompile(`-linux-(x86_64|aarch64|arm64|i686|armv7l)-`)
)

func parseAsset(asset githubAsset) (Asset, bool) {
	if !strings.HasPrefix(asset.Name, "gam-") || !strings.Contains(asset.Name, "-linux-") {
		return Asset{}, false
	}
	archMatch := assetArch.FindStringSubmatch(asset.Name)
	if archMatch == nil {
		return Asset{}, false
	}
	out := Asset{
		Name:   asset.Name,
		URL:    asset.BrowserDownloadURL,
		Size:   asset.Size,
		Arch:   archMatch[1],
		Legacy: strings.Contains(asset.Name, "-legacy"),
	}
	if match := assetGLIBC.FindStringSubmatch(asset.Name); match != nil {
		out.GLIBC = match[1]
	}
	if digest := strings.TrimSpace(asset.Digest); digest != "" {
		if _, value, found := strings.Cut(digest, ":"); found {
			out.SHA256 = strings.ToLower(value)
		} else {
			out.SHA256 = strings.ToLower(digest)
		}
	}
	return out, true
}

// PlatformArch maps runtime.GOARCH to the architecture GAM uses in asset names.
func PlatformArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x86_64"
	case "arm64":
		// GAM publishes `-linux-arm64-…`, not `aarch64`.
		return "arm64"
	default:
		return goarch
	}
}

// SelectAsset picks the best archive for the architecture and glibc level: the
// highest glibc requirement that is still satisfied by the host, else the
// legacy build. It refuses to guess when nothing matches.
func SelectAsset(release *Release, goarch, glibc string) (Asset, error) {
	if release == nil || len(release.Assets) == 0 {
		return Asset{}, errors.New("gam: the release has no Linux asset")
	}
	arch := PlatformArch(goarch)
	var candidates []Asset
	for _, asset := range release.Assets {
		if asset.Arch == arch {
			candidates = append(candidates, asset)
		}
	}
	if len(candidates) == 0 {
		return Asset{}, fmt.Errorf("gam: release %s has no %s asset", release.Version, arch)
	}
	var best *Asset
	for i := range candidates {
		asset := candidates[i]
		if asset.GLIBC == "" || CompareVersions(asset.GLIBC, glibc) > 0 {
			continue
		}
		if best == nil || CompareVersions(asset.GLIBC, best.GLIBC) > 0 {
			best = &candidates[i]
		}
	}
	if best != nil {
		return *best, nil
	}
	for _, asset := range candidates {
		if asset.Legacy {
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("gam: no asset of release %s works with glibc %s on %s", release.Version, glibc, arch)
}

// CompareVersions compares dotted numeric versions. Missing components count as
// zero, so 2.35 == 2.35.0 and 2.39 > 2.36.
func CompareVersions(a, b string) int {
	split := func(value string) []int {
		parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(value, "v")), ".")
		out := make([]int, 0, len(parts))
		for _, part := range parts {
			number := 0
			for _, r := range part {
				if r < '0' || r > '9' {
					break
				}
				number = number*10 + int(r-'0')
			}
			out = append(out, number)
		}
		return out
	}
	left, right := split(a), split(b)
	for i := 0; i < len(left) || i < len(right); i++ {
		var l, r int
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if l < r {
			return -1
		}
		if l > r {
			return 1
		}
	}
	return 0
}
