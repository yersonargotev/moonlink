// Package board is the domain layer for a project's items: it loads a
// project's Board as the profile that owns the project, and selects the
// items a view shows (by kind, scope, and filter text). The CLI
// (`moonlink issue list`) and the TUI's item tabs both go through it, so they
// always show the same items in the same order.
//
// A Snapshot (snapshot.go) holds the boards of every pinned project and the
// My work of every profile (mywork.go). Refresh rebuilds it, keeping stale
// data for projects and searches that fail, and
// LoadCache/SaveCache keep it in <user cache dir>/moonlink/snapshot.json
// through app.System. A Replay (replay.go) shows a user's local edits over
// it until a refresh supersedes them, for every interface that edits.
package board

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
	"github.com/yersonargotev/moonlink/internal/project"
)

// Board is a project's board, or a pinned repository's, together with
// the profile it was read as. Profile.User is "me" for the mine scope.
type Board struct {
	app.Board
	Profile config.Profile
	// Repo is set on a pinned repository's board, which has no Project:
	// its items are the repository's (see LoadRepo).
	Repo *Repo
}

// Repo is a pinned repository whose board holds at most RepoLimit open
// issues and as many open pull requests, the most recently updated, out of
// its OpenCounts.
type Repo struct {
	Name string // "<owner>/<name>"
	app.OpenCounts
}

// RepoLimit is how many open items of each kind a pinned repository's
// board holds.
const RepoLimit = 100

// Cut says, on a pinned repository's board that holds fewer of its open
// items of kind than it has, how many it holds of how many: "100 of 1.2k"
// (see compactCount). It is "" when the board holds them all or is not a
// pinned repository's. An issue created since the board was read is not
// held, so pass the board as fetched, without local edits.
func (b Board) Cut(kind app.ItemKind) string {
	if b.Repo == nil {
		return ""
	}
	total, held := b.Repo.Total(kind), len(b.Select(Query{Kind: kind, All: true}))
	if total <= held {
		return ""
	}
	return fmt.Sprintf("%d of %s", held, compactCount(total))
}

// compactCount is n for a heading: as is below 1000, else in thousands
// with one decimal, rounded down ("1.2k", "12k" from 10,000 on).
func compactCount(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 10000:
		return strings.TrimSuffix(fmt.Sprintf("%d.%d", n/1000, n%1000/100), ".0") + "k"
	}
	return fmt.Sprintf("%dk", n/1000)
}

// Ref is the project's "<owner>/<number>", a pinned repository's
// "<owner>/<name>", or "" for a board of neither (MyWork).
func (b Board) Ref() string {
	switch {
	case b.Repo != nil:
		return b.Repo.Name
	case b.Project.Owner == "":
		return ""
	}
	return fmt.Sprintf("%s/%d", b.Project.Owner, b.Project.Number)
}

// Load fetches project ref ("<owner>/<number>"), with its related pull
// requests, as the profile whose owners include its owner, using that
// profile's own gh token.
func Load(ctx context.Context, a *app.App, cfg config.Config, ref string) (Board, error) {
	return NewLoader(a, app.WithRelated).Load(ctx, cfg, ref)
}

// Loader loads the boards of one command or one refresh. Every board it
// loads shares the loader's token lookups, so gh is asked for a
// profile's token once however many of the profile's projects are loaded.
type Loader struct {
	app     *app.App
	auths   *gh.Auths
	related app.RelatedPulls
}

// NewLoader returns a Loader that has looked up no token yet. related says
// whether its boards carry their related pull requests.
func NewLoader(a *app.App, related app.RelatedPulls) Loader {
	return Loader{app: a, auths: gh.NewAuths(a.System), related: related}
}

// Load fetches project ref ("<owner>/<number>") as the profile whose owners
// include its owner.
func (l Loader) Load(ctx context.Context, cfg config.Config, ref string) (Board, error) {
	owner, number, err := project.ParseRef(ref)
	if err != nil {
		return Board{}, err
	}
	prof, auth, err := l.auths.AuthFor(ctx, cfg, owner)
	if err != nil {
		return Board{}, err
	}
	return l.load(ctx, prof, auth, owner, number)
}

// LoadReachable loads, one after another, the board of every project
// project.Discover finds, in its order and as the profile that found it,
// whichever profile the config would pick for its owner. errs holds the
// owners that could not be listed, then the projects that failed to load.
func (l Loader) LoadReachable(ctx context.Context, cfg config.Config) (boards []Board, errs []error) {
	found, errs := project.Discover(ctx, l.app, l.auths, cfg)
	for _, d := range found {
		b, err := l.loadAs(ctx, d.Profile, d.Owner, d.Number)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		boards = append(boards, b)
	}
	return boards, errs
}

// LoadRepo fetches pinned repository r's open items as the profile that
// reads it (config.Config.RepoProfile).
func (l Loader) LoadRepo(ctx context.Context, cfg config.Config, r config.PinnedRepo) (Board, error) {
	prof, ok := cfg.RepoProfile(r.Owner, r.Profile)
	if !ok {
		return Board{}, fmt.Errorf("no profile reads %s; pin it with --profile <name>", r.Repo())
	}
	auth, err := l.auths.Auth(ctx, prof)
	if err == nil {
		var items app.RepoItems
		if items, err = l.app.GitHub.RepoItems(ctx, auth, r.Repo(), RepoLimit); err == nil {
			return Board{
				Board:   app.Board{Items: items.Items},
				Profile: prof,
				Repo:    &Repo{Name: r.Repo(), OpenCounts: items.OpenCounts},
			}, nil
		}
	}
	return Board{}, fmt.Errorf("load %s (profile %s): %w", r.Repo(), prof.Name, err)
}

func (l Loader) loadAs(ctx context.Context, prof config.Profile, owner string, number int) (Board, error) {
	auth, err := l.auths.Auth(ctx, prof)
	if err != nil {
		return Board{}, fmt.Errorf("load %s/%d (profile %s): %w", owner, number, prof.Name, err)
	}
	return l.load(ctx, prof, auth, owner, number)
}

func (l Loader) load(ctx context.Context, prof config.Profile, auth app.Auth, owner string, number int) (Board, error) {
	b, err := l.app.GitHub.Board(ctx, auth, owner, number, l.related)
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
	Text string       // case-insensitive substring of the key, title, status, an assignee, or a Label name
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
	fields := slices.Concat([]string{it.Key(), it.Title, it.Status}, it.Assignees, it.Labels.Names())
	return slices.ContainsFunc(fields, func(f string) bool { return strings.Contains(strings.ToLower(f), text) })
}
