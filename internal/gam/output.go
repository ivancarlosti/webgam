package gam

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
)

var (
	// csiPattern matches colour and cursor sequences: ESC [ ... letter.
	csiPattern = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")
	// oscPattern matches window-title style sequences: ESC ] ... BEL|ESC \.
	oscPattern = regexp.MustCompile("\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")
	// shortEscapes matches the remaining two byte escapes.
	shortEscapes = regexp.MustCompile("\x1b[@-_]")
)

// Normalize strips the terminal decoration GAM produces (colour, cursor moves,
// progress bars) so the browser receives plain text.
func Normalize(text string) string {
	if text == "" {
		return ""
	}
	text = oscPattern.ReplaceAllString(text, "")
	text = csiPattern.ReplaceAllString(text, "")
	text = shortEscapes.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "\r", "")
	var builder strings.Builder
	builder.Grow(len(text))
	for _, r := range text {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// Buffer accumulates output up to a byte limit, keeping the most recent bytes:
// when a command exceeds the limit the error at the end is what matters.
type Buffer struct {
	mu        sync.Mutex
	max       int
	data      []byte
	truncated bool
}

// NewBuffer returns a buffer that keeps at most max bytes.
func NewBuffer(max int) *Buffer {
	if max < 1024 {
		max = 1024
	}
	return &Buffer{max: max}
}

// Append adds text, discarding the oldest bytes when the limit is exceeded.
func (b *Buffer) Append(text string) {
	if text == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, text...)
	if len(b.data) > b.max {
		excess := len(b.data) - b.max
		b.data = append(b.data[:0], b.data[excess:]...)
		b.truncated = true
	}
}

// String returns what has been kept.
func (b *Buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

// Len is the number of bytes kept.
func (b *Buffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.data)
}

// Truncated reports whether the buffer dropped output.
func (b *Buffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}
