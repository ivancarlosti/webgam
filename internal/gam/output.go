package gam

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// ansiSequence matches CSI/OSC escapes so the web UI receives plain text.
var ansiSequence = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07]*\x07|[@-_])`)

// NormalizeOutput makes a PTY chunk safe to store and render: escapes and NUL
// bytes removed, CRLF and lone CR turned into LF, invalid UTF-8 repaired.
func NormalizeOutput(chunk string) string {
	if chunk == "" {
		return ""
	}
	chunk = ansiSequence.ReplaceAllString(chunk, "")
	chunk = strings.ReplaceAll(chunk, "\x00", "")
	chunk = strings.ReplaceAll(chunk, "\r\n", "\n")
	chunk = strings.ReplaceAll(chunk, "\r", "\n")
	if !utf8.ValidString(chunk) {
		chunk = strings.ToValidUTF8(chunk, "\uFFFD")
	}
	return chunk
}
