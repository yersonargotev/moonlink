package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/setup"
)

func newSetupCmd(a *app.App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Prepare this machine for each profile, previewing every change",
	}
	cmd.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "apply every change without asking (for automation)")
	cmd.AddCommand(newSetupSSHCmd(a, &yes))
	return cmd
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
				r, err := setup.SSH(cmd.Context(), s, p)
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
