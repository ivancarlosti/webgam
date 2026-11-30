package gam

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

type tarEntry struct {
	name string
	body string
	typ  byte
	link string
	mode int64
}

func writeArchive(t *testing.T, entries []tarEntry) string {
	t.Helper()
	var buf bytes.Buffer
	xw, err := xz.NewWriter(&buf)
	if err != nil {
		t.Fatalf("xz writer: %v", err)
	}
	tw := tar.NewWriter(xw)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = 0o755
		}
		header := &tar.Header{Name: entry.name, Mode: mode, Size: int64(len(entry.body)), Typeflag: entry.typ, Linkname: entry.link}
		if entry.typ == tar.TypeDir {
			header.Size = 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("tar header %q: %v", entry.name, err)
		}
		if entry.body != "" {
			if _, err := tw.Write([]byte(entry.body)); err != nil {
				t.Fatalf("tar body %q: %v", entry.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := xw.Close(); err != nil {
		t.Fatalf("xz close: %v", err)
	}
	path := filepath.Join(t.TempDir(), "gam.tar.xz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return path
}

func TestExtractTarXZ(t *testing.T) {
	archive := writeArchive(t, []tarEntry{
		{name: "gam7/", typ: tar.TypeDir},
		{name: "gam7/gam", body: "#!/bin/sh\necho GAM 7.53.01\n"},
		{name: "gam7/lib/", typ: tar.TypeDir},
		{name: "gam7/lib/libfoo.so", body: "binary", mode: 0o644},
		{name: "gam7/lib/link.so", typ: tar.TypeSymlink, link: "libfoo.so"},
		{name: "gam7/cacerts.pem", body: "certs", mode: 0o644},
	})
	dest := filepath.Join(t.TempDir(), "tree")
	if err := ExtractTarXZ(archive, dest); err != nil {
		t.Fatalf("extract: %v", err)
	}
	info, err := os.Stat(filepath.Join(dest, "gam"))
	if err != nil {
		t.Fatalf("gam missing: %v", err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("gam must be executable, got %o", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dest, "lib", "libfoo.so")); err != nil {
		t.Fatalf("lib missing: %v", err)
	}
	link, err := os.Readlink(filepath.Join(dest, "lib", "link.so"))
	if err != nil || link != "libfoo.so" {
		t.Fatalf("symlink not preserved: %q %v", link, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "cacerts.pem")); err != nil {
		t.Fatalf("cacerts missing: %v", err)
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	cases := [][]tarEntry{
		{{name: "gam7/", typ: tar.TypeDir}, {name: "gam7/../../evil.sh", body: "nope"}},
		{{name: "/etc/evil", body: "nope"}},
		{{name: "gam7/", typ: tar.TypeDir}, {name: "gam7/link", typ: tar.TypeSymlink, link: "../../etc/passwd"}},
	}
	for i, entries := range cases {
		archive := writeArchive(t, entries)
		dest := filepath.Join(t.TempDir(), "tree")
		if err := ExtractTarXZ(archive, dest); err == nil {
			t.Errorf("case %d: extraction should have failed", i)
		}
	}
}

func TestExtractRejectsGarbage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.tar.xz")
	if err := os.WriteFile(path, []byte(strings.Repeat("not xz", 100)), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := ExtractTarXZ(path, filepath.Join(t.TempDir(), "tree")); err == nil {
		t.Fatal("garbage must not extract")
	}
}
