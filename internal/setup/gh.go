package setup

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

// LinuxInstallURL explains how to install gh on Linux distributions.
const LinuxInstallURL = "https://github.com/cli/cli/blob/trunk/docs/install_linux.md"

// GHInstall is how gh gets installed on platform: the command to run
// (Homebrew on macOS, winget on Windows) and a hint for when that fails. On
// Linux there is no command (ok is false) and the hint points at the
// install docs. Setup runs the command; doctor shows it.
func GHInstall(platform string) (c app.Command, hint string, ok bool) {
	switch platform {
	case "darwin":
		return app.Command{Name: "brew", Args: []string{"install", "gh"}, Interactive: true},
			"install Homebrew from https://brew.sh, or gh from https://cli.github.com", true
	case "windows":
		return app.Command{Name: "winget", Args: []string{"install", "--id", "GitHub.cli", "--exact", "--source", "winget"}, Interactive: true},
			"install gh from https://cli.github.com", true
	}
	return app.Command{}, "install gh as described in " + LinuxInstallURL, false
}

// GH makes sure gh is installed: Homebrew on macOS, winget on Windows, and
// install instructions on Linux.
func GH(ctx context.Context, s *Session) error {
	sys := s.App.System
	v, err := gh.Version(ctx, sys)
	if err == nil {
		s.OK("gh", v)
		return nil
	}
	if !errors.Is(err, gh.ErrNotInstalled) {
		return err
	}
	c, hint, ok := GHInstall(sys.Platform())
	if !ok {
		return fmt.Errorf("gh is not installed; %s, then re-run moonlink setup", hint)
	}
	if _, err := s.Do(ctx, "install gh", c); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%w\n%s", err, hint)
		}
		return err
	}
	v, err = gh.Version(ctx, sys)
	if err != nil {
		return fmt.Errorf("gh is still not available after installing it (%w); open a new terminal and re-run moonlink setup", err)
	}
	s.OK("gh", v)
	return nil
}

// Auth makes sure p's account is logged in to gh with the required scopes
// and authorized for SAML SSO in each of p's organizations. When that needs
// a step only the user can take (gh refreshes only the active account, and
// MoonLink never switches accounts), Auth prints the commands to run and
// carries on. It returns the required scopes p's account still lacks, so
// the steps that need them can be skipped until a re-run.
func Auth(ctx context.Context, s *Session, p config.Profile) ([]string, error) {
	acct, active, err := account(ctx, s, p)
	if err != nil {
		return nil, err
	}
	if acct == nil || !acct.OK {
		if _, err := s.Do(ctx, fmt.Sprintf("log in to %s with MoonLink's scopes (sign in as %s in the browser)", p.Host, p.User), gh.LoginCommand(p.Host)); err != nil {
			return nil, err
		}
		if acct, active, err = account(ctx, s, p); err != nil {
			return nil, err
		}
		if acct == nil || !acct.OK {
			return nil, fmt.Errorf("gh is still not logged in as %s on %s; sign in to GitHub as %s and re-run moonlink setup", p.User, p.Host, p.User)
		}
	}
	s.OK("logged in", p.User+" on "+p.Host)

	if missing := gh.MissingScopes(gh.RequiredScopes, acct.Scopes); len(missing) > 0 {
		refreshed, err := refresh(ctx, s, p, active, "add the missing scopes "+strings.Join(missing, ", "), "-s", strings.Join(missing, ","))
		if err != nil {
			return nil, err
		}
		if !refreshed {
			return missing, sso(ctx, s, p, active)
		}
		if acct, _, err = account(ctx, s, p); err != nil {
			return nil, err
		}
		if acct == nil || len(gh.MissingScopes(gh.RequiredScopes, acct.Scopes)) > 0 {
			return nil, fmt.Errorf("%s on %s still lacks scopes after the refresh; re-run moonlink setup", p.User, p.Host)
		}
	}
	s.OK("scopes", strings.Join(gh.RequiredScopes, ", "))

	return nil, sso(ctx, s, p, active)
}

// sso guides SAML SSO authorization for p's organizations that need it.
func sso(ctx context.Context, s *Session, p config.Profile, active string) error {
	token, err := gh.Token(ctx, s.App.System, p.Host, p.User)
	if err != nil {
		return err
	}
	auth := app.Auth{Host: p.Host, Token: token}
	var pending []string
	for _, org := range p.SSOOrgs() {
		access, err := s.App.GitHub.OrgAccess(ctx, auth, org)
		switch {
		case err != nil:
			return fmt.Errorf("check SSO for %s: %w", org, err)
		case access == app.OrgAccessOK:
			s.OK("SSO "+org, "authorized")
		case access == app.OrgAccessSSORequired:
			pending = append(pending, org)
		default:
			s.Printf("  ! SSO %s: organization not found or not visible to %s; check the profile's organizations\n", org, p.User)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	s.Printf("  ! SAML SSO: gh is not authorized for %s. Sign in to each organization first:\n", strings.Join(pending, ", "))
	for _, org := range pending {
		s.Printf("      https://%s/orgs/%s/sso\n", p.Host, org)
	}
	s.Printf("    then re-authorize gh and choose Authorize next to each organization in the browser.\n")
	ok, err := refresh(ctx, s, p, active, "re-authorize gh for SSO")
	if !ok || err != nil {
		return err
	}
	if token, err = gh.Token(ctx, s.App.System, p.Host, p.User); err != nil {
		return err
	}
	auth.Token = token
	for _, org := range pending {
		access, err := s.App.GitHub.OrgAccess(ctx, auth, org)
		if err != nil {
			return fmt.Errorf("check SSO for %s: %w", org, err)
		}
		if access != app.OrgAccessOK {
			s.Printf("  ! SSO %s: still not authorized; doctor will report it\n", org)
			continue
		}
		s.OK("SSO "+org, "authorized")
	}
	return nil
}

// refresh runs `gh auth refresh` when p's account is the active one on its
// host. Otherwise it prints the switch, refresh, and switch-back commands
// for the user and reports false; setup then carries on without them.
func refresh(ctx context.Context, s *Session, p config.Profile, active, what string, extra ...string) (bool, error) {
	cmds := gh.RefreshCommands(p.Host, p.User, active, extra...)
	if len(cmds) == 1 {
		args := append([]string{"auth", "refresh", "-h", p.Host}, extra...)
		if _, err := s.Do(ctx, what, app.Command{Name: "gh", Args: args, Interactive: true}); err != nil {
			return false, err
		}
		return true, nil
	}
	s.Printf("  ! %s: %s is not the active gh account on %s (%s is), and MoonLink never switches accounts. Run:\n", what, p.User, p.Host, active)
	for _, c := range cmds {
		s.Printf("      %s\n", c)
	}
	s.Printf("    then re-run moonlink setup to finish profile %s. Continuing with the steps that do not need it.\n", p.Name)
	return false, nil
}

// account returns p's gh account (nil when not logged in) and the login of
// the active account on p's host.
func account(ctx context.Context, s *Session, p config.Profile) (*gh.Account, string, error) {
	hosts, err := gh.Status(ctx, s.App.System)
	if err != nil {
		return nil, "", err
	}
	var found *gh.Account
	var active string
	for _, a := range hosts[p.Host] {
		if a.Active {
			active = a.Login
		}
		if strings.EqualFold(a.Login, p.User) {
			found = &a
		}
	}
	return found, active, nil
}
