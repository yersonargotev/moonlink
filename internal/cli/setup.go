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
profile's owners (organizations, user, and collaborator_owners) through that
alias with git URL rewrites, and sign commits with the key. Optionally install apm (for moonlink packages install)
and add the mlk alias. Every file change is previewed and backed up, and
re-running changes nothing. Ends with doctor.

` + sshReuseHelp + "\n\n" + signingReuseHelp,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profiles, all, err := selectProfiles(a, profile)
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
				if err := setupProfile(cmd, s, p, all); err != nil {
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
			if err := r.WriteText(cmd.OutOrStdout()); err != nil {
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

// setupProfile runs the per-profile steps once gh is installed. all are
// every configured profile.
func setupProfile(cmd *cobra.Command, s *setup.Session, p config.Profile, all []config.Profile) error {
	ctx := cmd.Context()
	missing, err := setup.Auth(ctx, s, p)
	if err != nil {
		return err
	}
	account := setup.ProfileKeys(s.App.System, s.App.GitHub, p)
	r, err := setup.SSH(ctx, s, p, all, missing, account)
	if err != nil {
		return err
	}
	if err := setup.Rewrites(s, p, r); err != nil {
		return err
	}
	return setup.Signing(ctx, s, p, r, account)
}

func newSetupSSHCmd(a *app.App, yes *bool) *cobra.Command {
	var profile string
	cmd := &cobra.Command{
		Use:   "ssh",
		Short: "Find or create, load, and upload a per-profile SSH key and write its host alias",
		Long: `Make sure each profile has an SSH key loaded in the agent, uploaded to its
account for authentication and signing (authentication only when commits are
signed with another key, as moonlink setup reuses), and reachable through a
Host in ~/.ssh/config.

` + sshReuseHelp,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profiles, all, err := selectProfiles(a, profile)
			if err != nil {
				return err
			}
			s := setup.NewSession(a, cmd.InOrStdin(), cmd.OutOrStdout(), *yes)
			for i, p := range profiles {
				if i > 0 {
					s.Printf("\n")
				}
				s.Printf("%s (%s on %s)\n", p.Name, p.User, p.Host)
				r, err := setup.SSH(cmd.Context(), s, p, all, nil, setup.ProfileKeys(a.System, a.GitHub, p))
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

// sshReuseHelp explains, for setup and setup ssh, which key a profile gets.
const sshReuseHelp = `An existing key is reused: a Host named <host>-<profile> or using
~/.ssh/id_ed25519_<profile>, else a Host for the profile's host whose key is
one of the account's authentication keys (GitHub allows such a key on one
account only), else such a key pair in ~/.ssh, which gets a <host>-<profile>
Host. A Host that is the bare host (Host github.com) needs no git URL
rewrite. When no key is on the account yet, setup offers the key pairs in
~/.ssh that no other profile uses, or a new ~/.ssh/id_ed25519_<profile>;
--yes makes the new key. Files the ssh config Includes are not read.`

// signingReuseHelp explains, for setup, when commit signing made without
// MoonLink is kept.
const signingReuseHelp = `Commit signing made without MoonLink is kept when the global git config, with
the files it includes, signs the profile's repositories with SSH (gpg.format
ssh, commit.gpgsign true) and a user.signingkey that is one of the account's
signing keys. An includeIf "hasconfig:remote.*.url:..." counts for the
profiles whose remotes it matches, an includeIf "gitdir:..." for the profile
whose account has its key. The SSH key is then uploaded for authentication
only when it is not the signing key. Otherwise setup adds MoonLink's own
signing, included last for the profile's remotes. Repository config,
$GIT_CONFIG_* overrides, and a relative user.signingkey are not considered.`

// selectProfiles returns the profiles to set up (every configured one, or
// only the named one) and every configured profile, which steps need to
// tell their keys and hosts apart.
func selectProfiles(a *app.App, name string) (selected, all []config.Profile, err error) {
	cfg, err := config.Load(a.System)
	if err != nil {
		return nil, nil, err
	}
	if name == "" {
		return cfg.Profiles, cfg.Profiles, nil
	}
	for _, p := range cfg.Profiles {
		if p.Name == name {
			return []config.Profile{p}, cfg.Profiles, nil
		}
	}
	return nil, nil, fmt.Errorf("no profile named %q in %s", name, config.Path(a.System))
}
