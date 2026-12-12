package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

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
	cmd.AddCommand(newRepoListCmd(a), newRepoPinCmd(a), newRepoUnpinCmd(a))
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
			if profile != "" {
				if _, err := cfg.ProfileNamed(profile); err != nil {
					return err
				}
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

// listedRepo is the stable `repo list --json` schema.
type listedRepo struct {
	Repo    string `json:"repo"`
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Profile string `json:"profile"`
	Host    string `json:"host"`
	URL     string `json:"url"`
}

func newRepoListCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List pinned repositories and the profile each is read as",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			list := make([]listedRepo, 0, len(cfg.PinnedRepos))
			for _, r := range cfg.PinnedRepos {
				p, _ := cfg.RepoProfile(r.Owner, r.Profile) // Load checked every pin has one
				list = append(list, listedRepo{r.Repo(), r.Owner, r.Name, p.Name, p.Host, "https://" + p.Host + "/" + r.Repo()})
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, list)
			}
			if len(list) == 0 {
				_, err = fmt.Fprintln(out, "No pinned repositories; pin one with `moonlink repo pin <owner>/<repo>`")
				return err
			}
			tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "REPOSITORY\tPROFILE")
			for _, r := range list {
				fmt.Fprintf(tw, "%s\t%s\n", display.Clean(r.Repo), display.Clean(r.Profile))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print pinned repositories as JSON")
	return cmd
}
