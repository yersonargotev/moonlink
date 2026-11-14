// Package board is the domain layer for a project's items: it loads a
// project's Board as the profile that owns the project, and selects the
// items a view shows (by kind, scope, and filter text). The CLI
// (`moonlink issue list`) and the TUI's item tabs both go through it, so they
// always show the same items in the same order.
//
// A Snapshot (snapshot.go) holds the boards of every pinned project. Refresh
// rebuilds it, keeping stale boards for projects that fail, and
// LoadCache/SaveCache keep it in <user cache dir>/moonlink/snapshot.json
// through app.System.
package board

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/gh"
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

// Load fetches project ref ("<owner>/<number>"), with its related pull
// requests, as the profile whose owners include its owner, using that
// profile's own gh token.
func Load(ctx context.Context, a *app.App, cfg config.Config, ref string) (Board, error) {
	return Loader{App: a, Auths: gh.NewAuths(a.System), Related: app.WithRelated}.Load(ctx, cfg, ref)
}

// Loader loads the boards of one command or one refresh. Every board it
// loads takes its profile's identity from Auths, so gh is asked for a
// profile's token once however many of the profile's projects are loaded.
type Loader struct {
	App     *app.App
	Auths   *gh.Auths
	Related app.Related // whether the boards carry their related pull requests
}

// Load fetches project ref ("<owner>/<number>") as the profile whose owners
// include its owner.
func (l Loader) Load(ctx context.Context, cfg config.Config, ref string) (Board, error) {
	owner, number, err := project.ParseRef(ref)
	if err != nil {
		return Board{}, err
	}
	prof, auth, err := l.Auths.AuthFor(ctx, cfg, owner)
	if err != nil {
		return Board{}, err
	}
	return l.load(ctx, prof, auth, owner, number)
}

// LoadAs loads the project owner/number as prof, whichever profile the
// config would pick for owner.
func (l Loader) LoadAs(ctx context.Context, prof config.Profile, owner string, number int) (Board, error) {
	auth, err := l.Auths.Auth(ctx, prof)
	if err != nil {
		return Board{}, fmt.Errorf("load %s/%d (profile %s): %w", owner, number, prof.Name, err)
	}
	return l.load(ctx, prof, auth, owner, number)
}

func (l Loader) load(ctx context.Context, prof config.Profile, auth app.Auth, owner string, number int) (Board, error) {
	b, err := l.App.GitHub.Board(ctx, auth, owner, number, l.Related)
	if pe, ok := project.ScopeFailure(prof.Name, err); ok {
		return Board{}, pe
	}
	if err != nil {
		return Board{}, fmt.Errorf("load %s/%d (profile %s): %w", owner, number, prof.Name, err)
	}
	return Board{Board: b, Profile: prof}, nil
}

// Query selects items for a view.
type Query struct {
	Kind app.ItemKind // "" selects the project's issues and pull requests; KindPullRequest adds the related pull requests
	All  bool         // the whole project instead of only the profile user's items
	Text string       // case-insensitive substring of the key, title, status, or an assignee
	Repo string       // "" or the project repository ("<owner>/<name>", any case) the items must belong to
	// State is the state the items must be in; the zero value selects
	// every state.
	State State
}

// State selects items by whether they are open, for Query.
type State string

const (
	StateAny    State = ""
	StateOpen   State = "open"
	StateClosed State = "closed" // closed issues, and closed or merged pull requests
)

func (s State) selects(it app.Item) bool {
	return s == StateAny || (s == StateOpen) == (it.State == app.StateOpen)
}

// Select returns the items matching q, in project order. A query for pull
// requests also selects the related pull requests (app.Board.Related),
// after the project's own.
func (b Board) Select(q Query) []app.Item {
	var out []app.Item
	for _, it := range b.Items {
		if b.Selects(q, it) {
			out = append(out, it)
		}
	}
	if q.Kind == app.KindPullRequest {
		for _, it := range b.Related {
			if b.Selects(q, it) {
				out = append(out, it)
			}
		}
	}
	return out
}

// Selects reports whether q selects it, one of b's items or related pull
// requests.
func (b Board) Selects(q Query, it app.Item) bool {
	return (q.Kind == "" || it.Kind == q.Kind) && (q.Repo == "" || strings.EqualFold(it.Repo, q.Repo)) &&
		q.State.selects(it) && (q.All || Mine(it, b.Profile.User)) && matches(it, strings.ToLower(strings.TrimSpace(q.Text)))
}

// ReviewLabel is the review label of it, one of b's pull requests, as shown
// to the profile's user (see app.Item.ReviewLabel).
func (b Board) ReviewLabel(it app.Item) string { return it.ReviewLabel(b.Profile.User) }

// ProjectRepo is a project repository with its number of items.
type ProjectRepo struct {
	Repo  string // "<owner>/<name>"
	Items int
}

// ProjectRepos are the repositories of the board's items, each with its
// item count, sorted by name. Repositories that differ only in case are one.
func (b Board) ProjectRepos() []ProjectRepo {
	var repos []ProjectRepo
	for _, it := range b.Items {
		i := slices.IndexFunc(repos, func(r ProjectRepo) bool { return strings.EqualFold(r.Repo, it.Repo) })
		if i < 0 {
			repos = append(repos, ProjectRepo{Repo: it.Repo})
			i = len(repos) - 1
		}
		repos[i].Items++
	}
	slices.SortFunc(repos, func(x, y ProjectRepo) int {
		return strings.Compare(strings.ToLower(x.Repo), strings.ToLower(y.Repo))
	})
	return repos
}

// Mine reports whether it belongs to user: assigned to them, or a pull
// request they authored or that has a review request for them. Logins
// compare case-insensitively, as on GitHub.
func Mine(it app.Item, user string) bool {
	if it.Kind == app.KindPullRequest && (strings.EqualFold(it.Author, user) || it.ReviewRequestedFrom(user)) {
		return true
	}
	return it.AssignedTo(user)
}

func matches(it app.Item, text string) bool {
	if text == "" {
		return true
	}
	fields := append([]string{it.Key(), it.Title, it.Status}, it.Assignees...)
	return slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(strings.ToLower(f), text) })
}
