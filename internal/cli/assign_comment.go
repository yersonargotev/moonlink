package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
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

// profileFlagHelp describes --profile of assign and comment.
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
// fails unless it is of kind, naming `<other kind> <verb>`. as is the
// profile to pass on to the write ("" when a profile owns the repository).
func getItem(ctx context.Context, a *app.App, cfg config.Config, ref string, kind app.ItemKind, verb, profile string) (it app.Item, as string, err error) {
	as, err = actingProfile(ctx, a, cfg, ref, profile)
	if err != nil {
		return app.Item{}, "", err
	}
	it, err = issue.Get(ctx, a, cfg, ref, as)
	if err != nil {
		return app.Item{}, "", err
	}
	return it, as, checkKind(it.Key(), it.Kind, kind, verb)
}

// actingProfile names the profile to act on item ref as when no profile's
// owners include its repository's owner: --profile (profile), else the
// pinned repository's saved profile, else the profile whose My work has it
// (board.FoundBy). It is "" when a profile owns the repository, which then
// acts, and refuses a --profile naming another. Never the active gh account.
func actingProfile(ctx context.Context, a *app.App, cfg config.Config, ref, profile string) (string, error) {
	repo, _, err := app.ParseItemRef(ref)
	if err != nil {
		return "", nil // issue.Get reports it
	}
	if profile != "" && !slices.ContainsFunc(cfg.Profiles, func(p config.Profile) bool { return p.Name == profile }) {
		return "", fmt.Errorf("no profile named %q", profile)
	}
	owner, _, _ := strings.Cut(repo, "/")
	if owning, ok := cfg.ProfileFor(owner); ok {
		if profile != "" && profile != owning.Name {
			return "", fmt.Errorf("%s is in profile %s, whose owners include %q; drop --profile", repo, owning.Name, owner)
		}
		return "", nil
	}
	if profile != "" {
		return profile, nil
	}
	if i := slices.IndexFunc(cfg.PinnedRepos, func(r config.PinnedRepo) bool { return strings.EqualFold(r.Repo(), repo) }); i >= 0 && cfg.PinnedRepos[i].Profile != "" {
		return cfg.PinnedRepos[i].Profile, nil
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

// newAssignCmd is `<kind> assign <owner>/<repo>#<n> [--user <login>]
// [--profile <name>] [--json]`, shared by issues and pull requests.
func newAssignCmd(a *app.App, kind app.ItemKind) *cobra.Command {
	var user, profile string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "assign <owner>/<repo>#<number>",
		Short: "Assign yourself (or --user) to " + kind.Noun(),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			it, as, err := getItem(cmd.Context(), a, cfg, args[0], kind, "assign", profile)
			if err != nil {
				return err
			}
			res, err := issue.Assign(cmd.Context(), a, cfg, it, user, as)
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
			it, as, err := getItem(cmd.Context(), a, cfg, args[0], kind, "comment", profile)
			if err != nil {
				return err
			}
			_, c, err := issue.Comment(cmd.Context(), a, cfg, it, body, as)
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
