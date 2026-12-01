package gam

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Cfg is a comment-preserving view of gam.cfg. GAM itself rewrites the file in
// place, so this editor keeps every line it does not have to touch: comments,
// ordering and unknown keys survive a save.
type Cfg struct {
	path  string
	lines []string
	dirty bool
}

// LoadCfg reads gam.cfg. A missing file yields an empty document, which the
// first save creates.
func LoadCfg(path string) (*Cfg, error) {
	cfg := &Cfg{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("gam: cannot read %s: %w", path, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	cfg.lines = lines
	return cfg, nil
}

// Path is the file this document was loaded from.
func (c *Cfg) Path() string { return c.path }

// Exists reports whether the file is already on disk.
func (c *Cfg) Exists() bool {
	_, err := os.Stat(c.path)
	return err == nil
}

// Dirty reports whether Set changed the document since the last save.
func (c *Cfg) Dirty() bool { return c.dirty }

// String renders the document exactly as it will be written.
func (c *Cfg) String() string {
	if len(c.lines) == 0 {
		return ""
	}
	return strings.Join(c.lines, "\n") + "\n"
}

// Sections lists the section names in file order.
func (c *Cfg) Sections() []string {
	out := make([]string, 0, 4)
	for _, line := range c.lines {
		if name, ok := parseHeader(line); ok {
			out = append(out, name)
		}
	}
	return out
}

// HasSection reports whether the section exists (case-insensitively).
func (c *Cfg) HasSection(section string) bool {
	_, _, ok := c.bounds(section)
	return ok
}

// Get returns a value inside a section.
func (c *Cfg) Get(section, key string) (string, bool) {
	start, end, ok := c.bounds(section)
	if !ok {
		return "", false
	}
	for _, line := range c.lines[start+1 : end] {
		foundKey, value, ok := splitAssignment(line)
		if ok && strings.EqualFold(foundKey, key) {
			return value, true
		}
	}
	return "", false
}

// Values returns every assignment of a section.
func (c *Cfg) Values(section string) map[string]string {
	out := map[string]string{}
	start, end, ok := c.bounds(section)
	if !ok {
		return out
	}
	for _, line := range c.lines[start+1 : end] {
		key, value, ok := splitAssignment(line)
		if ok {
			out[key] = value
		}
	}
	return out
}

// bounds returns the index of the header line and the index one past the last
// line of the section.
func (c *Cfg) bounds(section string) (int, int, bool) {
	header := -1
	for index, line := range c.lines {
		name, ok := parseHeader(line)
		if !ok {
			continue
		}
		if header >= 0 {
			return header, index, true
		}
		if strings.EqualFold(name, section) {
			header = index
		}
	}
	if header < 0 {
		return 0, 0, false
	}
	return header, len(c.lines), true
}

// Set writes key = value inside a section, creating either when missing.
func (c *Cfg) Set(section, key, value string) error {
	section = strings.TrimSpace(section)
	key = strings.TrimSpace(key)
	if section == "" {
		return fmt.Errorf("gam: empty section name")
	}
	if key == "" || strings.ContainsAny(key, " \t=:\n\r") {
		return fmt.Errorf("gam: invalid key %q", key)
	}
	if strings.ContainsAny(value, "\n\r") {
		return fmt.Errorf("gam: the value of %s contains a line break", key)
	}
	start, end, ok := c.bounds(section)
	if !ok {
		if len(c.lines) > 0 && strings.TrimSpace(c.lines[len(c.lines)-1]) != "" {
			c.lines = append(c.lines, "")
		}
		c.lines = append(c.lines, "["+section+"]", key+" = "+value)
		c.dirty = true
		return nil
	}
	for index := start + 1; index < end; index++ {
		foundKey, _, isAssignment := splitAssignment(c.lines[index])
		if !isAssignment || !strings.EqualFold(foundKey, key) {
			continue
		}
		c.lines[index] = foundKey + " = " + value
		c.dirty = true
		return nil
	}
	insertAt := end
	if insertAt > start+1 && strings.TrimSpace(c.lines[insertAt-1]) == "" {
		insertAt--
	}
	updated := make([]string, 0, len(c.lines)+1)
	updated = append(updated, c.lines[:insertAt]...)
	updated = append(updated, key+" = "+value)
	updated = append(updated, c.lines[insertAt:]...)
	c.lines = updated
	c.dirty = true
	return nil
}

// RemoveSection deletes a section and its body, keeping every other line as it
// was: comments, blank lines, ordering and unknown keys all survive. Trailing
// blank and comment lines that sit in front of the next header are left in
// place, because they document that section rather than the one being removed.
// It reports whether anything changed.
func (c *Cfg) RemoveSection(section string) bool {
	start, next, ok := c.bounds(section)
	if !ok {
		return false
	}
	end := next
	// A body may end with blank lines and with the comments that introduce the
	// following header; those lines stay, everything before them goes.
	last := next - 1
	for last >= start+1 && strings.TrimSpace(c.lines[last]) == "" {
		last--
	}
	if last >= start+1 {
		trimmed := strings.TrimSpace(c.lines[last])
		if strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
			end = last
			for end > start+1 {
				previous := strings.TrimSpace(c.lines[end-1])
				if previous != "" && !strings.HasPrefix(previous, ";") && !strings.HasPrefix(previous, "#") {
					break
				}
				end--
			}
		}
	}
	// Drop the blank separator above the header so the neighbours keep a single
	// separation between them.
	if start > 0 && strings.TrimSpace(c.lines[start-1]) == "" {
		start--
	}
	updated := make([]string, 0, len(c.lines))
	updated = append(updated, c.lines[:start]...)
	updated = append(updated, c.lines[end:]...)
	c.lines = updated
	c.dirty = true
	return true
}

// Save writes the document atomically with 0600 permissions.
func (c *Cfg) Save() error {
	if !c.dirty {
		return nil
	}
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("gam: cannot create %s: %w", dir, err)
	}
	temp, err := os.CreateTemp(dir, ".gam.cfg-*")
	if err != nil {
		return fmt.Errorf("gam: cannot write %s: %w", c.path, err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err := temp.WriteString(c.String()); err != nil {
		temp.Close()
		return fmt.Errorf("gam: cannot write %s: %w", c.path, err)
	}
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("gam: cannot chmod %s: %w", name, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("gam: cannot close %s: %w", name, err)
	}
	if err := os.Rename(name, c.path); err != nil {
		return fmt.Errorf("gam: cannot replace %s: %w", c.path, err)
	}
	c.dirty = false
	return nil
}

// parseHeader recognises "[section]".
func parseHeader(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
		return "", false
	}
	name := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if name == "" {
		return "", false
	}
	return name, true
}

// splitAssignment recognises "key = value" and "key: value".
func splitAssignment(line string) (string, string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", "", false
	}
	if strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "[") {
		return "", "", false
	}
	index := strings.IndexAny(trimmed, "=:")
	if index <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(trimmed[:index]), strings.TrimSpace(trimmed[index+1:]), true
}
