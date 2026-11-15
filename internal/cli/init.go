package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
	"github.com/yersonargotev/moonlink/internal/setup"
)

func newInitCmd(a *app.App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create the config file with one profile per gh account",
		Long: `Create the config file from the accounts gh is logged in to: one profile per
account on every host, named after the login, listing the organizations that
account belongs to. Previews the file and asks before writing it. Never
overwrites an existing config.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := config.Path(a.System)
			if _, err := a.System.ReadFile(path); err == nil {
				return fmt.Errorf("%s already exists; edit it instead", path)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			s := setup.NewSession(a, cmd.InOrStdin(), cmd.OutOrStdout(), yes)
			profiles, err := starterProfiles(cmd.Context(), a, s)
			if err != nil {
				return err
			}
			data := config.Format(profiles)
			s.Printf("\n%s:\n\n%s\n", s.Tilde(path), data)
			if err := s.Confirm("Write it?"); err != nil {
				if errors.Is(err, setup.ErrDeclined) {
					s.Printf("\nAborted; nothing was written.\n")
					return exitCode(1)
				}
				return err
			}
			if err := a.System.WriteFile(path, data, 0o600); err != nil {
				return err
			}
			s.Printf(`
Wrote %s. Next steps:
  moonlink setup                         prepare SSH keys, SSO, and signing per profile
  moonlink doctor                        check that every profile works
  moonlink project list                  see the projects you can reach
  moonlink project pin <owner>/<number>  show a project in the TUI sidebar
  moonlink                               open the TUI
`, s.Tilde(path))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "write the config without asking")
	return cmd
}

// starterProfiles builds one profile per gh account, hosts sorted and
// accounts in gh's order. An organization two accounts share stays on the
// first; organizations that cannot be listed are left out with a warning.
func starterProfiles(ctx context.Context, a *app.App, s *setup.Session) ([]config.Profile, error) {
	hosts, err := gh.Status(ctx, a.System)
	if err != nil {
		return nil, err
	}
	var profiles []config.Profile
	owner := map[string]string{} // lowercased org -> login of the profile that has it
	for _, host := range slices.Sorted(maps.Keys(hosts)) {
		accounts := hosts[host]
		active := ""
		for _, acct := range accounts {
			if acct.Active {
				active = acct.Login
			}
		}
		for _, acct := range accounts {
			p := config.Profile{Name: acct.Login, Host: host, User: acct.Login, Organizations: []string{}}
			orgs, err := organizations(ctx, a, host, acct.Login)
			var tokErr tokenError
			switch {
			case errors.As(err, &tokErr):
				s.Printf("! %s on %s: cannot read its gh token (%v); log in again with:\n    gh auth login -h %s\n", acct.Login, host, tokErr.err, host)
			case err != nil:
				s.Printf("! %s on %s: cannot list organizations (%v); fix with:\n", acct.Login, host, err)
				for _, line := range gh.RefreshCommands(host, acct.Login, active, "-s", "read:org") {
					s.Printf("    %s\n", line)
				}
				s.Printf("  then add them to its organizations.\n")
			}
			for _, org := range orgs {
				key := strings.ToLower(org)
				if first, ok := owner[key]; ok {
					s.Printf("! %s also belongs to %s; kept on %s only. Move it in the config to use %s for it.\n", acct.Login, org, first, acct.Login)
					continue
				}
				owner[key] = acct.Login
				p.Organizations = append(p.Organizations, org)
			}
			profiles = append(profiles, p)
		}
	}
	if len(profiles) == 0 {
		return nil, errors.New("gh is not logged in to any account; run `gh auth login` first")
	}
	return profiles, nil
}

func organizations(ctx context.Context, a *app.App, host, login string) ([]string, error) {
	tok, err := gh.Token(ctx, a.System, host, login)
	if err != nil {
		return nil, tokenError{err}
	}
	return a.GitHub.Organizations(ctx, app.Auth{Host: host, Token: tok})
}

// tokenError means gh could not hand out an account's token.
type tokenError struct{ err error }

func (e tokenError) Error() string { return e.err.Error() }
