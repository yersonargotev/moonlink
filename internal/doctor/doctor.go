// Package doctor runs MoonLink's read-only health checks per profile: gh
// installed, account logged in, required scopes, and SSO per organization.
//
// Doctor only reads: it runs `gh --version`, `gh auth status --json hosts`,
// and `gh auth token -u <user> --hostname <host>`, plus read-only GitHub API
// calls. Failed checks carry the exact commands that fix them. Setup
// (ticket 12) reuses these checks to decide what to change.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/gh"
)

// Status is a check outcome.
type Status string

const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip" // a prerequisite check failed
)

// Check IDs.
const (
	CheckGHInstalled = "gh_installed"
	CheckLoggedIn    = "logged_in"
	CheckScopes      = "scopes"
	CheckSSO         = "sso"
)

// Check is one line of the report. Its JSON form is part of the stable
// `moonlink doctor --json` schema.
type Check struct {
	ID     string   `json:"id"`
	Org    string   `json:"org,omitempty"` // set for CheckSSO
	Status Status   `json:"status"`
	Detail string   `json:"detail"`
	Fix    []string `json:"fix,omitempty"` // shell commands to run, in order
}

// ProfileReport holds the checks of one profile.
type ProfileReport struct {
	Name   string  `json:"name"`
	Host   string  `json:"host"`
	User   string  `json:"user"`
	OK     bool    `json:"ok"`
	Checks []Check `json:"checks"`
}

// Report is the whole doctor run.
type Report struct {
	OK       bool            `json:"ok"`
	Profiles []ProfileReport `json:"profiles"`
}

// Run checks every profile in cfg.
func Run(ctx context.Context, a *app.App, cfg config.Config) Report {
	version, versionErr := gh.Version(ctx, a.System)
	var hosts map[string][]gh.Account
	var statusErr error
	if versionErr == nil {
		hosts, statusErr = gh.Status(ctx, a.System)
	}

	r := Report{OK: true}
	for _, p := range cfg.Profiles {
		pr := ProfileReport{Name: p.Name, Host: p.Host, User: p.User}
		pr.Checks = checkProfile(ctx, a, p, version, versionErr, hosts, statusErr)
		pr.OK = true
		for _, c := range pr.Checks {
			if c.Status == Fail {
				pr.OK = false
				r.OK = false
			}
		}
		r.Profiles = append(r.Profiles, pr)
	}
	return r
}

func checkProfile(ctx context.Context, a *app.App, p config.Profile, version string, versionErr error, hosts map[string][]gh.Account, statusErr error) []Check {
	var checks []Check
	skipRest := func(reason string) []Check {
		checks = append(checks, Check{ID: CheckScopes, Status: Skip, Detail: reason})
		for _, org := range p.Organizations {
			checks = append(checks, Check{ID: CheckSSO, Org: org, Status: Skip, Detail: reason})
		}
		return checks
	}

	switch {
	case errors.Is(versionErr, gh.ErrNotInstalled):
		checks = append(checks, Check{
			ID: CheckGHInstalled, Status: Fail,
			Detail: "gh not found on PATH; see https://cli.github.com for other platforms",
			Fix:    []string{"brew install gh"},
		})
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Skip, Detail: "gh is not installed"})
		return skipRest("gh is not installed")
	case versionErr != nil:
		checks = append(checks, Check{ID: CheckGHInstalled, Status: Fail, Detail: versionErr.Error()})
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Skip, Detail: "gh is not working"})
		return skipRest("gh is not working")
	}
	checks = append(checks, Check{ID: CheckGHInstalled, Status: Pass, Detail: version})

	login := loginCommand(p.Host)
	if statusErr != nil {
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Fail, Detail: statusErr.Error()})
		return skipRest("auth status unavailable")
	}
	acct, active, found := findAccount(hosts[p.Host], p.User)
	if !found {
		checks = append(checks, Check{
			ID: CheckLoggedIn, Status: Fail,
			Detail: fmt.Sprintf("%s is not logged in to %s", p.User, p.Host),
			Fix:    []string{login},
		})
		return skipRest("not logged in")
	}
	if !acct.OK {
		checks = append(checks, Check{
			ID: CheckLoggedIn, Status: Fail,
			Detail: fmt.Sprintf("gh reports the token of %s on %s as invalid", p.User, p.Host),
			Fix:    []string{login},
		})
		return skipRest("not logged in")
	}
	token, err := gh.Token(ctx, a.System, p.Host, p.User)
	if err != nil {
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Fail, Detail: err.Error(), Fix: []string{login}})
		return skipRest("no token")
	}
	checks = append(checks, Check{ID: CheckLoggedIn, Status: Pass, Detail: fmt.Sprintf("%s on %s", p.User, p.Host)})

	if missing := gh.MissingScopes(acct.Scopes); len(missing) > 0 {
		checks = append(checks, Check{
			ID: CheckScopes, Status: Fail,
			Detail: "missing " + strings.Join(missing, ", "),
			Fix:    refreshCommands(p, active, "-s", strings.Join(missing, ",")),
		})
	} else {
		checks = append(checks, Check{ID: CheckScopes, Status: Pass, Detail: strings.Join(gh.RequiredScopes, ", ")})
	}

	auth := app.Auth{Host: p.Host, Token: token}
	for _, org := range p.Organizations {
		checks = append(checks, checkSSO(ctx, a, auth, p, active, org))
	}
	return checks
}

func checkSSO(ctx context.Context, a *app.App, auth app.Auth, p config.Profile, active, org string) Check {
	c := Check{ID: CheckSSO, Org: org}
	access, err := a.GitHub.OrgAccess(ctx, auth, org)
	switch {
	case err != nil:
		c.Status, c.Detail = Fail, err.Error()
	case access == app.OrgAccessOK:
		c.Status, c.Detail = Pass, "authorized"
	case access == app.OrgAccessSSORequired:
		c.Status = Fail
		c.Detail = fmt.Sprintf("token not authorized for SAML SSO; sign in at https://%s/orgs/%s/sso, then re-authorize gh", p.Host, org)
		c.Fix = refreshCommands(p, active)
	default:
		c.Status, c.Detail = Fail, fmt.Sprintf("organization %s not found or not visible to %s", org, p.User)
	}
	return c
}

// findAccount returns user's account among accts and the login of the
// host's active account.
func findAccount(accts []gh.Account, user string) (acct gh.Account, active string, found bool) {
	for _, a := range accts {
		if a.Active {
			active = a.Login
		}
		if strings.EqualFold(a.Login, user) {
			acct, found = a, true
		}
	}
	return acct, active, found
}

func loginCommand(host string) string {
	return fmt.Sprintf("gh auth login -h %s -s %s", host, strings.Join(gh.RequiredScopes, ","))
}

// refreshCommands returns the commands that run `gh auth refresh` for p.
// gh refreshes only the active account and MoonLink never switches
// accounts itself, so for an inactive account the user is told to switch,
// refresh, and switch back.
func refreshCommands(p config.Profile, active string, extra ...string) []string {
	refresh := strings.TrimSpace(fmt.Sprintf("gh auth refresh -h %s %s", p.Host, strings.Join(extra, " ")))
	if active == "" || strings.EqualFold(active, p.User) {
		return []string{refresh}
	}
	return []string{
		fmt.Sprintf("gh auth switch -h %s -u %s", p.Host, p.User),
		refresh,
		fmt.Sprintf("gh auth switch -h %s -u %s", p.Host, active),
	}
}
