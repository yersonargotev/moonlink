package setup

import (
	"slices"
	"strings"
)

// sshHostBlock is one `Host` block of an ssh config file. Only the keywords
// the SSH step needs are kept. Include directives are not followed.
type sshHostBlock struct {
	patterns       []string
	hostNameValue  string
	identityFiles  []string
	identitiesOnly bool
	line           int // index of the Host line in the file
}

func (b sshHostBlock) hasPattern(p string) bool {
	for _, q := range b.patterns {
		if strings.EqualFold(q, p) {
			return true
		}
	}
	return false
}

// alias is the first pattern without wildcards or negation.
func (b sshHostBlock) alias() string {
	for _, p := range b.patterns {
		if !strings.ContainsAny(p, "*?!") {
			return p
		}
	}
	return ""
}

// hostName is where the block connects: HostName, or the alias itself.
func (b sshHostBlock) hostName() string {
	if b.hostNameValue != "" {
		return b.hostNameValue
	}
	return b.alias()
}

// sshKeyword splits a config line into its lowercased keyword and value
// ("Key value", "Key=value", or "Key = value"). Comments and blanks yield "".
func sshKeyword(line string) (keyword, value string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", ""
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), ""
	}
	keyword, value = line[:i], strings.TrimSpace(line[i:])
	value = strings.TrimSpace(strings.TrimPrefix(value, "="))
	return strings.ToLower(keyword), value
}

func unquoteFields(value string) []string {
	var out []string
	for f := range strings.FieldsSeq(value) {
		out = append(out, strings.Trim(f, `"`))
	}
	return out
}

// parseSSHConfig returns the Host blocks of an ssh config file. Match
// blocks end the current Host block and are skipped.
func parseSSHConfig(text string) []sshHostBlock {
	var blocks []sshHostBlock
	var cur *sshHostBlock
	i := -1
	for line := range strings.SplitSeq(text, "\n") {
		i++
		kw, v := sshKeyword(line)
		switch kw {
		case "host":
			blocks = append(blocks, sshHostBlock{patterns: unquoteFields(v), line: i})
			cur = &blocks[len(blocks)-1]
		case "match":
			cur = nil
		case "hostname":
			if cur != nil && cur.hostNameValue == "" {
				cur.hostNameValue = strings.Trim(v, `"`)
			}
		case "identityfile":
			if cur != nil {
				cur.identityFiles = append(cur.identityFiles, strings.Trim(v, `"`))
			}
		case "identitiesonly":
			if cur != nil && strings.EqualFold(strings.Trim(v, `"`), "yes") {
				cur.identitiesOnly = true
			}
		}
	}
	return blocks
}

// hostBlockText is the Host block MoonLink writes. macOS also keeps the
// passphrase in the keychain.
func hostBlockText(platform, alias, host, identityFile string) string {
	var b strings.Builder
	b.WriteString("Host " + alias + "\n")
	b.WriteString("  HostName " + host + "\n")
	b.WriteString("  User git\n")
	b.WriteString("  IdentityFile " + identityFile + "\n")
	b.WriteString("  IdentitiesOnly yes\n")
	b.WriteString("  AddKeysToAgent yes\n")
	if platform == "darwin" {
		b.WriteString("  UseKeychain yes\n")
	}
	return b.String()
}

// insertHostBlock puts block before the first Host or Match line, so the
// file's global options stay global and the alias wins over later
// `Host *` defaults. Without blocks it is appended.
func insertHostBlock(cfg, block string) string {
	offset := 0
	for line := range strings.SplitAfterSeq(cfg, "\n") {
		if kw, _ := sshKeyword(line); kw == "host" || kw == "match" {
			return cfg[:offset] + block + "\n" + cfg[offset:]
		}
		offset += len(line)
	}
	return appendBlock(cfg, block)
}

// addIdentitiesOnly adds "IdentitiesOnly yes" under the Host line of the
// first block named alias. A block that already has it is left alone.
func addIdentitiesOnly(cfg, alias string) string {
	for _, b := range parseSSHConfig(cfg) {
		if !b.hasPattern(alias) {
			continue
		}
		if b.identitiesOnly {
			return cfg
		}
		lines := strings.SplitAfter(cfg, "\n")
		if !strings.HasSuffix(lines[b.line], "\n") {
			lines[b.line] += "\n"
		}
		lines = slices.Insert(lines, b.line+1, "  IdentitiesOnly yes\n")
		return strings.Join(lines, "")
	}
	return cfg
}
