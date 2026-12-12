package board

import (
	"context"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// Snapshot is the last fetched board of every pinned project and the last
// searched My work of every profile. The TUI renders from it, refreshes it
// in the background, and keeps it in a JSON cache file (cache.go) so the
// next launch starts from it.
type Snapshot struct {
	Boards []Board  // in pin order
	MyWork []MyWork // in profile order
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

// Refresh loads the board of every pinned project, in pin order, then
// searches the My work of every profile, in profile order. A project or a
// My work search that fails keeps its data from prev, if any, and its
// error is returned keyed by the pin's ref or by MyWorkKey; failed is nil
// when everything loaded. One refresh asks gh for a profile's token once.
func Refresh(ctx context.Context, a *app.App, cfg config.Config, prev Snapshot) (s Snapshot, failed map[string]error) {
	loader := NewLoader(a, app.WithRelated)
	fail := func(key string, err error) {
		if failed == nil {
			failed = map[string]error{}
		}
		failed[key] = err
	}
	for _, p := range cfg.Pinned {
		b, err := loader.Load(ctx, cfg, p.Ref())
		if err != nil {
			fail(p.Ref(), err)
			var ok bool
			if b, ok = prev.Board(p.Ref()); !ok {
				continue
			}
		}
		s.Boards = append(s.Boards, b)
	}
	for _, prof := range cfg.Profiles {
		w, err := loader.MyWork(ctx, prof, app.AllItems)
		if err != nil {
			fail(MyWorkKey(prof), err)
			var ok bool
			if w, ok = prev.myWorkOf(prof); !ok {
				continue
			}
		}
		s.MyWork = append(s.MyWork, w)
	}
	return s, failed
}
