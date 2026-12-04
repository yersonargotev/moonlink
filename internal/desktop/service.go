// Package desktop is the desktop app's service: the operations its
// frontend calls, bound by Wails in cmd/moonlink-desktop, over the same
// *app.App the CLI and the TUI use. It returns plain, JSON-friendly view
// models and holds no UI state; presentation, layout, focus, and keys live
// in the frontend (desktop/frontend). It does not import Wails, so it
// builds and is tested on every platform with the internal/fake adapters.
package desktop

import (
	"context"
	"log/slog"
	"sync"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// Service is bound to the frontend. Wails calls its methods on several
// goroutines, so it guards what it keeps with mu.
type Service struct {
	app *app.App

	mu     sync.Mutex
	replay board.Replay
	loaded bool // replay holds the cached snapshot
}

// New returns the service over a.
func New(a *app.App) *Service { return &Service{app: a} }

// Sidebar is what the sidebar Pane shows: the pinned projects, or, when
// MoonLink cannot work yet, the onboarding screen instead.
type Sidebar struct {
	// Onboarding is set when gh is missing, nobody is logged in to gh, or
	// there is no profile; Projects is then empty.
	Onboarding *Onboarding     `json:"onboarding"`
	Projects   []PinnedProject `json:"projects"`
	// All is the scope the lists start in, the config's default_scope:
	// the whole project, or only the profile user's items.
	All bool `json:"all"`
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
	// Repos are the project repositories the project folds over, by name;
	// empty when it has at most one, so it does not fold.
	Repos []ProjectRepo `json:"repos"`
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
		return Sidebar{Onboarding: ob, Projects: []PinnedProject{}}, nil
	}
	snap, failed := s.refresh(ctx, cfg)
	projects := []PinnedProject{}
	for _, p := range cfg.PinsByOwner() {
		pp := PinnedProject{Ref: p.Ref(), Owner: p.Owner, Number: p.Number, Title: p.Title, Repos: []ProjectRepo{}}
		if prof, ok := cfg.ProfileFor(p.Owner); ok {
			pp.Profile = prof.Name
		}
		if b, ok := snap.Board(p.Ref()); ok {
			pp.Title, pp.URL, pp.Profile = b.Project.Title, b.Project.URL, b.Profile.Name
			for _, r := range projectRepos(b) {
				pp.Repos = append(pp.Repos, ProjectRepo{Repo: r.Repo, Items: r.Items})
			}
		}
		if err := failed[p.Ref()]; err != nil {
			pp.Error = err.Error()
			slog.Warn("pinned project not read", "project", p.Ref(), "profile", pp.Profile, "err", err)
		}
		projects = append(projects, pp)
	}
	return Sidebar{Projects: projects, All: cfg.AllByDefault()}, nil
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

// load seeds the replay with the cached snapshot once; s.mu is held.
func (s *Service) load() {
	if !s.loaded {
		s.replay, s.loaded = board.NewReplay(board.LoadCache(s.app.System)), true
	}
}

// refresh loads every pinned board as its profile, starting from the
// cached snapshot, and caches the result.
func (s *Service) refresh(ctx context.Context, cfg config.Config) (board.Snapshot, map[string]error) {
	s.mu.Lock()
	s.load()
	gen, base := s.replay.StartRefresh(), s.replay.Base()
	s.mu.Unlock()

	snap, failed := board.Refresh(ctx, s.app, cfg, base)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.replay.Refreshed(gen, snap)
	_ = board.SaveCache(s.app.System, snap) // the cache only saves a wait
	return s.replay.Snapshot(), failed
}
