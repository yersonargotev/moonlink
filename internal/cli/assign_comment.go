package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/issue"
)

// assignedItem is the `<kind> assign --json` schema.
type assignedItem struct {
	Key       string   `json:"key"`
	URL       string   `json:"url"`
	User      string   `json:"user"`      // who was assigned
	Changed   bool     `json:"changed"`   // false when user was already assigned
	Assignees []string `json:"assignees"` // everyone assigned afterwards
}

// postedComment is the `<kind> comment --json` schema. Its fields match a
// comment entry of `<kind> view --json`.
type postedComment struct {
	Key       string    `json:"key"` // the item commented on
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
	Body      string    `json:"body"` // Markdown as written
	URL       string    `json:"url"`
}

// kindCommand is the command group for items of kind k: "issue" or "pr".
func kindCommand(k app.ItemKind) string {
	if k == app.KindPullRequest {
		return "pr"
	}
	return "issue"
}

// checkKind fails when the item key is of kind got and the command <want>
// <verb> takes the other kind, naming the command that takes it.
func checkKind(key string, got, want app.ItemKind, verb string) error {
	if got == want {
		return nil
	}
	return fmt.Errorf("%s is %s, not %s: use `moonlink %s %s`", key, kindNoun(got), kindNoun(want), kindCommand(got), verb)
}

// getItem fetches ref as the profile that owns its repository and fails
// unless it is of kind, naming `<other kind> <verb>`.
func getItem(ctx context.Context, a *app.App, cfg config.Config, ref string, kind app.ItemKind, verb string) (app.Item, error) {
	it, err := issue.Get(ctx, a, cfg, ref)
	if err != nil {
		return app.Item{}, err
	}
	return it, checkKind(it.Key(), it.Kind, kind, verb)
}

// newAssignCmd is `<kind> assign <owner>/<repo>#<n> [--user <login>]
// [--json]`, shared by issues and pull requests.
func newAssignCmd(a *app.App, kind app.ItemKind) *cobra.Command {
	var user string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "assign <owner>/<repo>#<number>",
		Short: "Assign yourself (or --user) to " + kindNoun(kind),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			it, err := getItem(cmd.Context(), a, cfg, args[0], kind, "assign")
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

// newCommentCmd is `<kind> comment <owner>/<repo>#<n> --body <text>` or
// `--body-file <path>` (`-` reads standard input), with `--json`, shared
// by issues and pull requests.
func newCommentCmd(a *app.App, kind app.ItemKind) *cobra.Command {
	var body, bodyFile string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "comment <owner>/<repo>#<number>",
		Short: "Comment on " + kindNoun(kind),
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
			it, err := getItem(cmd.Context(), a, cfg, args[0], kind, "comment")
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
