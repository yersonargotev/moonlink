package setup

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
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
// already rewrites is left as it is.
func Rewrites(s *Session, p config.Profile, r SSHResult) error {
	type rule struct{ from, to, kept string }
	var rules []rule
	_, err := s.Edit(GitConfigPath(s.App.System), 0o644, func(old string) (string, error) {
		cfg := parseGitConfig(old)
		rules = nil
		var add strings.Builder
		for _, owner := range p.Owners() {
			ru := rule{from: "git@" + p.Host + ":" + owner + "/", to: "git@" + r.Alias + ":" + owner + "/"}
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
func Signing(s *Session, p config.Profile, r SSHResult) error {
	sys := s.App.System
	file := SigningConfigPath(sys, p)
	content := fmt.Sprintf("# Written by moonlink setup: SSH commit signing for profile %s.\n[user]\n\tsigningkey = %s\n[gpg]\n\tformat = ssh\n[commit]\n\tgpgsign = true\n",
		p.Name, gitValue(filepath.ToSlash(r.PublicKeyPath)))
	if _, err := s.Edit(file, 0o644, func(string) (string, error) { return content, nil }); err != nil {
		return err
	}

	patterns := []string{"git@" + r.Alias + ":**"}
	for _, owner := range p.Owners() {
		patterns = append(patterns, "git@"+p.Host+":"+owner+"/**", "https://"+p.Host+"/"+owner+"/**")
	}
	include := filepath.ToSlash(s.Tilde(file))
	if _, err := s.Edit(GitConfigPath(sys), 0o644, func(old string) (string, error) {
		cfg := parseGitConfig(old)
		var add strings.Builder
		for _, pat := range patterns {
			sub := "hasconfig:remote.*.url:" + pat
			if !cfg.has("includeif", sub, "path", include) {
				fmt.Fprintf(&add, "[includeIf %s]\n\tpath = %s\n", gitSubsection(sub), gitValue(include))
			}
		}
		return appendBlock(old, add.String()), nil
	}); err != nil {
		return err
	}
	s.OK("commit signing", "SSH key "+s.Tilde(r.PublicKeyPath)+" in "+p.Name+"'s repositories")
	return nil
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
