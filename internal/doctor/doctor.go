// Package doctor runs MoonLink's read-only health checks per profile: gh
// installed, account logged in, required scopes, SSO per organization, and
// what `moonlink setup` prepares: the SSH key, its Host alias, the key on
// GitHub for authentication and signing (authentication only when commits
// are signed with another key), git URL rewrites, and commit signing. The
// SSH and git checks reuse setup's own detection (setup's inspect.go and
// signing.go), so doctor passes exactly when setup has nothing left to do.
// It also reports the optional tools of the machine (apm), whose absence
// is a warning and never fails the run.
//
// Each profile check has an Area: AreaAPI checks gate MoonLink's reads and
// writes, AreaGit checks only git over SSH. APIOK reports the AreaAPI
// checks alone, so an agent can go on while only git setup is missing; OK
// and the exit status still mean every check passed.
//
// Doctor only reads: it runs `gh --version`, `gh auth status --json hosts`,
// `gh auth token -u <user> --hostname <host>`, and `apm --version`, reads
// files, and makes read-only GitHub API calls. Failed checks carry the exact commands that
// fix them. Setup ends with a doctor Run.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yersonargotev/moonlink/internal/apm"
	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
	"github.com/yersonargotev/moonlink/internal/setup"
)

// Status is a check outcome.
type Status string

const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip" // a prerequisite check failed
	Warn Status = "warn" // an optional tool is missing; the run still passes
)

// Check IDs.
const (
	CheckGHInstalled = "gh_installed"
	CheckLoggedIn    = "logged_in"
	CheckScopes      = "scopes"
	CheckSSO         = "sso"
	CheckGitScopes   = "git_scopes"
	CheckSSHKey      = "ssh_key"
	CheckSSHAlias    = "ssh_alias"
	CheckSSHUpload   = "ssh_upload"
	CheckRewrites    = "git_rewrites"
	CheckSigning     = "commit_signing"
	CheckAPM         = "apm_installed"
)

// Area is what a failing check affects.
type Area string

const (
	// AreaAPI checks gate MoonLink's reads and writes through the GitHub API.
	AreaAPI Area = "api"
	// AreaGit checks only affect git over SSH: cloning, pushing, and signing.
	AreaGit Area = "git"
)

// checkInfo is each check's title in the text output and its Area (none
// for an optional tool).
var checkInfo = map[string]struct {
	title string
	area  Area
}{
	CheckGHInstalled: {"gh installed", AreaAPI},
	CheckLoggedIn:    {"logged in", AreaAPI},
	CheckScopes:      {"scopes", AreaAPI},
	CheckSSO:         {"SSO", AreaAPI},
	CheckGitScopes:   {"git scopes", AreaGit},
	CheckSSHKey:      {"SSH key", AreaGit},
	CheckSSHAlias:    {"SSH alias", AreaGit},
	CheckSSHUpload:   {"key on GitHub", AreaGit},
	CheckRewrites:    {"git rewrites", AreaGit},
	CheckSigning:     {"commit signing", AreaGit},
	CheckAPM:         {"apm installed", ""},
}

// Check is one line of the report. Its JSON form is part of the stable
// `moonlink doctor --json` schema.
type Check struct {
	ID     string   `json:"id"`
	Area   Area     `json:"area,omitempty"` // empty for optional tools
	Org    string   `json:"org,omitempty"`  // set for CheckSSO
	Status Status   `json:"status"`
	Detail string   `json:"detail"`
	Fix    []string `json:"fix,omitempty"` // shell commands to run, in order
}

// ProfileReport holds the checks of one profile.
type ProfileReport struct {
	Name   string  `json:"name"`
	Host   string  `json:"host"`
	User   string  `json:"user"`
	OK     bool    `json:"ok"`    // every check passed
	APIOK  bool    `json:"apiOk"` // every AreaAPI check passed
	Checks []Check `json:"checks"`
}

// Report is the whole doctor run. OK is true when every check of every
// profile passed, APIOK when every AreaAPI check did, so MoonLink's reads
// and writes can work. Optional holds the checks of tools that only some
// commands need; they pass or warn, and never change OK or APIOK.
type Report struct {
	OK       bool            `json:"ok"`
	APIOK    bool            `json:"apiOk"`
	Profiles []ProfileReport `json:"profiles"`
	Optional []Check         `json:"optional"`
}

// Run checks every profile in cfg.
func Run(ctx context.Context, a *app.App, cfg config.Config) Report {
	version, versionErr := gh.Version(ctx, a.System)
	var hosts map[string][]gh.Account
	var statusErr error
	if versionErr == nil {
		hosts, statusErr = gh.Status(ctx, a.System)
	}

	r := Report{OK: true, APIOK: true}
	for _, p := range cfg.Profiles {
		pr := ProfileReport{Name: p.Name, Host: p.Host, User: p.User, OK: true, APIOK: true}
		checks, auth := checkGH(ctx, a, p, version, versionErr, hosts, statusErr)
		pr.Checks = append(checks, checkSetup(ctx, a, p, cfg.Profiles, auth)...)
		for i := range pr.Checks {
			c := &pr.Checks[i]
			c.Area = checkInfo[c.ID].area
			if c.Status == Fail {
				pr.OK = false
				if c.Area == AreaAPI {
					pr.APIOK = false
				}
			}
		}
		r.OK = r.OK && pr.OK
		r.APIOK = r.APIOK && pr.APIOK
		r.Profiles = append(r.Profiles, pr)
	}
	r.Optional = []Check{checkAPM(ctx, a)}
	return r
}

// checkAPM reports apm, which only `moonlink packages install` needs.
func checkAPM(ctx context.Context, a *app.App) Check {
	c := Check{ID: CheckAPM, Status: Warn}
	v, err := apm.Version(ctx, a.System)
	switch {
	case err == nil:
		c.Status, c.Detail = Pass, v
	case !errors.Is(err, apm.ErrNotInstalled):
		c.Detail = err.Error()
	default:
		c.Detail = "apm not found on PATH; only moonlink packages install needs it. Run moonlink setup, or install it yourself"
		if install, hint, ok := apm.InstallCommand(a.System.Platform()); ok {
			c.Fix = []string{install.String()}
		} else {
			c.Detail = "apm not found on PATH; only moonlink packages install needs it; " + hint
		}
	}
	return c
}

// checkGH checks gh and p's account on it. auth is p's GitHub identity,
// nil unless p is logged in.
func checkGH(ctx context.Context, a *app.App, p config.Profile, version string, versionErr error, hosts map[string][]gh.Account, statusErr error) (checks []Check, auth *app.Auth) {
	skipRest := func(reason string) ([]Check, *app.Auth) {
		checks = append(checks, Check{ID: CheckScopes, Status: Skip, Detail: reason})
		for _, org := range p.SSOOrgs() {
			checks = append(checks, Check{ID: CheckSSO, Org: org, Status: Skip, Detail: reason})
		}
		checks = append(checks, Check{ID: CheckGitScopes, Status: Skip, Detail: reason})
		return checks, nil
	}

	switch {
	case errors.Is(versionErr, gh.ErrNotInstalled):
		c := Check{ID: CheckGHInstalled, Status: Fail, Detail: "gh not found on PATH; run moonlink setup, or install it yourself"}
		if install, hint, ok := setup.GHInstall(a.System.Platform()); ok {
			c.Fix = []string{install.String()}
		} else {
			c.Detail = "gh not found on PATH; " + hint
		}
		checks = append(checks, c)
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Skip, Detail: "gh is not installed"})
		return skipRest("gh is not installed")
	case versionErr != nil:
		checks = append(checks, Check{ID: CheckGHInstalled, Status: Fail, Detail: versionErr.Error()})
		checks = append(checks, Check{ID: CheckLoggedIn, Status: Skip, Detail: "gh is not working"})
		return skipRest("gh is not working")
	}
	checks = append(checks, Check{ID: CheckGHInstalled, Status: Pass, Detail: version})

	login := gh.LoginCommand(p.Host).String()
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

	checks = append(checks, checkScopes(CheckScopes, gh.APIScopes, p, acct, active))
	auth = &app.Auth{Host: p.Host, Token: token}
	for _, org := range p.SSOOrgs() {
		checks = append(checks, checkSSO(ctx, a, *auth, p, active, org))
	}
	checks = append(checks, checkScopes(CheckGitScopes, gh.GitScopes, p, acct, active))
	return checks, auth
}

// checkScopes checks that acct, p's account, has every scope of want. The
// fix refreshes the missing ones, switching to acct and back when it is not
// the active account.
func checkScopes(id string, want []string, p config.Profile, acct gh.Account, active string) Check {
	missing := gh.MissingScopes(want, acct.Scopes)
	if len(missing) == 0 {
		return Check{ID: id, Status: Pass, Detail: strings.Join(want, ", ")}
	}
	return Check{
		ID: id, Status: Fail,
		Detail: "missing " + strings.Join(missing, ", "),
		Fix:    gh.RefreshCommands(p.Host, p.User, active, "-s", strings.Join(missing, ",")),
	}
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
		c.Fix = gh.RefreshCommands(p.Host, p.User, active)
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

// checkSetup checks what `moonlink setup` prepares for p, with setup's own
// read-only detection: the same key and signing resolution
// (setup.FindSSH, setup.ResolveSigning), with each use of the account's
// keys listed once for finding the key, resolving the signing, and checking
// the upload. Signing is resolved first, because the upload check depends
// on it. Without auth only MoonLink's own naming is used, and the SSH key
// check says so. Each failure is fixed by re-running setup for p. profiles
// are every profile checked.
func checkSetup(ctx context.Context, a *app.App, p config.Profile, profiles []config.Profile, auth *app.Auth) []Check {
	sys := a.System
	fix := []string{"moonlink setup --profile " + p.Name}
	fail := func(id, detail string) Check { return Check{ID: id, Status: Fail, Detail: detail, Fix: fix} }
	pass := func(id, detail string) Check { return Check{ID: id, Status: Pass, Detail: detail} }
	skip := func(id, reason string) Check { return Check{ID: id, Status: Skip, Detail: reason} }

	account := setup.NewAccountKeys(a.GitHub, func(context.Context) (app.Auth, error) {
		if auth == nil {
			return app.Auth{}, errors.New("not logged in")
		}
		return *auth, nil
	})
	r, err := setup.FindSSH(ctx, sys, p, account)
	if err != nil {
		return []Check{fail(CheckSSHKey, err.Error()), skip(CheckSSHAlias, "ssh config needs fixing"),
			skip(CheckSSHUpload, "ssh config needs fixing"), skip(CheckRewrites, "ssh config needs fixing"),
			skip(CheckSigning, "ssh config needs fixing")}
	}
	signing, signingErr := setup.ResolveSigning(ctx, sys, p, r, account)
	var checks []Check
	_, keyErr := sys.ReadFile(r.KeyPath)
	keyDetail := setup.Tilde(sys, r.KeyPath)
	if o := r.Origin(); o != "" && r.Found != setup.FoundNamed {
		keyDetail += " (" + o + ")"
	}
	if keyErr != nil {
		keyDetail = "no key at " + keyDetail
	}
	if r.Unchecked != nil {
		keyDetail += "; keys in ~/.ssh not compared with the account's: " + r.Unchecked.Error()
	}
	if keyErr == nil {
		checks = append(checks, pass(CheckSSHKey, keyDetail))
	} else {
		checks = append(checks, fail(CheckSSHKey, keyDetail))
	}
	switch {
	case setup.NeedsIdentitiesOnly(p, profiles, r):
		checks = append(checks, Check{ID: CheckSSHAlias, Status: Warn, Fix: fix,
			Detail: fmt.Sprintf("Host %s lacks \"IdentitiesOnly yes\"; other profiles use %s, so ssh may sign in as the wrong account", r.Alias, p.Host)})
	case r.Aliased():
		checks = append(checks, pass(CheckSSHAlias, "Host "+r.Alias))
	default:
		checks = append(checks, fail(CheckSSHAlias, fmt.Sprintf("no Host alias for %s with the profile's key in %s", p.Host, setup.Tilde(sys, setup.SSHConfigPath(sys)))))
	}
	upload := Check{ID: CheckSSHUpload}
	upload.Status, upload.Detail = checkUpload(ctx, a, r, keyErr == nil, account, auth != nil, signing)
	if upload.Status == Fail {
		upload.Fix = fix
	}
	checks = append(checks, upload)

	if all, missing, err := setup.RewritePrefixes(sys, p, r.Alias); err != nil {
		checks = append(checks, fail(CheckRewrites, err.Error()))
	} else if len(missing) > 0 {
		checks = append(checks, fail(CheckRewrites, "no insteadOf rule for "+strings.Join(missing, ", ")))
	} else if len(all) == 0 {
		checks = append(checks, pass(CheckRewrites, "not needed, Host "+r.Alias+" uses "+setup.Tilde(sys, r.KeyPath)))
	} else {
		checks = append(checks, pass(CheckRewrites, strings.Join(all, ", ")+" via "+r.Alias))
	}

	switch {
	case signingErr != nil:
		checks = append(checks, fail(CheckSigning, signingErr.Error()))
	case signing.OK():
		checks = append(checks, pass(CheckSigning, signing.Detail))
	default:
		checks = append(checks, fail(CheckSigning, signing.Detail))
	}
	return checks
}

// checkUpload checks that GitHub has r's key on auth's account for
// authentication, and for signing unless signing found commits signed with
// another key.
func checkUpload(ctx context.Context, a *app.App, r setup.SSHResult, keyExists bool, account *setup.AccountKeys, loggedIn bool, signing setup.SigningResult) (Status, string) {
	switch {
	case !keyExists:
		return Skip, "no key"
	case !loggedIn:
		return Skip, "not logged in"
	}
	pub, err := setup.ReadPublicKey(a.System, r)
	if err != nil {
		return Fail, err.Error()
	}
	uses := signing.Uploads(pub)
	keys, err := account.Uploads(ctx, uses)
	if err != nil {
		return Fail, err.Error()
	}
	missing := setup.MissingUploads(keys, pub, uses)
	if len(missing) == 0 {
		if signing.SignsWithOtherKey(pub) {
			return Pass, "authentication (commits are signed with " + signing.KeyName + ")"
		}
		return Pass, "authentication and signing"
	}
	names := make([]string, len(missing))
	for i, m := range missing {
		names[i] = string(m)
	}
	article := "a"
	if missing[0] == app.SSHKeyAuthentication {
		article = "an"
	}
	return Fail, fmt.Sprintf("not uploaded as %s %s key", article, strings.Join(names, " or "))
}
