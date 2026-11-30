package gam

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

// Extraction limits: a GAM tree is ~90 MB; anything far above that is hostile.
const (
	maxExtractedFile = 512 << 20
	maxExtractedAll  = 2 << 30
)

// ExtractTarXZ unpacks a GAM release (a .tar.xz whose root is `gam7/`) into
// dest, flattening that single root directory. Every entry is validated: no
// absolute paths, no `..`, symlinks may only point inside the tree, and the
// total size is bounded. A hostile archive cannot write outside dest.
func ExtractTarXZ(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return fmt.Errorf("gam: cannot open %s: %w", archive, err)
	}
	defer file.Close()

	xzReader, err := xz.NewReader(file)
	if err != nil {
		return fmt.Errorf("gam: %s is not a valid xz stream: %w", archive, err)
	}
	reader := tar.NewReader(xzReader)

	if err := os.MkdirAll(dest, 0o700); err != nil {
		return fmt.Errorf("gam: cannot create %s: %w", dest, err)
	}

	var total int64
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("gam: cannot read the archive: %w", err)
		}
		rel, skip, err := archiveRelativePath(header.Name)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) {
			return fmt.Errorf("gam: archive entry %q escapes the destination", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("gam: cannot create %s: %w", target, err)
			}
		case tar.TypeReg:
			if header.Size > maxExtractedFile {
				return fmt.Errorf("gam: archive entry %q is too large", header.Name)
			}
			total += header.Size
			if total > maxExtractedAll {
				return errors.New("gam: the archive expands beyond the size limit")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("gam: cannot create %s: %w", filepath.Dir(target), err)
			}
			mode := os.FileMode(header.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("gam: cannot create %s: %w", target, err)
			}
			if _, err := io.Copy(out, io.LimitReader(reader, header.Size)); err != nil {
				out.Close()
				return fmt.Errorf("gam: cannot write %s: %w", target, err)
			}
			if err := out.Close(); err != nil {
				return fmt.Errorf("gam: cannot close %s: %w", target, err)
			}
		case tar.TypeSymlink:
			if err := validateSymlink(rel, header.Linkname); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("gam: cannot create %s: %w", filepath.Dir(target), err)
			}
			_ = os.Remove(target)
			if err := os.Symlink(header.Linkname, target); err != nil {
				return fmt.Errorf("gam: cannot create the symlink %s: %w", target, err)
			}
		case tar.TypeLink:
			linkRel, skip, err := archiveRelativePath(header.Linkname)
			if err != nil || skip {
				return fmt.Errorf("gam: invalid hard link target %q", header.Linkname)
			}
			source := filepath.Join(dest, filepath.FromSlash(linkRel))
			if !strings.HasPrefix(source, dest+string(os.PathSeparator)) {
				return fmt.Errorf("gam: hard link %q escapes the destination", header.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("gam: cannot create %s: %w", filepath.Dir(target), err)
			}
			_ = os.Remove(target)
			if err := os.Link(source, target); err != nil {
				return fmt.Errorf("gam: cannot create the hard link %s: %w", target, err)
			}
		default:
			// Devices, FIFOs and sockets are never part of a GAM release.
			continue
		}
	}
	return nil
}

// archiveRelativePath strips the leading `gam7/` component and rejects anything
// that could escape the destination.
func archiveRelativePath(name string) (string, bool, error) {
	cleaned := path.Clean(strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./"))
	if cleaned == "." || cleaned == "" {
		return "", true, nil
	}
	if path.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false, fmt.Errorf("gam: archive entry %q is not a relative path", name)
	}
	parts := strings.SplitN(cleaned, "/", 2)
	if len(parts) < 2 {
		// The root directory itself (gam7) or a top-level file: nothing to do.
		return "", true, nil
	}
	return parts[1], false, nil
}

func validateSymlink(entry, link string) error {
	if path.IsAbs(link) {
		return fmt.Errorf("gam: symlink %q points to an absolute path", entry)
	}
	resolved := path.Clean(path.Join(path.Dir(entry), link))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("gam: symlink %q escapes the archive root", entry)
	}
	return nil
}
