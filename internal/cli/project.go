package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/display"
	"github.com/moonlink-cli/moonlink/internal/project"
)

func newProjectCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Discover, pin, and unpin Projects (v2)",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newProjectListCmd(a), newProjectPinCmd(a), newProjectUnpinCmd(a))
	return cmd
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
			found, errs := project.Discover(cmd.Context(), a, cfg)
			out := cmd.OutOrStdout()
			if asJSON {
				list := make([]listedProject, 0, len(found))
				for _, d := range found {
					list = append(list, listedProject{d.Owner, d.Number, d.Title, d.Profile, d.Host, d.URL})
				}
				err = writeJSON(out, list)
			} else {
				tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "PROJECT\tTITLE\tPROFILE")
				for _, d := range found {
					fmt.Fprintf(tw, "%s/%d\t%s\t%s\n", display.Clean(d.Owner), d.Number, display.Clean(d.Title), d.Profile)
				}
				err = tw.Flush()
			}
			if err != nil {
				return err
			}
			for _, e := range errs {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", e)
			}
			if len(errs) > 0 {
				return exitCode(1)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print projects as JSON")
	return cmd
}
