// Package display prepares user-sourced text (titles, repos, statuses,
// logins, branches from GitHub) for drawing in a terminal. It is applied
// at render time only: --json output and the cache keep what GitHub
// returned.
package display

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Clean makes s safe to draw: tab, newline, and carriage return each become
// one space; every other C0 control, DEL, and C1 control is removed, so no
// escape sequence or bell reaches the terminal; and bidi embedding,
// override, and isolate characters (U+202A–U+202E, U+2066–U+2069) are
// removed. Zero-width joiners and variation selectors are kept, so emoji
// sequences survive.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f),
			r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return -1
		}
		return r
	}, s)
}

// CleanBlock is Clean for multi-line text such as a Markdown body: it keeps
// newlines, drops carriage returns (so CRLF becomes LF), and expands each
// tab to four spaces.
func CleanBlock(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = Clean(strings.ReplaceAll(l, "\t", "    "))
	}
	return strings.Join(lines, "\n")
}

// ForWcWidth rewrites the grapheme clusters of s whose grapheme width and
// wcwidth differ so that the two agree, leaving every other cluster as is.
// Lip Gloss always measures by grapheme width, while a terminal that has
// not reported Unicode core mode 2027 is drawn by wcwidth; text passed
// through ForWcWidth measures the same either way. A cluster first loses
// its zero-width joiners and variation selectors (👩‍💻 becomes 👩💻); a part
// that still disagrees keeps only its first rune (👍🏽 becomes 👍), or
// becomes U+FFFD if even that disagrees. s must hold no escape sequences.
func ForWcWidth(s string) string {
	var b strings.Builder
	for s != "" {
		cluster, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		s = s[len(cluster):]
		if agrees(cluster) {
			b.WriteString(cluster)
			continue
		}
		rest := strings.Map(func(r rune) rune {
			if r == '\u200d' || (r >= 0xfe00 && r <= 0xfe0f) {
				return -1
			}
			return r
		}, cluster)
		for rest != "" {
			part, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			rest = rest[len(part):]
			if first, _ := utf8.DecodeRuneInString(part); !agrees(part) {
				part = "�"
				if agrees(string(first)) {
					part = string(first)
				}
			}
			b.WriteString(part)
		}
	}
	return b.String()
}

// agrees reports whether s measures the same by grapheme width and wcwidth.
func agrees(s string) bool { return ansi.StringWidth(s) == ansi.StringWidthWc(s) }
