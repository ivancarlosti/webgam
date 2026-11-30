package gam

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Cfg is a comment-preserving editor for gam.cfg. GAM owns the file, so every
// write keeps unrelated lines (comments, other sections, unknown keys) byte for
// byte and only touches the one key requested.
type Cfg struct {
	path  string
	lines []string
}

// LoadCfg reads gam.cfg; a missing file yields an empty document.
func LoadCfg(path string) (*Cfg, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Cfg{path: path}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gam: cannot read %s: %w", path, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return &Cfg{path: path, lines: lines}, nil
}

// Path returns the file the document was loaded from.
func (c *Cfg) Path() string { return c.path }

// Sections lists the section names in file order, excluding DEFAULT.
func (c *Cfg) Sections() []string {
	var out []string
	for _, line := range c.lines {
		name, ok := sectionName(line)
		if ok && !strings.EqualFold(name, "default") {
			out = append(out, name)
		}
	}
	return out
}

// HasSection reports whether the section exists.
func (c *Cfg) HasSection(name string) bool {
	_, _, ok := c.findSection(name)
	return ok
}

// Get returns the value of key inside section, unquoted.
func (c *Cfg) Get(section, key string) (string, bool) {
	start, end, ok := c.findSection(section)
	if !ok {
		return "", false
	}
	for _, line := range c.lines[start+1 : end] {
		lineKey, value, ok := splitEntry(line)
		if ok && strings.EqualFold(lineKey, key) {
			return unquote(value), true
		}
	}
	return "", false
}

// Set stores key = value inside section, creating the section when needed. The
// value is formatted for GAM's config parser (see FormatValue).
func (c *Cfg) Set(section, key, value string) error {
	if strings.ContainsAny(section, "[]\n\r") || strings.TrimSpace(section) == "" {
		return fmt.Errorf("%w: invalid section %q", ErrBadCommand, section)
	}
	formatted := FormatValue(value)
	start, end, ok := c.findSection(section)
	if !ok {
		if len(c.lines) > 0 && strings.TrimSpace(c.lines[len(c.lines)-1]) != "" {
			c.lines = append(c.lines, "")
		}
		c.lines = append(c.lines, "["+section+"]", key+" = "+formatted)
		return nil
	}
	for i := start + 1; i < end; i++ {
		lineKey, _, ok := splitEntry(c.lines[i])
		if ok && strings.EqualFold(lineKey, key) {
			c.lines[i] = key + " = " + formatted
			return nil
		}
	}
	insertAt := end
	for insertAt > start+1 && strings.TrimSpace(c.lines[insertAt-1]) == "" {
		insertAt--
	}
	c.lines = append(c.lines, "")
	copy(c.lines[insertAt+1:], c.lines[insertAt:])
	c.lines[insertAt] = key + " = " + formatted
	return nil
}

// RemoveSection deletes a whole section, including its trailing blank line.
func (c *Cfg) RemoveSection(name string) {
	start, end, ok := c.findSection(name)
	if !ok {
		return
	}
	if end < len(c.lines) && strings.TrimSpace(c.lines[end]) == "" {
		end++
	}
	c.lines = append(c.lines[:start], c.lines[end:]...)
}

// Save writes the document atomically with 0600 permissions: a half-written
// gam.cfg would break every project at once.
func (c *Cfg) Save() error {
	content := strings.Join(c.lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("gam: cannot create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".gam.cfg-*")
	if err != nil {
		return fmt.Errorf("gam: cannot create a temporary gam.cfg: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return fmt.Errorf("gam: cannot write gam.cfg: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("gam: cannot chmod gam.cfg: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("gam: cannot sync gam.cfg: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("gam: cannot close gam.cfg: %w", err)
	}
	if err := os.Rename(tmpName, c.path); err != nil {
		return fmt.Errorf("gam: cannot replace gam.cfg: %w", err)
	}
	return nil
}

// findSection returns the header index and the exclusive end of a section.
func (c *Cfg) findSection(name string) (int, int, bool) {
	header := -1
	for i, line := range c.lines {
		found, ok := sectionName(line)
		if !ok {
			continue
		}
		if header >= 0 {
			return header, i, true
		}
		if strings.EqualFold(found, name) {
			header = i
		}
	}
	if header >= 0 {
		return header, len(c.lines), true
	}
	return 0, 0, false
}
