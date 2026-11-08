package board

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
)

// Snapshot is the last fetched board of every pinned project. The TUI
// renders from it, refreshes it in the background, and keeps it in a JSON
// cache file so the next launch starts from it.
type Snapshot struct {
	Boards []Board `json:"boards"` // in pin order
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

// CachePath is where the snapshot is cached for sys.
func CachePath(sys app.System) string {
	return filepath.Join(sys.CacheDir(), "moonlink", "snapshot.json")
}

// LoadCache reads the cached snapshot. A missing or unreadable cache yields
// an empty snapshot: the cache only saves a wait, so it never fails startup.
func LoadCache(sys app.System) Snapshot {
	var s Snapshot
	data, err := sys.ReadFile(CachePath(sys))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return Snapshot{}
	}
	return s
}

// SaveCache replaces the cached snapshot with s.
func SaveCache(sys app.System, s Snapshot) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return sys.WriteFile(CachePath(sys), data, 0o600)
}

// Refresh loads the board of every pinned project, in pin order. A project
// that fails keeps its board from prev, if any, and its error is returned
// keyed by the pin's ref; failed is nil when every project loaded.
func Refresh(ctx context.Context, a *app.App, cfg config.Config, prev Snapshot) (s Snapshot, failed map[string]error) {
	for _, p := range cfg.Pinned {
		b, err := Load(ctx, a, cfg, p.Ref())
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
