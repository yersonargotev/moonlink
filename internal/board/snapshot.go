package board

import (
	"context"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// Snapshot is the last fetched board of every pinned project and pinned
// repository. The TUI renders from it, refreshes it in the background, and
// keeps it in a JSON cache file (cache.go) so the next launch starts from
// it.
type Snapshot struct {
	Boards []Board // in pin order
	Repos  []Board // the pinned repositories' boards, in pin order
}

// RepoBoard returns the snapshot's board for pinned repository repo
// ("<owner>/<name>", compared case-insensitively).
func (s Snapshot) RepoBoard(repo string) (Board, bool) {
	for _, b := range s.Repos {
		if strings.EqualFold(b.Ref(), repo) {
			return b, true
		}
	}
	return Board{}, false
}

// InProject returns the pinned project board that has it, an item read on
// host outside it, as one of its items, with the project's copy of it
// (which has its project Status).
func (s Snapshot) InProject(host string, it app.Item) (Board, app.Item, bool) {
	for _, b := range s.Boards {
		if !strings.EqualFold(b.Profile.Host, host) {
			continue
		}
		for _, pit := range b.Items {
			if strings.EqualFold(pit.Key(), it.Key()) {
				return b, pit, true
			}
		}
	}
	return Board{}, app.Item{}, false
}

// Board returns the snapshot's board for project ref ("<owner>/<number>";
// owner compared case-insensitively).
func (s Snapshot) Board(ref string) (Board, bool) {
	for _, b := range s.Boards {
		if strings.EqualFold(b.Ref(), ref) {
			return b, true
		}
	}
	return Board{}, false
}

// Refresh loads the board of every pinned project, then of every pinned
// repository, in pin order. A project or repository that fails keeps its
// board from prev, if any, and its error is returned keyed by the pin's
// ref (a repository's "<owner>/<name>"); failed is nil when everything
// loaded. One refresh asks gh for a profile's token once.
func Refresh(ctx context.Context, a *app.App, cfg config.Config, prev Snapshot) (s Snapshot, failed map[string]error) {
	loader := NewLoader(a, app.WithRelated)
	for _, p := range cfg.Pinned {
		b, err := loader.Load(ctx, cfg, p.Ref())
		if err != nil {
			if failed == nil {
				failed = map[string]error{}
			}
			failed[p.Ref()] = err
			var ok bool
			if b, ok = prev.Board(p.Ref()); !ok {
				continue
			}
		}
		s.Boards = append(s.Boards, b)
	}
	for _, r := range cfg.PinnedRepos {
		b, err := loader.LoadRepo(ctx, cfg, r)
		if err != nil {
			if failed == nil {
				failed = map[string]error{}
			}
			failed[r.Repo()] = err
			var ok bool
			if b, ok = prev.RepoBoard(r.Repo()); !ok {
				continue
			}
		}
		s.Repos = append(s.Repos, b)
	}
	return s, failed
}
