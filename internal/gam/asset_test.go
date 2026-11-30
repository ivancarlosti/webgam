package gam

import "testing"

func testRelease() *Release {
	return &Release{
		Version: "7.53.01",
		Tag:     "v7.53.01",
		Assets: []Asset{
			{Name: "gam-7.53.01-linux-x86_64-glibc2.35.tar.xz", Arch: "x86_64", GLIBC: "2.35"},
			{Name: "gam-7.53.01-linux-x86_64-glibc2.39.tar.xz", Arch: "x86_64", GLIBC: "2.39"},
			{Name: "gam-7.53.01-linux-x86_64-legacy.tar.xz", Arch: "x86_64", Legacy: true},
			{Name: "gam-7.53.01-linux-arm64-glibc2.35.tar.xz", Arch: "arm64", GLIBC: "2.35"},
		},
	}
}

func TestSelectAsset(t *testing.T) {
	release := testRelease()
	cases := []struct {
		arch    string
		glibc   string
		want    string
		wantErr bool
	}{
		{"amd64", "2.36", "gam-7.53.01-linux-x86_64-glibc2.35.tar.xz", false},
		{"amd64", "2.35", "gam-7.53.01-linux-x86_64-glibc2.35.tar.xz", false},
		{"amd64", "2.39", "gam-7.53.01-linux-x86_64-glibc2.39.tar.xz", false},
		{"amd64", "2.40", "gam-7.53.01-linux-x86_64-glibc2.39.tar.xz", false},
		{"amd64", "2.31", "gam-7.53.01-linux-x86_64-legacy.tar.xz", false},
		{"arm64", "2.36", "gam-7.53.01-linux-arm64-glibc2.35.tar.xz", false},
		{"386", "2.36", "", true},
	}
	for _, tc := range cases {
		asset, err := SelectAsset(release, tc.arch, tc.glibc)
		if tc.wantErr {
			if err == nil {
				t.Errorf("SelectAsset(%s, %s) should fail, got %q", tc.arch, tc.glibc, asset.Name)
			}
			continue
		}
		if err != nil {
			t.Errorf("SelectAsset(%s, %s): %v", tc.arch, tc.glibc, err)
			continue
		}
		if asset.Name != tc.want {
			t.Errorf("SelectAsset(%s, %s) = %q, want %q", tc.arch, tc.glibc, asset.Name, tc.want)
		}
	}
}

func TestSelectAssetWithoutLegacy(t *testing.T) {
	release := &Release{Version: "1.0", Assets: []Asset{
		{Name: "gam-1.0-linux-x86_64-glibc2.39.tar.xz", Arch: "x86_64", GLIBC: "2.39"},
	}}
	if _, err := SelectAsset(release, "amd64", "2.31"); err == nil {
		t.Fatal("a too-new glibc requirement must not be chosen")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"7.53.01", "7.53.01", 0},
		{"7.53.02", "7.53.01", 1},
		{"7.53.01", "7.54.00", -1},
		{"2.35", "2.35.0", 0},
		{"2.39", "2.36", 1},
		{"v7.53.01", "7.53.01", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestPlatformArch(t *testing.T) {
	cases := map[string]string{"amd64": "x86_64", "arm64": "arm64", "386": "386"}
	for goarch, want := range cases {
		if got := PlatformArch(goarch); got != want {
			t.Errorf("PlatformArch(%q) = %q, want %q", goarch, got, want)
		}
	}
}

func TestParseAsset(t *testing.T) {
	asset, ok := parseAsset(githubAsset{
		Name:               "gam-7.53.01-linux-x86_64-glibc2.35.tar.xz",
		BrowserDownloadURL: "https://example.invalid/gam.tar.xz",
		Size:               1234,
		Digest:             "sha256:ABCDEF",
	})
	if !ok {
		t.Fatal("expected the asset to be recognised")
	}
	if asset.Arch != "x86_64" || asset.GLIBC != "2.35" || asset.Legacy {
		t.Fatalf("unexpected asset: %+v", asset)
	}
	if asset.SHA256 != "abcdef" {
		t.Fatalf("digest not normalised: %q", asset.SHA256)
	}
	if _, ok := parseAsset(githubAsset{Name: "gam-7.53.01-macos-universal.pkg"}); ok {
		t.Fatal("non-Linux assets must be ignored")
	}
}

func TestParseGAMVersion(t *testing.T) {
	output := "GAM 7.53.01\nPython: 3.12\nConfig File: /data/gam/gam.cfg, Section: acme\n"
	if got := ParseGAMVersion(output); got != "7.53.01" {
		t.Fatalf("ParseGAMVersion = %q", got)
	}
}
