package setup

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// GitConfigPath is the global git config file `git config --global` writes:
// ~/.gitconfig, unless only $XDG_CONFIG_HOME/git/config (default
// ~/.config/git/config) exists.
func GitConfigPath(sys app.System) string {
	home := filepath.Join(sys.Home(), ".gitconfig")
	if fileExists(sys, home) {
		return home
	}
	xdg := sys.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(sys.Home(), ".config")
	}
	if p := filepath.Join(xdg, "git", "config"); fileExists(sys, p) {
		return p
	}
	return home
}

// SigningConfigPath is the git config file MoonLink owns for p's commit
// signing: <config dir>/moonlink/git/<profile>.gitconfig.
func SigningConfigPath(sys app.System, p config.Profile) string {
	return filepath.Join(sys.ConfigDir(), "moonlink", "git", p.Name+".gitconfig")
}

func fileExists(sys app.System, path string) bool {
	_, err := sys.ReadFile(path)
	return err == nil
}

// Rewrites adds a `url.<alias>.insteadOf` rule to the global git config for
// each owner of p (its organizations and its user), so that
// git@<host>:<owner>/ goes through p's SSH alias. A prefix the config
// already rewrites is left as it is. When the alias is the host itself, p's
// URLs already use its key and no rule is needed.
func Rewrites(s *Session, p config.Profile, r SSHResult) error {
	if r.AliasIsHost(p) {
		s.OK("git rewrite", "not needed, Host "+r.Alias+" uses "+s.Tilde(r.KeyPath))
		return nil
	}
	var rules []rewrite
	_, err := s.Edit(GitConfigPath(s.App.System), 0o644, func(old string) (string, error) {
		cfg := parseGitConfig(old)
		rules = nil
		var add strings.Builder
		for _, ru := range rewrites(p, r.Alias) {
			if base, ok := cfg.rewriteOf(ru.from); ok {
				ru.kept = base
			} else {
				fmt.Fprintf(&add, "[url %s]\n\tinsteadOf = %s\n", gitSubsection(ru.to), gitValue(ru.from))
			}
			rules = append(rules, ru)
		}
		return appendBlock(old, add.String()), nil
	})
	if err != nil {
		return err
	}
	for _, ru := range rules {
		if ru.kept != "" && ru.kept != ru.to {
			s.OK("git rewrite", fmt.Sprintf("%s → %s (existing rule kept)", ru.from, ru.kept))
		} else {
			s.OK("git rewrite", ru.from+" → "+ru.to)
		}
	}
	return nil
}

// Signing configures SSH commit signing with p's key in repositories whose
// remote belongs to p: a MoonLink-owned file sets gpg.format, the signing
// key, and commit.gpgsign, and the global git config includes it with
// `includeIf "hasconfig:remote.*.url:…"` (git 2.36 or later) for p's alias
// and owners. Repositories of other profiles and accounts are unaffected.
// A signing setup ResolveSigning reuses is kept and nothing is written; one
// whose key is not on the account is reported, and MoonLink's includes,
// appended last, win over it for p's remotes. account lists the keys of
// p's account.
func Signing(ctx context.Context, s *Session, p config.Profile, r SSHResult, account *AccountKeys) error {
	sys := s.App.System
	current, err := ResolveSigning(ctx, sys, p, r, account)
	if err != nil {
		return err
	}
	switch {
	case current.Found == SigningReused:
		s.OK("commit signing", "reusing "+current.Detail)
		return nil
	case current.Found == SigningUnverified || current.Unchecked != nil:
		s.Printf("  ! commit signing: %s\n", current.Detail)
	}
	sg := signingFor(sys, p, r)
	if _, err := s.Edit(sg.file, 0o644, func(string) (string, error) { return sg.content, nil }); err != nil {
		return err
	}
	if _, err := s.Edit(GitConfigPath(sys), 0o644, func(old string) (string, error) {
		text := sg.fixLegacy(old)
		var add strings.Builder
		for _, sub := range sg.missingIncludes(parseGitConfig(text)) {
			add.WriteString(sg.includeBlock(sub))
		}
		return appendBlock(text, add.String()), nil
	}); err != nil {
		return err
	}
	s.OK("commit signing", "SSH key "+s.Tilde(r.PublicKeyPath)+" in "+p.Name+"'s repositories")
	return nil
}

// rewrite is a `url.<to>.insteadOf = <from>` rule; kept is the base URL of
// a rule the config already has for from.
type rewrite struct{ from, to, kept string }

// rewrites are the rules routing each of p's owners through alias; none
// when alias is p's host, which would rewrite a prefix to itself.
func rewrites(p config.Profile, alias string) []rewrite {
	if strings.EqualFold(alias, p.Host) {
		return nil
	}
	var rules []rewrite
	for _, owner := range p.Owners() {
		rules = append(rules, rewrite{from: "git@" + p.Host + ":" + owner + "/", to: "git@" + alias + ":" + owner + "/"})
	}
	return rules
}

// signing is p's commit signing setup: the MoonLink-owned file with its
// content, and the includeIf conditions that pull it into the global git
// config. legacy maps the alias condition earlier versions wrote to the one
// that replaces it.
type signing struct {
	file, content, include string
	conditions             []string
	legacy                 map[string]string
}

func signingFor(sys app.System, p config.Profile, r SSHResult) signing {
	file := SigningConfigPath(sys, p)
	sg := signing{
		file: file,
		content: fmt.Sprintf("# Written by moonlink setup: SSH commit signing for profile %s.\n[user]\n\tsigningkey = %s\n[gpg]\n\tformat = ssh\n[commit]\n\tgpgsign = true\n",
			p.Name, gitValue(filepath.ToSlash(r.PublicKeyPath))),
		include: filepath.ToSlash(Tilde(sys, file)),
	}
	// An alias that is the host itself would match every repository on the
	// host, other profiles' too; the owner conditions cover p's. git matches
	// with wildmatch's pathname rules, where "**" crosses "/" only as a whole
	// path component, so <alias>:*/** (not <alias>:**, which earlier versions
	// wrote) matches git@<alias>:<owner>/<repo>.
	if !r.AliasIsHost(p) {
		alias := "hasconfig:remote.*.url:git@" + r.Alias + ":*/**"
		sg.conditions = append(sg.conditions, alias)
		sg.legacy = map[string]string{"hasconfig:remote.*.url:git@" + r.Alias + ":**": alias}
	}
	for _, owner := range p.Owners() {
		sg.conditions = append(sg.conditions,
			"hasconfig:remote.*.url:git@"+p.Host+":"+owner+"/**",
			"hasconfig:remote.*.url:https://"+p.Host+"/"+owner+"/**")
	}
	return sg
}

// includeBlock is the includeIf section that includes the file on
// condition, as Signing writes it.
func (sg signing) includeBlock(condition string) string {
	return fmt.Sprintf("[includeIf %s]\n\tpath = %s\n", gitSubsection(condition), gitValue(sg.include))
}

// fixLegacy rewrites, in text, each include of the file on a legacy
// condition, as earlier versions wrote it, to its replacement.
func (sg signing) fixLegacy(text string) string {
	for old, next := range sg.legacy {
		text = strings.ReplaceAll(text, sg.includeBlock(old), sg.includeBlock(next))
	}
	return text
}

// missingIncludes are the conditions cfg does not include the file for.
func (sg signing) missingIncludes(cfg gitConfig) []string {
	var missing []string
	for _, c := range sg.conditions {
		if !cfg.has("includeif", c, "path", sg.include) {
			missing = append(missing, c)
		}
	}
	return missing
}

// appendBlock appends block to text, separated by a blank line. An empty
// block leaves text unchanged.
func appendBlock(text, block string) string {
	switch {
	case block == "":
		return text
	case text == "":
		return block
	case strings.HasSuffix(text, "\n\n"):
		return text + block
	case strings.HasSuffix(text, "\n"):
		return text + "\n" + block
	default:
		return text + "\n\n" + block
	}
}
