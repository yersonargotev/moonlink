// Package gh wraps the read-only gh CLI commands MoonLink relies on, run
// through the app.System command runner so tests can script and record them.
//
// MoonLink never runs `gh auth switch`: each profile's token comes from
// `gh auth token -u <user> --hostname <host>`.
package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// RequiredScopes are the OAuth scopes MoonLink needs on every account.
var RequiredScopes = []string{"repo", "read:org", "project", "admin:public_key", "admin:ssh_signing_key"}

// ErrNotInstalled means the gh binary was not found.
var ErrNotInstalled = errors.New("gh is not installed")

// Version returns the first line of `gh --version`, or ErrNotInstalled.
func Version(ctx context.Context, sys app.System) (string, error) {
	out, err := run(ctx, sys, "--version")
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line, nil
}

// Account is one gh login on a host, from `gh auth status`.
type Account struct {
	Host   string
	Login  string
	Active bool
	OK     bool // gh reports the account's token as valid
	Scopes []string
}

// Status returns every logged-in account, keyed by host.
func Status(ctx context.Context, sys app.System) (map[string][]Account, error) {
	out, err := run(ctx, sys, "auth", "status", "--json", "hosts")
	if err != nil {
		return nil, err
	}
	var raw struct {
		Hosts map[string][]struct {
			Active bool   `json:"active"`
			Host   string `json:"host"`
			Login  string `json:"login"`
			Scopes string `json:"scopes"`
			State  string `json:"state"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse gh auth status: %w", err)
	}
	hosts := map[string][]Account{}
	for host, accts := range raw.Hosts {
		for _, a := range accts {
			var scopes []string
			for s := range strings.SplitSeq(a.Scopes, ",") {
				if s = strings.TrimSpace(s); s != "" {
					scopes = append(scopes, s)
				}
			}
			hosts[host] = append(hosts[host], Account{
				Host: host, Login: a.Login, Active: a.Active, OK: a.State == "success", Scopes: scopes,
			})
		}
	}
	return hosts, nil
}

// Token returns user's token on host, without switching the active account.
func Token(ctx context.Context, sys app.System, host, user string) (string, error) {
	out, err := run(ctx, sys, "auth", "token", "-u", user, "--hostname", host)
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return "", fmt.Errorf("gh auth token returned no token for %s on %s", user, host)
	}
	return tok, nil
}

// MissingScopes returns the RequiredScopes absent from have.
func MissingScopes(have []string) []string {
	var missing []string
	for _, s := range RequiredScopes {
		if !slices.Contains(have, s) {
			missing = append(missing, s)
		}
	}
	return missing
}

// run runs a non-interactive gh command and returns its standard output.
func run(ctx context.Context, sys app.System, args ...string) ([]byte, error) {
	return sys.Exec(ctx, app.Command{Name: "gh", Args: args})
}
