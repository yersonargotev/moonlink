package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/doctor"
	"github.com/yersonargotev/moonlink/internal/setup"
)

func newSetupCmd(a *app.App) *cobra.Command {
	var yes bool
	var profile string
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Prepare this machine for each profile, previewing every change",
		Long: `Prepare this machine for each profile: install gh, log in with the required
scopes, guide SAML SSO, set up the profile's SSH key and host alias, route the
profile's organizations through that alias with git URL rewrites, and sign
commits with the key. Optionally install apm (for moonlink packages install)
and add the mlk alias. Every file change is previewed and backed up, and
re-running changes nothing. Ends with doctor.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profiles, err := selectProfiles(a, profile)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			s := setup.NewSession(a, cmd.InOrStdin(), cmd.OutOrStdout(), yes)
			stop := func(err error) error {
				if errors.Is(err, setup.ErrDeclined) {
					s.Printf("\nAborted; nothing else was changed.\n")
					return exitCode(1)
				}
				return err
			}
			s.Printf("gh\n")
			if err := setup.GH(ctx, s); err != nil {
				return stop(err)
			}
			for _, p := range profiles {
				s.Printf("\n%s (%s on %s)\n", p.Name, p.User, p.Host)
				if err := setupProfile(cmd, s, p); err != nil {
					return stop(fmt.Errorf("profile %s: %w", p.Name, err))
				}
			}
			s.Printf("\napm (optional)\n")
			if err := setup.APM(ctx, s); err != nil {
				return stop(err)
			}
			s.Printf("\nmlk alias (optional)\n")
			if err := setup.MlkAlias(s); err != nil {
				return stop(err)
			}
			s.Printf("\n")
			if s.Changes() == 0 {
				s.Printf("No changes; this machine is already set up.\n")
			} else {
				s.Printf("Applied %d change(s).\n", s.Changes())
			}

			s.Printf("\nDoctor\n\n")
			r := doctor.Run(ctx, a, config.Config{Profiles: profiles})
			if err := printReport(cmd.OutOrStdout(), r); err != nil {
				return err
			}
			if !r.OK {
				return exitCode(1)
			}
			return nil
		},
	}
	cmd.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "apply every change without asking (for automation)")
	cmd.Flags().StringVar(&profile, "profile", "", "set up only this profile (default: every profile)")
	cmd.AddCommand(newSetupSSHCmd(a, &yes))
	return cmd
}

// setupProfile runs the per-profile steps once gh is installed.
func setupProfile(cmd *cobra.Command, s *setup.Session, p config.Profile) error {
	ctx := cmd.Context()
	missing, err := setup.Auth(ctx, s, p)
	if err != nil {
		return err
	}
	r, err := setup.SSH(ctx, s, p, missing)
	if err != nil {
		return err
	}
	if err := setup.Rewrites(s, p, r); err != nil {
		return err
	}
	return setup.Signing(s, p, r)
}

func newSetupSSHCmd(a *app.App, yes *bool) *cobra.Command {
	var profile string
	cmd := &cobra.Command{
		Use:   "ssh",
		Short: "Create, load, and upload a per-profile SSH key and write its host alias",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profiles, err := selectProfiles(a, profile)
			if err != nil {
				return err
			}
			s := setup.NewSession(a, cmd.InOrStdin(), cmd.OutOrStdout(), *yes)
			for i, p := range profiles {
				if i > 0 {
					s.Printf("\n")
				}
				s.Printf("%s (%s on %s)\n", p.Name, p.User, p.Host)
				r, err := setup.SSH(cmd.Context(), s, p, nil)
				if errors.Is(err, setup.ErrDeclined) {
					s.Printf("\nAborted; nothing else was changed.\n")
					return exitCode(1)
				}
				if err != nil {
					return fmt.Errorf("profile %s: %w", p.Name, err)
				}
				s.Printf("  git remote: git@%s:<owner>/<repo>.git\n", r.Alias)
			}
			s.Printf("\n")
			if s.Changes() == 0 {
				s.Printf("No changes; SSH is already set up.\n")
			} else {
				s.Printf("Applied %d change(s).\n", s.Changes())
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "set up only this profile (default: every profile)")
	return cmd
}

// selectProfiles returns every configured profile, or only the named one.
func selectProfiles(a *app.App, name string) ([]config.Profile, error) {
	cfg, err := config.Load(a.System)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return cfg.Profiles, nil
	}
	for _, p := range cfg.Profiles {
		if p.Name == name {
			return []config.Profile{p}, nil
		}
	}
	return nil, fmt.Errorf("no profile named %q in %s", name, config.Path(a.System))
}
