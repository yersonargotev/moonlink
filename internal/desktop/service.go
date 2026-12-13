// Package desktop is the desktop app's service: the operations its
// frontend calls, bound by Wails in cmd/moonlink-desktop, over the same
// *app.App the CLI and the TUI use. It returns plain, JSON-friendly view
// models and holds no UI state; presentation, layout, focus, and keys live
// in the frontend (desktop/frontend). It does not import Wails, so it
// builds and is tested on every platform with the internal/fake adapters.
package desktop

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// Service is bound to the frontend. Wails calls its methods on several
// goroutines, so it guards what it keeps with mu.
type Service struct {
	app *app.App

	mu      sync.Mutex
	replay  board.Replay
	loaded  bool             // replay holds the cached snapshot
	running *flight          // the refresh in flight, which a request meanwhile joins
	updated time.Time        // when the last refresh landed
	failed  map[string]error // what the last refresh could not read, as board.Refresh keys it
}

// flight is a running refresh; done closes once it has landed.
type flight struct {
	done    chan struct{}
	snap    board.Snapshot
	failed  map[string]error
	saveErr error // why the cache could not be saved
	updated time.Time
}

// refreshTimeout bounds a refresh, so a stalled gh or GitHub cannot hold
// every later refresh, which joins it, forever.
const refreshTimeout = 2 * time.Minute

// New returns the service over a.
func New(a *app.App) *Service { return &Service{app: a} }

// Sidebar is what the sidebar Pane shows: My work, the pinned projects,
// and the pinned repositories, or, when MoonLink cannot work yet, the
// onboarding screen instead.
type Sidebar struct {
	// Onboarding is set when gh is missing, nobody is logged in to gh, or
	// there is no profile; Projects and Repos are then empty.
	Onboarding *Onboarding     `json:"onboarding"`
	Projects   []PinnedProject `json:"projects"`
	// Repos are the pinned repositories, grouped by owner in config order.
	Repos []PinnedRepository `json:"repos"`
	// MyWorkProblems say, for each profile whose My work search failed,
	// what happened and what to do; My work keeps what it last found.
	MyWorkProblems []Problem `json:"myWorkProblems"`
	// All is the scope the lists start in, the config's default_scope:
	// the whole project, or only the profile user's items.
	All bool `json:"all"`
	// UpdatedAt is when the last refresh landed (RFC 3339), "" if none has.
	UpdatedAt string `json:"updatedAt,omitempty"`
	// RefreshMinutes is how often to refresh while the window is visible,
	// the config's refresh_minutes, as in the TUI.
	RefreshMinutes int `json:"refreshMinutes,omitempty"`
	// SaveError is why the last refresh could not save the cache ("save
	// cache: ...", as the TUI says it), "" when it did. The boards it read
	// are still shown; only the next launch's wait is lost.
	SaveError string `json:"saveError,omitempty"`
}

// PinnedProject is a pinned project in sidebar order (grouped by owner),
// read as the profile that owns its owner.
type PinnedProject struct {
	Ref     string `json:"ref"` // "<owner>/<number>"
	Owner   string `json:"owner"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Profile string `json:"profile"` // the owning profile's name
	// Error is why the project could not be read; Title is then the one
	// recorded at pin time, or the last one read.
	Error string `json:"error,omitempty"`
	// Problem is Error sorted for the user: what happened, what to do.
	Problem *Problem `json:"problem,omitempty"`
	// Repos are the project repositories the project folds over, by name;
	// empty when it has at most one, so it does not fold.
	Repos []ProjectRepo `json:"repos"`
}

// PinnedRepository is a pinned repository in sidebar order (grouped by
// owner), read as the profile that owns its owner, else the profile saved
// with its pin.
type PinnedRepository struct {
	Repo    string `json:"repo"` // "<owner>/<name>"
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Profile string `json:"profile"` // the reading profile's name, "" when none reads it
	// Error is why the repository could not be read; its last items, if
	// any, are still listed. Problem is Error sorted for the user.
	Error   string   `json:"error,omitempty"`
	Problem *Problem `json:"problem,omitempty"`
}

// ProjectRepo is a project repository with its number of items.
type ProjectRepo struct {
	Repo  string `json:"repo"` // "<owner>/<name>"
	Items int    `json:"items"`
}

// The reasons for onboarding. Each one is fixed by running `moonlink setup`.
const (
	OnboardingGHMissing = "gh-missing" // gh is not installed
	OnboardingGHLogin   = "gh-login"   // gh has no logged-in account
	OnboardingNoProfile = "no-profile" // no config file, or one without a profile
)

// Onboarding says why MoonLink cannot work yet.
type Onboarding struct {
	Reason string `json:"reason"` // one of the Onboarding* constants
	Detail string `json:"detail"` // what MoonLink found, for the curious
}

// Sidebar reads every pinned project, each as the profile that owns it,
// unless MoonLink cannot work yet.
func (s *Service) Sidebar(ctx context.Context) (Sidebar, error) {
	cfg, ob := s.check(ctx)
	if ob != nil {
		slog.Info("onboarding", "reason", ob.Reason, "detail", ob.Detail)
		return Sidebar{Onboarding: ob, Projects: []PinnedProject{}, Repos: []PinnedRepository{}, MyWorkProblems: []Problem{}}, nil
	}
	f, err := s.refresh(ctx, cfg)
	if err != nil {
		return Sidebar{}, err
	}
	snap, failed := f.snap, f.failed
	projects := []PinnedProject{}
	for _, p := range cfg.PinsByOwner() {
		pp := PinnedProject{Ref: p.Ref(), Owner: p.Owner, Number: p.Number, Title: p.Title, Repos: []ProjectRepo{}}
		prof, _ := cfg.ProfileFor(p.Owner)
		pp.Profile = prof.Name
		title := cmp.Or(p.Title, p.Ref())
		if b, ok := snap.Board(p.Ref()); ok {
			pp.Title, pp.URL, pp.Profile = b.Project.Title, b.Project.URL, b.Profile.Name
			for _, r := range projectRepos(b) {
				pp.Repos = append(pp.Repos, ProjectRepo{Repo: r.Repo, Items: r.Items})
			}
		}
		if err := failed[p.Ref()]; err != nil {
			pp.Error, pp.Problem = err.Error(), problemOf(err, title, prof)
			slog.Warn("pinned project not read", "project", p.Ref(), "profile", pp.Profile, "err", err)
		}
		projects = append(projects, pp)
	}
	repos := []PinnedRepository{}
	for _, r := range cfg.ReposByOwner() {
		pr := PinnedRepository{Repo: r.Repo(), Owner: r.Owner, Name: r.Name}
		prof, _ := cfg.RepoProfile(r.Owner, r.Profile)
		pr.Profile = prof.Name
		if err := failed[r.Repo()]; err != nil {
			pr.Error, pr.Problem = err.Error(), problemOf(err, r.Repo(), prof)
			slog.Warn("pinned repository not read", "repo", r.Repo(), "profile", pr.Profile, "err", err)
		}
		repos = append(repos, pr)
	}
	work := []Problem{}
	for _, p := range cfg.Profiles {
		if err := failed[board.MyWorkKey(p)]; err != nil {
			work = append(work, *problemOf(err, "the My work of profile "+p.Name, p))
			slog.Warn("my work not searched", "profile", p.Name, "err", err)
		}
	}
	out := Sidebar{
		Projects: projects, Repos: repos, MyWorkProblems: work, All: cfg.AllByDefault(),
		UpdatedAt: f.updated.Format(time.RFC3339), RefreshMinutes: int(cfg.RefreshInterval() / time.Minute),
	}
	if f.saveErr != nil {
		out.SaveError = "save cache: " + f.saveErr.Error()
	}
	return out, nil
}

// projectRepos are the project repositories b folds over in the sidebar:
// none when it has at most one, as in the TUI.
func projectRepos(b board.Board) []board.ProjectRepo {
	if repos := b.ProjectRepos(); len(repos) > 1 {
		return repos
	}
	return nil
}

// check loads the config, or says why MoonLink cannot work yet.
func (s *Service) check(ctx context.Context) (config.Config, *Onboarding) {
	if _, err := gh.Version(ctx, s.app.System); err != nil { // gh.ErrNotInstalled, or a gh that does not run
		return config.Config{}, &Onboarding{Reason: OnboardingGHMissing, Detail: err.Error()}
	}
	hosts, err := gh.Status(ctx, s.app.System)
	if err != nil {
		return config.Config{}, &Onboarding{Reason: OnboardingGHLogin, Detail: err.Error()}
	}
	if len(hosts) == 0 {
		return config.Config{}, &Onboarding{Reason: OnboardingGHLogin, Detail: "gh is not logged in to any account"}
	}
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return config.Config{}, &Onboarding{Reason: OnboardingNoProfile, Detail: err.Error()}
	}
	return cfg, nil
}

// snapshot is what the lists show: the last refreshed snapshot with the
// local edits on it, or the cached one before the first refresh.
func (s *Service) snapshot() board.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return s.replay.Snapshot()
}

// snapshotAndFailures is snapshot, and what the last refresh could not
// read.
func (s *Service) snapshotAndFailures() (board.Snapshot, map[string]error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return s.replay.Snapshot(), s.failed
}

// board is pinned project project's board as the lists show it, or an
// error before the project has been read.
func (s *Service) board(project string) (board.Board, error) {
	v, err := s.view(Source{Kind: SourceProject, Ref: project})
	return v.b, err
}

// base is the snapshot as last fetched, without the local edits.
func (s *Service) base() board.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return s.replay.Base()
}

// load seeds the replay with the cached snapshot once; s.mu is held.
func (s *Service) load() {
	if !s.loaded {
		s.replay, s.loaded = board.NewReplay(board.LoadCache(s.app.System)), true
	}
}

// refresh loads every pinned board as its profile, starting from the
// cached snapshot, and caches the result. A request while a refresh runs
// joins it, as in the TUI, so refreshes land in the order they started
// and the edit replay's generations hold. The refresh outlives ctx, up to
// refreshTimeout, for the requests that joined it; a request whose ctx
// ends stops waiting with ctx's error.
func (s *Service) refresh(ctx context.Context, cfg config.Config) (*flight, error) {
	s.mu.Lock()
	f := s.running
	if f == nil {
		s.load()
		f = &flight{done: make(chan struct{})}
		s.running = f
		go s.run(ctx, cfg, f, s.replay.StartRefresh(), s.replay.Base())
	}
	s.mu.Unlock()
	select {
	case <-f.done:
		return f, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// run is refresh f, generation gen of the replay, from base.
func (s *Service) run(ctx context.Context, cfg config.Config, f *flight, gen int, base board.Snapshot) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	snap, failed := board.Refresh(ctx, s.app, cfg, base, board.Everything)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.replay.Refreshed(gen, snap)
	if err := board.SaveCache(s.app.System, snap); err != nil { // the cache only saves the next launch a wait
		slog.Warn("save cache", "err", err)
		f.saveErr = err
	}
	s.updated, s.failed = s.app.Clock.Now(), failed
	f.snap, f.failed, f.updated = s.replay.Snapshot(), failed, s.updated
	s.running = nil
	close(f.done)
}

// editContent shows set on the item or related pull request with content
// ID id on every board that has it (pinned projects, pinned repositories,
// and My work) as a local edit of a write that succeeded: it holds until a
// refresh started after now lists it.
func (s *Service) editContent(id string, set func(*app.Item)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	snap := s.replay.Snapshot()
	var refs []string
	for _, bs := range [][]board.Board{snap.Boards, snap.Repos} {
		for _, b := range bs {
			if holds(b, id) {
				refs = append(refs, b.Ref())
			}
		}
	}
	for _, w := range snap.MyWork {
		if holds(w.Board, id) {
			refs = append(refs, "") // every profile's My work
			break
		}
	}
	for _, ref := range refs {
		s.replay.Settle(s.replay.Edit(ref, func(b board.Board) board.Board { return b.WithContent(id, set) }), true)
	}
}

// holds reports whether b has an item or related pull request with
// content ID id.
func holds(b board.Board, id string) bool {
	for _, items := range [][]app.Item{b.Items, b.Related} {
		if slices.ContainsFunc(items, func(it app.Item) bool { return it.ContentID == id }) {
			return true
		}
	}
	return false
}

// edit shows apply on project ref's board at once, as a local edit, and
// returns the settle to call with the mutation's outcome: a success holds
// the edit until a refresh started after it lands, a failure undoes it.
func (s *Service) edit(ref string, apply func(board.Board) board.Board) (settle func(ok bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	id := s.replay.Edit(ref, apply)
	return func(ok bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.replay.Settle(id, ok)
	}
}
