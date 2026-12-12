package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/display"
)

func newRepoCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repo",
		Short: "Pin, unpin, and list pinned repositories",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newRepoPinCmd(a), newRepoUnpinCmd(a))
	return cmd
}

// parseRepo splits "<owner>/<name>".
func parseRepo(arg string) (owner, name string, err error) {
	repo, err := board.ParseRepo(arg)
	if err != nil {
		return "", "", err
	}
	owner, name, _ = strings.Cut(repo, "/")
	return owner, name, nil
}

func newRepoPinCmd(a *app.App) *cobra.Command {
	var profile string
	cmd := &cobra.Command{
		Use:   "pin <owner>/<repo>",
		Short: "Pin a repository to the TUI sidebar",
		Long: "Pin a repository to the TUI sidebar. It is read as the profile whose owners include\n" +
			"the repository owner; when no profile does, --profile names the profile to read it as.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			owner, name, err := parseRepo(args[0])
			if err != nil {
				return err
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			pin := config.PinnedRepo{Owner: owner, Name: name}
			if covering, ok := cfg.ProfileFor(owner); ok {
				if profile != "" && profile != covering.Name {
					return fmt.Errorf("%s is read as profile %s, whose owners include %q; drop --profile", pin.Repo(), covering.Name, owner)
				}
			} else {
				pin.Profile = profile
			}
			prof, ok := cfg.RepoProfile(owner, pin.Profile)
			if !ok {
				if profile != "" {
					return fmt.Errorf("no profile named %q", profile)
				}
				return fmt.Errorf("no profile includes %q; pin with --profile <name> to choose the profile that reads %s", owner, pin.Repo())
			}
			pin, changed, err := config.AddRepo(a.System, pin)
			if err != nil {
				return err
			}
			if !changed {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is already pinned\n", display.Clean(pin.Repo()))
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Pinned %s (profile %s)\n", display.Clean(pin.Repo()), display.Clean(prof.Name))
			return err
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "profile to read the repository as, when no profile's owners include its owner")
	return cmd
}

func newRepoUnpinCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "unpin <owner>/<repo>",
		Short: "Remove a repository from the TUI sidebar",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			owner, name, err := parseRepo(args[0])
			if err != nil {
				return err
			}
			changed, err := config.RemoveRepo(a.System, owner, name)
			if err != nil {
				return err
			}
			msg := "Unpinned %s\n"
			if !changed {
				msg = "%s is not pinned\n"
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), msg, display.Clean(owner+"/"+name))
			return err
		},
	}
}
