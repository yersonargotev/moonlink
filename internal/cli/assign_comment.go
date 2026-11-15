package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/issue"
)

// assignedItem is the `issue assign --json` schema.
type assignedItem struct {
	Key       string   `json:"key"`
	URL       string   `json:"url"`
	User      string   `json:"user"`      // who was assigned
	Changed   bool     `json:"changed"`   // false when user was already assigned
	Assignees []string `json:"assignees"` // everyone assigned afterwards
}

// postedComment is the `issue comment --json` schema. Its fields match a
// comment entry of `issue view --json`.
type postedComment struct {
	Key       string    `json:"key"` // the item commented on
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
	Body      string    `json:"body"` // Markdown as written
	URL       string    `json:"url"`
}

// newIssueAssignCmd is `issue assign <owner>/<repo>#<n> [--user <login>]
// [--json]`.
func newIssueAssignCmd(a *app.App) *cobra.Command {
	var user string
	var asJSON bool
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
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), assignedItem{
					Key: it.Key(), URL: it.URL, User: res.User, Changed: res.Changed, Assignees: nonNil(res.Item.Assignees),
				})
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
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the assignment as JSON")
	return cmd
}

// newIssueCommentCmd is `issue comment <owner>/<repo>#<n> --body <text>`
// or `--body-file <path>` (`-` reads standard input), with `--json`.
func newIssueCommentCmd(a *app.App) *cobra.Command {
	var body, bodyFile string
	var asJSON bool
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
			_, c, err := issue.Comment(cmd.Context(), a, cfg, it, body)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), postedComment{
					Key: it.Key(), ID: c.ID, Author: c.Author, CreatedAt: c.CreatedAt, Body: c.Body, URL: c.URL,
				})
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Commented on %s: %s\n", it.Key(), c.URL)
			return err
		},
	}
	cmd.Flags().StringVar(&body, "body", "", "comment text")
	cmd.Flags().StringVar(&bodyFile, "body-file", "", "read the comment from a file (- for standard input)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the posted comment as JSON")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}
