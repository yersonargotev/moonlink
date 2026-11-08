package setup

import (
	"strings"
)

// gitEntry is one `key = value` of a git config file. Section and key are
// lowercased (git compares them case-insensitively); the subsection is
// kept as written (case-sensitive).
type gitEntry struct {
	section, subsection, key, value string
}

// gitConfig is the entries of one git config file, in order. Include
// directives are not followed.
type gitConfig []gitEntry

// has reports whether the config sets key to value in the section.
func (c gitConfig) has(section, subsection, key, value string) bool {
	for _, e := range c {
		if e.section == section && e.subsection == subsection && e.key == key && e.value == value {
			return true
		}
	}
	return false
}

// rewriteOf returns the base URL of the `url.<base>.insteadOf` rule that
// rewrites exactly prefix, if any.
func (c gitConfig) rewriteOf(prefix string) (string, bool) {
	for _, e := range c {
		if e.section == "url" && e.key == "insteadof" && e.value == prefix {
			return e.subsection, true
		}
	}
	return "", false
}

// parseGitConfig reads the entries of a git config file: `[section]`,
// `[section "subsection"]`, and legacy `[section.subsection]` headers,
// `key = value` lines with quotes, escapes, and comments.
func parseGitConfig(text string) gitConfig {
	var c gitConfig
	var section, subsection string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			end := closingBracket(line)
			if end < 0 {
				continue
			}
			section, subsection = parseGitHeader(line[1:end])
			line = strings.TrimSpace(line[end+1:])
		}
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			key, value = line, "true"
		}
		c = append(c, gitEntry{section, subsection, strings.ToLower(strings.TrimSpace(key)), parseGitValue(value)})
	}
	return c
}

// closingBracket is the index of the `]` that ends a section header,
// skipping a quoted subsection.
func closingBracket(line string) int {
	quoted := false
	for i := 1; i < len(line); i++ {
		switch {
		case quoted && line[i] == '\\':
			i++
		case line[i] == '"':
			quoted = !quoted
		case !quoted && line[i] == ']':
			return i
		}
	}
	return -1
}

func parseGitHeader(h string) (section, subsection string) {
	name, rest, quoted := strings.Cut(h, "\"")
	if !quoted {
		name, sub, _ := strings.Cut(h, ".")
		return strings.ToLower(strings.TrimSpace(name)), strings.ToLower(sub)
	}
	var b strings.Builder
	for i := 0; i < len(rest) && rest[i] != '"'; i++ {
		if rest[i] == '\\' && i+1 < len(rest) {
			i++
		}
		b.WriteByte(rest[i])
	}
	return strings.ToLower(strings.TrimSpace(name)), b.String()
}

// parseGitValue unquotes a value and drops a trailing comment.
func parseGitValue(v string) string {
	var b strings.Builder
	quoted := false
	pending := "" // whitespace kept only if more value follows
	for i := 0; i < len(v); i++ {
		ch := v[i]
		switch {
		case ch == '"':
			quoted = !quoted
			continue
		case !quoted && (ch == '#' || ch == ';'):
			return strings.TrimSpace(b.String())
		case ch == '\\' && i+1 < len(v):
			i++
			ch = map[byte]byte{'n': '\n', 't': '\t', 'b': '\b'}[v[i]]
			if ch == 0 {
				ch = v[i]
			}
		case !quoted && (ch == ' ' || ch == '\t'):
			pending += string(ch)
			continue
		}
		if b.Len() > 0 {
			b.WriteString(pending)
		}
		pending = ""
		b.WriteByte(ch)
	}
	return b.String()
}

// gitSubsection quotes a subsection name for a section header.
func gitSubsection(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// gitValue writes v as a git config value, quoting it when needed.
func gitValue(v string) string {
	if v == strings.TrimSpace(v) && !strings.ContainsAny(v, "#;\"\\") {
		return v
	}
	return gitSubsection(v)
}
