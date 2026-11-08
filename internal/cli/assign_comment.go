package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/issue"
)

// newIssueAssignCmd is `issue assign <owner>/<repo>#<n> [--user <login>]`.
func newIssueAssignCmd(a *app.App) *cobra.Command {
	var user string
	cmd := &cobra.Command{
		Use:   "assign <owner>/<repo>#<number>",
		Short: "Assign yourself (or --user) to an issue",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			it, err := issue.Get(cmd.Context(), a, cfg, args[0])
			if err != nil {
				return err
			}
			res, err := issue.Assign(cmd.Context(), a, cfg, it, user)
			if err != nil {
				return err
			}
			if !res.Changed {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is already assigned to %s\n", it.Key(), res.User)
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Assigned %s to %s\n", res.User, it.Key())
			return err
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "login to assign (default: the profile user)")
	return cmd
}

// newIssueCommentCmd is `issue comment <owner>/<repo>#<n> --body <text>`
// or `--body-file <path>` (`-` reads standard input).
func newIssueCommentCmd(a *app.App) *cobra.Command {
	var body, bodyFile string
	cmd := &cobra.Command{
		Use:   "comment <owner>/<repo>#<number>",
		Short: "Comment on an issue",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case bodyFile == "-":
				b, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				body = string(b)
			case bodyFile != "":
				b, err := a.System.ReadFile(bodyFile)
				if err != nil {
					return err
				}
				body = string(b)
			case !cmd.Flags().Changed("body"):
				return errors.New("pass the comment with --body or --body-file")
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			it, err := issue.Get(cmd.Context(), a, cfg, args[0])
			if err != nil {
				return err
			}
			_, url, err := issue.Comment(cmd.Context(), a, cfg, it, body)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Commented on %s: %s\n", it.Key(), url)
			return err
		},
	}
	cmd.Flags().StringVar(&body, "body", "", "comment text")
	cmd.Flags().StringVar(&bodyFile, "body-file", "", "read the comment from a file (- for standard input)")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}
