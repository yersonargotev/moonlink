// Package apm runs Microsoft APM (https://github.com/microsoft/apm), the
// external tool that installs a repository's packages.
//
// MoonLink's part is the environment. APM picks a token by the owner of each
// dependency and reads GITHUB_APM_PAT_<OWNER> before any other source, but
// on its own it only sees gh's active account. Env gives the apm process one
// such variable per owner of each profile, so every dependency is fetched
// with the token of the profile that reaches its owner. MoonLink never reads
// apm.yml or the lockfile and keeps no package state; see
// docs/adr/0001-delegate-package-installs-to-apm.md.
package apm

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// ErrNotInstalled means the apm binary was not found.
var ErrNotInstalled = errors.New("apm is not installed")

// tokenPrefix starts the per-owner token variables APM reads.
const tokenPrefix = "GITHUB_APM_PAT_"

// Version returns the first line of `apm --version`, or ErrNotInstalled.
func Version(ctx context.Context, sys app.System) (string, error) {
	out, err := sys.Exec(ctx, app.Command{Name: "apm", Args: []string{"--version"}})
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line, nil
}

// InstallCommand is how apm gets installed on platform: the command to run
// (Homebrew on macOS, winget on Windows) and a hint for when that fails. On
// Linux there is no command (ok is false) and the hint is the way to
// install it. Setup runs the command; doctor shows it.
func InstallCommand(platform string) (c app.Command, hint string, ok bool) {
	switch platform {
	case "darwin":
		return app.Command{Name: "brew", Args: []string{"install", "apm"}, Interactive: true},
			"install Homebrew from https://brew.sh, or apm from https://microsoft.github.io/apm", true
	case "windows":
		return app.Command{Name: "winget", Args: []string{"install", "--id", "Microsoft.APM", "--exact", "--source", "winget"}, Interactive: true},
			"install apm from https://microsoft.github.io/apm", true
	}
	return app.Command{}, "install apm with: curl -sSL https://aka.ms/apm-unix | sh", false
}

// Env returns the token variables for the apm process, as KEY=VALUE: one
// GITHUB_APM_PAT_<OWNER> per owner of each profile in cfg, holding that
// profile's gh token. A variable already set in the environment is left to
// the user. notes are the owners that got no token and why, for the user to
// read: a profile gh has no token for, and an owner that two profiles reach
// on different hosts (APM's variable names no host, so the first one wins).
func Env(ctx context.Context, sys app.System, cfg config.Config) (env, notes []string) {
	hosts := map[string]string{} // variable name to the host its token is for
	for _, p := range cfg.Profiles {
		var owners []string
		for _, o := range p.Owners() {
			name := tokenPrefix + envSuffix(o)
			if sys.Getenv(name) != "" {
				continue
			}
			if host, taken := hosts[name]; taken {
				if host != p.Host {
					notes = append(notes, fmt.Sprintf("%s on %s gets no token: %s already holds the one for %s", o, p.Host, name, host))
				}
				continue
			}
			hosts[name] = p.Host
			owners = append(owners, name)
		}
		if len(owners) == 0 {
			continue
		}
		token, err := gh.Token(ctx, sys, p.Host, p.User)
		if err != nil {
			notes = append(notes, fmt.Sprintf("profile %s gets no token: %v", p.Name, err))
			continue
		}
		for _, name := range owners {
			env = append(env, name+"="+token)
		}
	}
	return env, notes
}

// envSuffix spells an owner login the way APM does in its variable names.
func envSuffix(owner string) string {
	return strings.ReplaceAll(strings.ToUpper(owner), "-", "_")
}

// Install is `apm install` with args, attached to the terminal and run in
// the current directory with env.
func Install(args, env []string) app.Command {
	return app.Command{Name: "apm", Args: append([]string{"install"}, args...), Env: env, Interactive: true}
}
