// Package board is the domain layer for a project's items: it loads a
// project's Board as the profile that owns the project, and selects the
// items a view shows (by kind, scope, and filter text). The CLI
// (`moonlink issue list`) and the TUI's item tabs both go through it, so they
// always show the same items in the same order.
package board

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/project"
)

// Board is a project's board together with the profile it was read as.
// Profile.User is "me" for the mine scope.
type Board struct {
	app.Board
	Profile config.Profile
}

// Ref is the project's "<owner>/<number>".
func (b Board) Ref() string { return fmt.Sprintf("%s/%d", b.Project.Owner, b.Project.Number) }

// Load fetches project ref ("<owner>/<number>") as the profile whose owners
// include its owner, using that profile's own gh token.
func Load(ctx context.Context, a *app.App, cfg config.Config, ref string) (Board, error) {
	owner, number, err := project.ParseRef(ref)
	if err != nil {
		return Board{}, err
	}
	prof, ok := cfg.ProfileFor(owner)
	if !ok {
		return Board{}, fmt.Errorf("no profile includes %q; add it to a profile's organizations in %s", owner, config.Path(a.System))
	}
	auth, err := project.Auth(ctx, a, prof)
	if err != nil {
		return Board{}, err
	}
	b, err := a.GitHub.Board(ctx, auth, owner, number)
	if err != nil {
		return Board{}, fmt.Errorf("load %s (profile %s): %w", ref, prof.Name, err)
	}
	return Board{Board: b, Profile: prof}, nil
}

// LoadPinned loads every pinned project's board, in cfg.PinsByOwner order.
// A project that fails to load is left out and reported in errs, so the
// others still show.
func LoadPinned(ctx context.Context, a *app.App, cfg config.Config) (boards []Board, errs []error) {
	for _, p := range cfg.PinsByOwner() {
		b, err := Load(ctx, a, cfg, p.Ref())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		boards = append(boards, b)
	}
	return boards, errs
}

// Query selects items for a view.
type Query struct {
	Kind app.ItemKind // "" selects issues and pull requests
	All  bool         // the whole project instead of only the profile user's items
	Text string       // case-insensitive substring of the key, title, status, or an assignee
}

// Select returns the items matching q, in project order.
func (b Board) Select(q Query) []app.Item {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	var out []app.Item
	for _, it := range b.Items {
		if (q.Kind == "" || it.Kind == q.Kind) && (q.All || Mine(it, b.Profile.User)) && matches(it, text) {
			out = append(out, it)
		}
	}
	return out
}

// Mine reports whether it belongs to user: assigned to them, or a pull
// request they authored. Logins compare case-insensitively, as on GitHub.
func Mine(it app.Item, user string) bool {
	if it.Kind == app.KindPullRequest && strings.EqualFold(it.Author, user) {
		return true
	}
	return slices.ContainsFunc(it.Assignees, func(a string) bool { return strings.EqualFold(a, user) })
}

func matches(it app.Item, text string) bool {
	if text == "" {
		return true
	}
	fields := append([]string{it.Key(), it.Title, it.Status}, it.Assignees...)
	return slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(strings.ToLower(f), text) })
}
