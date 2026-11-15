package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/display"
	"github.com/yersonargotev/moonlink/internal/gh"
	"github.com/yersonargotev/moonlink/internal/project"
)

func newProjectCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Discover, pin, and unpin Projects (v2), and link repositories to them",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newProjectListCmd(a), newProjectPinCmd(a), newProjectUnpinCmd(a),
		newProjectLinkCmd(a, true), newProjectLinkCmd(a, false), newProjectReposCmd(a))
	return cmd
}

// newProjectLinkCmd is `project link` or, when link is false, `project unlink`.
func newProjectLinkCmd(a *app.App, link bool) *cobra.Command {
	use, short, done, already := "link", "Link a repository to a project", "Linked %s to %s\n", "%s is already linked to %s\n"
	if !link {
		use, short, done, already = "unlink", "Unlink a repository from a project", "Unlinked %s from %s\n", "%s is not linked to %s\n"
	}
	return &cobra.Command{
		Use:   use + " <owner>/<number> <owner>/<repo>",
		Short: short,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, err := board.ParseRepo(args[1])
			if err != nil {
				return err
			}
			b, err := loadBoard(cmd, a, args[0])
			if err != nil {
				return err
			}
			relink := board.Link
			if !link {
				relink = board.Unlink
			}
			changed, err := relink(cmd.Context(), a, b, repo)
			if err != nil {
				if link {
					return fmt.Errorf("link %s to %s: %w", repo, b.Ref(), err)
				}
				return fmt.Errorf("unlink %s from %s: %w", repo, b.Ref(), err)
			}
			msg := done
			if !changed {
				msg = already
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), msg, display.Clean(repo), display.Clean(b.Ref()))
			return err
		},
	}
}

// linkedRepo is the stable `project repos --json` schema.
type linkedRepo struct {
	Repo string `json:"repo"`
	URL  string `json:"url"`
}

func newProjectReposCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "repos <owner>/<number>",
		Short: "List the repositories linked to a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := loadBoard(cmd, a, args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				list := make([]linkedRepo, 0, len(b.Linked))
				for _, r := range b.Linked {
					list = append(list, linkedRepo{r, "https://" + b.Profile.Host + "/" + r})
				}
				return writeJSON(out, list)
			}
			if len(b.Linked) == 0 {
				_, err = fmt.Fprintf(out, "No repositories linked to %s\n", display.Clean(b.Ref()))
				return err
			}
			for _, r := range b.Linked {
				if _, err := fmt.Fprintln(out, display.Clean(r)); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print repositories as JSON")
	return cmd
}

func loadBoard(cmd *cobra.Command, a *app.App, ref string) (board.Board, error) {
	cfg, err := config.Load(a.System)
	if err != nil {
		return board.Board{}, err
	}
	return board.Load(cmd.Context(), a, cfg, ref)
}

func newProjectPinCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "pin <owner>/<number>",
		Short: "Pin a project to the TUI sidebar",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			pin, changed, err := project.Pin(cmd.Context(), a, cfg, args[0])
			if err != nil {
				return err
			}
			if !changed {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is already pinned\n", pin.Ref())
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Pinned %s (%s)\n", display.Clean(pin.Ref()), display.Clean(pin.Title))
			return err
		},
	}
}

func newProjectUnpinCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "unpin <owner>/<number>",
		Short: "Remove a project from the TUI sidebar",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			changed, err := project.Unpin(a, args[0])
			if err != nil {
				return err
			}
			msg := "Unpinned %s\n"
			if !changed {
				msg = "%s is not pinned\n"
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), msg, args[0])
			return err
		},
	}
}

// listedProject is the stable `project list --json` schema.
type listedProject struct {
	Owner   string `json:"owner"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Profile string `json:"profile"`
	Host    string `json:"host"`
	URL     string `json:"url"`
}

func newProjectListCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the open projects each profile can access",
		Long: "List the open Projects (v2) owned by each profile's organizations and user account.\n" +
			"Owners that cannot be listed are reported on stderr and the exit status is 1.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			found, errs := project.Discover(cmd.Context(), a, gh.NewAuths(a.System), cfg)
			out := cmd.OutOrStdout()
			if asJSON {
				list := make([]listedProject, 0, len(found))
				for _, d := range found {
					list = append(list, listedProject{d.Owner, d.Number, d.Title, d.Profile.Name, d.Profile.Host, d.URL})
				}
				err = writeJSON(out, list)
			} else {
				tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "PROJECT\tTITLE\tPROFILE")
				for _, d := range found {
					fmt.Fprintf(tw, "%s/%d\t%s\t%s\n", display.Clean(d.Owner), d.Number, display.Clean(d.Title), d.Profile.Name)
				}
				err = tw.Flush()
			}
			if err != nil {
				return err
			}
			return warn(cmd, errs)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print projects as JSON")
	return cmd
}

// warn prints each of errs as a warning on stderr and, when there are any,
// returns exit status 1. Errors with the same text print once: every
// project of a profile whose token lacks a scope fails with the same
// project.ProfileError.
func warn(cmd *cobra.Command, errs []error) error {
	seen := map[string]bool{}
	for _, e := range errs {
		if msg := e.Error(); !seen[msg] {
			seen[msg] = true
			fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", msg)
		}
	}
	if len(errs) > 0 {
		return exitCode(1)
	}
	return nil
}
