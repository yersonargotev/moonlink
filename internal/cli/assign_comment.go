package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/issue"
)

// assignedItem is the `<kind> assign|unassign --json` schema.
type assignedItem struct {
	Key       string   `json:"key"`
	URL       string   `json:"url"`
	User      string   `json:"user"`      // who was assigned or unassigned
	Changed   bool     `json:"changed"`   // false when user already was (assign) or was not (unassign) assigned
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

// profileFlagHelp describes --profile of assign, unassign, and comment.
const profileFlagHelp = "profile to act as when no profile's owners include the repository owner (default: the profile whose My work has the item)"

// checkKind fails when the item key is of kind got and the command <want>
// <verb> takes the other kind, naming the command that takes it.
func checkKind(key string, got, want app.ItemKind, verb string) error {
	if got == want {
		return nil
	}
	return fmt.Errorf("%s is %s, not %s: use `moonlink %s %s`", key, got.Noun(), want.Noun(), got.Command(), verb)
}

// getItem fetches ref as the profile that acts on it (actingProfile) and
// fails unless it is of kind, naming `<other kind> <verb>`.
// fallbackProfile is the profile to pass on to the write ("" when a
// profile owns the repository).
func getItem(ctx context.Context, a *app.App, cfg config.Config, ref string, kind app.ItemKind, verb, profile string) (it app.Item, fallbackProfile string, err error) {
	fallbackProfile, err = actingProfile(ctx, a, cfg, ref, profile)
	if err != nil {
		return app.Item{}, "", err
	}
	it, err = issue.Get(ctx, a, cfg, ref, fallbackProfile)
	if err != nil {
		return app.Item{}, "", err
	}
	return it, fallbackProfile, checkKind(it.Key(), it.Kind, kind, verb)
}

// actingProfile names the profile to act on item ref as when no profile's
// owners include its repository's owner: --profile (profile), else the
// pinned repository's saved profile, else the profile whose My work has it
// (board.FoundBy). It is "" when a profile owns the repository, which then
// acts, and refuses any --profile (owningProfile). Never the active gh
// account.
func actingProfile(ctx context.Context, a *app.App, cfg config.Config, ref, profile string) (string, error) {
	repo, _, err := app.ParseItemRef(ref)
	if err != nil {
		return "", nil // issue.Get reports it
	}
	if profile != "" {
		if _, err := cfg.ProfileNamed(profile); err != nil {
			return "", err
		}
	}
	owner, name, _ := strings.Cut(repo, "/")
	if _, ok, err := owningProfile(cfg, "", owner, profile != ""); ok || err != nil {
		return "", err
	}
	if profile != "" {
		return profile, nil
	}
	if saved, ok := cfg.ProfileForRepo(owner, name); ok { // no profile owns it, so the profile saved with its pin
		return saved.Name, nil
	}
	prof, ok, err := board.FoundBy(ctx, a, cfg, ref)
	switch {
	case ok:
		return prof.Name, nil
	case err != nil:
		return "", fmt.Errorf("%s: no profile includes %q, and looking for it in My work failed: %w", ref, owner, err)
	}
	return "", fmt.Errorf("%s: no profile includes %q and none has %s in My work; pass --profile <name> to choose the profile to act as", ref, owner, ref)
}

// owningProfile is the first step of the Acting profile rule, shared by
// moonlink gh and the item writes: the profile that includes owner (on
// host, or on any host when host is "", as for an item reference, which
// names none) acts on its repositories (ok). A --profile given with it
// (flagged) is refused, naming that profile, even when it names that same
// profile, since the owning profile acts either way.
func owningProfile(cfg config.Config, host, owner string, flagged bool) (owning config.Profile, ok bool, err error) {
	if host == "" {
		owning, ok = cfg.ProfileFor(owner)
	} else {
		owning, ok = cfg.ProfileOn(host, owner)
	}
	if ok && flagged {
		return config.Profile{}, true, fmt.Errorf("the owner %q is in profile %s, which acts on its repositories; drop --profile", owner, owning.Name)
	}
	return owning, ok, nil
}

// assignment is what `<kind> assign` or `<kind> unassign` does: its
// verb, the write, and the lines it prints.
type assignment struct {
	verb, short, userHelp string
	write                 func(context.Context, *app.App, config.Config, app.Item, string, string) (issue.Assignment, error)
	done, unchanged       func(key, user string) string
}

var (
	assign = assignment{
		verb: "assign", short: "Assign yourself (or --user) to ", userHelp: "login to assign (default: the profile user)",
		write:     issue.Assign,
		done:      func(key, user string) string { return fmt.Sprintf("Assigned %s to %s", user, key) },
		unchanged: func(key, user string) string { return fmt.Sprintf("%s is already assigned to %s", key, user) },
	}
	unassign = assignment{
		verb: "unassign", short: "Unassign yourself (or --user) from ", userHelp: "login to unassign (default: the profile user)",
		write:     issue.Unassign,
		done:      func(key, user string) string { return fmt.Sprintf("Unassigned %s from %s", user, key) },
		unchanged: func(key, user string) string { return fmt.Sprintf("%s is not assigned to %s", key, user) },
	}
)

// newAssignCmd is `<kind> assign|unassign <owner>/<repo>#<n> [--user <login>]
// [--profile <name>] [--json]`, shared by issues and pull requests.
func newAssignCmd(a *app.App, kind app.ItemKind, do assignment) *cobra.Command {
	var user, profile string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   do.verb + " <owner>/<repo>#<number>",
		Short: do.short + kind.Noun(),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			it, fallbackProfile, err := getItem(cmd.Context(), a, cfg, args[0], kind, do.verb, profile)
			if err != nil {
				return err
			}
			res, err := do.write(cmd.Context(), a, cfg, it, user, fallbackProfile)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), assignedItem{
					Key: it.Key(), URL: it.URL, User: res.User, Changed: res.Changed, Assignees: nonNil(res.Item.Assignees),
				})
			}
			line := do.done
			if !res.Changed {
				line = do.unchanged
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), line(it.Key(), res.User))
			return err
		},
	}
	cmd.Flags().StringVar(&user, "user", "", do.userHelp)
	cmd.Flags().StringVar(&profile, "profile", "", profileFlagHelp)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the assignment as JSON")
	return cmd
}

// newCommentCmd is `<kind> comment <owner>/<repo>#<n> --body <text>` or
// `--body-file <path>` (`-` reads standard input), with `--profile` and
// `--json`, shared by issues and pull requests.
func newCommentCmd(a *app.App, kind app.ItemKind) *cobra.Command {
	var body, bodyFile, profile string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "comment <owner>/<repo>#<number>",
		Short: "Comment on " + kind.Noun(),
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
			it, fallbackProfile, err := getItem(cmd.Context(), a, cfg, args[0], kind, "comment", profile)
			if err != nil {
				return err
			}
			_, c, err := issue.Comment(cmd.Context(), a, cfg, it, body, fallbackProfile)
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
	cmd.Flags().StringVar(&profile, "profile", "", profileFlagHelp)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the posted comment as JSON")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
	return cmd
}
