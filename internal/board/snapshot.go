package board

import (
	"context"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/gh"
)

// Snapshot is the last fetched board of every pinned project. The TUI
// renders from it, refreshes it in the background, and keeps it in a JSON
// cache file (cache.go) so the next launch starts from it.
type Snapshot struct {
	Boards []Board // in pin order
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

// Refresh loads the board of every pinned project, in pin order. A project
// that fails keeps its board from prev, if any, and its error is returned
// keyed by the pin's ref; failed is nil when every project loaded. One
// refresh asks gh for a profile's token once.
func Refresh(ctx context.Context, a *app.App, cfg config.Config, prev Snapshot) (s Snapshot, failed map[string]error) {
	loader := Loader{App: a, Auths: gh.NewAuths(a.System), Related: app.WithRelated}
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
	return s, failed
}
