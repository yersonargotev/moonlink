// Package gh wraps the read-only gh CLI commands MoonLink relies on, run
// through the app.System command runner so tests can script and record them,
// and resolves which profile's token a request to an owner uses (AuthFor).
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

	ghauth "github.com/cli/go-gh/v2/pkg/auth"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// APIScopes are the OAuth scopes MoonLink's reads and writes need.
var APIScopes = []string{"repo", "read:org", "project"}

// GitScopes are the OAuth scopes only setup needs, to upload the SSH
// authentication and signing keys of git over SSH.
var GitScopes = []string{"admin:public_key", "admin:ssh_signing_key"}

// RequiredScopes are the OAuth scopes MoonLink asks for on every account:
// APIScopes, then GitScopes.
var RequiredScopes = slices.Concat(APIScopes, GitScopes)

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

// Auth is the GitHub identity of profile p, using its own gh token.
func Auth(ctx context.Context, sys app.System, p config.Profile) (app.Auth, error) {
	tok, err := Token(ctx, sys, p.Host, p.User)
	if err != nil {
		return app.Auth{}, err
	}
	return app.Auth{Host: p.Host, Token: tok}, nil
}

// AuthFor picks the profile whose owners include owner (an organization or
// user login) and returns it with its GitHub identity.
func AuthFor(ctx context.Context, sys app.System, cfg config.Config, owner string) (config.Profile, app.Auth, error) {
	return NewAuths(sys).AuthFor(ctx, cfg, owner)
}

// Auths resolves the GitHub identities of profiles for one command or one
// refresh: it asks gh for an account's token once, however often the
// identity is needed, and a failed lookup fails the same way every time.
// It is not safe for concurrent use.
type Auths struct {
	sys   app.System
	known map[account]lookup
}

type account struct{ host, user string }

type lookup struct {
	auth app.Auth
	err  error
}

// NewAuths returns an Auths that has looked up no token yet.
func NewAuths(sys app.System) *Auths {
	return &Auths{sys: sys, known: map[account]lookup{}}
}

// Auth is the GitHub identity of profile p, as the package's Auth.
func (s *Auths) Auth(ctx context.Context, p config.Profile) (app.Auth, error) {
	k := account{p.Host, p.User}
	l, ok := s.known[k]
	if !ok {
		l.auth, l.err = Auth(ctx, s.sys, p)
		s.known[k] = l
	}
	return l.auth, l.err
}

// AuthFor picks the profile whose owners include owner (an organization or
// user login) and returns it with its GitHub identity.
func (s *Auths) AuthFor(ctx context.Context, cfg config.Config, owner string) (config.Profile, app.Auth, error) {
	prof, ok := cfg.ProfileFor(owner)
	if !ok {
		return config.Profile{}, app.Auth{}, fmt.Errorf("no profile includes %q; add it to a profile's organizations in %s", owner, config.Path(s.sys))
	}
	auth, err := s.Auth(ctx, prof)
	return prof, auth, err
}

// Env is the environment that makes a gh process use token on host: GH_HOST,
// and the token variable gh reads for that host, which outranks the
// accounts gh has stored.
func Env(host, token string) []string {
	return []string{"GH_HOST=" + NormalizeHost(host), TokenVar(host) + "=" + token}
}

// TokenVar is the variable gh reads a token for host from: GH_TOKEN on
// github.com and GHE.com, GH_ENTERPRISE_TOKEN on GitHub Enterprise Server.
func TokenVar(host string) string {
	if ghauth.IsEnterprise(host) {
		return "GH_ENTERPRISE_TOKEN"
	}
	return "GH_TOKEN"
}

// NormalizeHost is host as gh reads it: lowercased, with any *.github.com
// host taken for github.com.
func NormalizeHost(host string) string { return ghauth.NormalizeHostname(host) }

// MissingScopes returns the scopes of want absent from have.
func MissingScopes(want, have []string) []string {
	var missing []string
	for _, s := range want {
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

// LoginCommand logs in to host in the browser with RequiredScopes, using
// SSH for git without uploading a key (setup manages keys per profile).
func LoginCommand(host string) app.Command {
	return app.Command{
		Name:        "gh",
		Args:        []string{"auth", "login", "-h", host, "-p", "ssh", "--skip-ssh-key", "-w", "-s", strings.Join(RequiredScopes, ",")},
		Interactive: true,
	}
}

// RefreshCommands are the command lines that run `gh auth refresh` with
// extra arguments for user on host. gh refreshes only the active account
// (active, or "" when unknown) and MoonLink never switches accounts
// itself, so for an inactive account they switch, refresh, and switch back.
func RefreshCommands(host, user, active string, extra ...string) []string {
	refresh := strings.TrimSpace(fmt.Sprintf("gh auth refresh -h %s %s", host, strings.Join(extra, " ")))
	if active == "" || strings.EqualFold(active, user) {
		return []string{refresh}
	}
	return []string{
		fmt.Sprintf("gh auth switch -h %s -u %s", host, user),
		refresh,
		fmt.Sprintf("gh auth switch -h %s -u %s", host, active),
	}
}
