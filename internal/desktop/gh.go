package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
)

// homebrewGH are where Homebrew installs gh on Apple silicon and on Intel.
var homebrewGH = []string{"/opt/homebrew/bin/gh", "/usr/local/bin/gh"}

// ResolveGH returns the absolute path of the gh to run, or "" when there is
// none. An app opened from Finder or the Dock gets a minimal PATH without
// gh, so it looks where the user's terminal would: the login shell's PATH
// ($SHELL, zsh by default), then the Homebrew locations. A candidate counts
// only if `gh --version` runs. MOONLINK_GH, when set, wins without a check:
// verify-moonlink points it at its logging gh shim.
func ResolveGH(ctx context.Context, sys app.System) string {
	if p := sys.Getenv("MOONLINK_GH"); p != "" {
		return p
	}
	candidates := homebrewGH
	if p := loginShellGH(ctx, sys); p != "" {
		candidates = append([]string{p}, homebrewGH...)
	}
	for _, p := range candidates {
		if _, err := sys.Exec(ctx, app.Command{Name: p, Args: []string{"--version"}}); err == nil {
			return p
		}
	}
	return ""
}

// loginShellGH is `command -v gh` in the user's login shell: the last
// absolute path it prints, after whatever the shell's startup files print.
func loginShellGH(ctx context.Context, sys app.System) string {
	shell := sys.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second) // a startup file must not hang the app
	defer cancel()
	out, err := sys.Exec(ctx, app.Command{Name: shell, Args: []string{"-l", "-c", "command -v gh"}})
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "/") {
			return l
		}
	}
	return ""
}
