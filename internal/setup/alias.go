package setup

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
)

// mlkDefined matches a line that already defines mlk in any supported shell.
var mlkDefined = regexp.MustCompile(`(?im)^\s*(alias\s+mlk[\s=]|set-alias\s+(-name\s+)?mlk\b|function\s+mlk\b)`)

// shellAlias is where and how the user's shell gets the mlk alias.
type shellAlias struct {
	shell, rcFile, line string
}

// detectShell picks the shell from $SHELL, or PowerShell on Windows.
func detectShell(sys app.System) (shellAlias, bool) {
	home := sys.Home()
	xdg := sys.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	pwshLine := "Set-Alias -Name mlk -Value moonlink"
	shell := strings.TrimSuffix(filepath.Base(strings.ReplaceAll(sys.Getenv("SHELL"), `\`, "/")), ".exe")
	switch shell {
	case "zsh":
		dir := sys.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		return shellAlias{"zsh", filepath.Join(dir, ".zshrc"), "alias mlk=moonlink"}, true
	case "bash":
		return shellAlias{"bash", filepath.Join(home, ".bashrc"), "alias mlk=moonlink"}, true
	case "fish":
		return shellAlias{"fish", filepath.Join(xdg, "fish", "config.fish"), "alias mlk moonlink"}, true
	case "pwsh":
		return shellAlias{"PowerShell", filepath.Join(xdg, "powershell", "Microsoft.PowerShell_profile.ps1"), pwshLine}, true
	}
	if sys.Platform() == "windows" {
		return shellAlias{"PowerShell", filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"), pwshLine}, true
	}
	return shellAlias{shell: shell}, false
}

// MlkAlias optionally adds the `mlk` alias for moonlink to the user's shell
// startup file (zsh, bash, fish, or PowerShell). Declining skips it without
// aborting setup; a file that already defines mlk is left alone.
func MlkAlias(s *Session) error {
	a, ok := detectShell(s.App.System)
	if !ok {
		s.Printf("  - mlk alias: unsupported shell %q; alias mlk to moonlink in your shell yourself\n", a.shell)
		return nil
	}
	block := "# Short alias for moonlink, added by moonlink setup.\n" + a.line + "\n"
	_, err := s.Edit(a.rcFile, 0o644, func(old string) (string, error) {
		if mlkDefined.MatchString(old) {
			return old, nil
		}
		return appendBlock(old, block), nil
	})
	if errors.Is(err, ErrDeclined) {
		s.Printf("  - mlk alias: skipped\n")
		return nil
	}
	if err != nil {
		return err
	}
	s.OK("mlk alias", a.shell+" ("+s.Tilde(a.rcFile)+"; open a new shell to use it)")
	return nil
}
