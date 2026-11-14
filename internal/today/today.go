// Package today builds the Today summary: the user's items across loaded
// project boards, grouped into In progress, Up next, and Done since
// yesterday. The CLI (`moonlink today`) and the TUI's Today tab both build
// it here from the boards of a board.Snapshot (board.Refresh), in pin order.
//
// An open item goes to the group its project Status maps to (per-project
// config overrides first, then the default names below); open items with an
// unmapped Status are left out. Done since yesterday holds issues closed and
// pull requests merged since the start of the previous local day, plus open
// items whose Status maps to done and that were updated since then. Older
// done items and closed, unmerged pull requests are left out.
package today

import (
	"strings"
	"time"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/config"
)

// defaults maps lower-cased Status names to groups when the config has no
// override for the project.
var defaults = map[string]app.StatusGroup{
	"in progress": app.GroupInProgress, "in review": app.GroupInProgress, "doing": app.GroupInProgress,
	"todo": app.GroupUpNext, "ready": app.GroupUpNext, "up next": app.GroupUpNext, "backlog-ready": app.GroupUpNext,
	"done": app.GroupDone, "closed": app.GroupDone,
}

var titles = map[app.StatusGroup]string{
	app.GroupInProgress: "In progress",
	app.GroupUpNext:     "Up next",
	app.GroupDone:       "Done since yesterday",
}

// Summary is the Today view.
type Summary struct {
	Since  time.Time // start of the previous local day
	Groups []Group   // always one per app.StatusGroups, in that order
}

// Group is one Today group.
type Group struct {
	ID    app.StatusGroup
	Title string
	Rows  []Row
}

// Row is an item with the board it belongs to and its marker: "merged" for
// a merged pull request, "done" for a closed issue, "requested" for an open
// pull request with a review request for the board's profile user, else its
// Status name.
type Row struct {
	Board  board.Board
	Item   app.Item
	Marker string
}

// Since is the start of the day before now, in now's location.
func Since(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d-1, 0, 0, 0, 0, now.Location())
}

// GroupOf is the group status maps to in project ref, or "" if none.
func GroupOf(cfg config.Config, ref, status string) app.StatusGroup {
	if g, ok := cfg.StatusOverride(ref, status); ok {
		return g
	}
	return defaults[strings.ToLower(strings.TrimSpace(status))]
}

// Build groups the items of each board selected by query(board) (its Kind
// is ignored) as of now, in board order and then project order.
func Build(cfg config.Config, boards []board.Board, now time.Time, query func(board.Board) board.Query) Summary {
	s := Summary{Since: Since(now)}
	byID := map[app.StatusGroup]*Group{}
	for _, id := range app.StatusGroups {
		s.Groups = append(s.Groups, Group{ID: id, Title: titles[id]})
	}
	for i := range s.Groups {
		byID[s.Groups[i].ID] = &s.Groups[i]
	}
	for _, b := range boards {
		q := query(b)
		q.Kind = ""
		for _, it := range b.Select(q) {
			g, marker := place(cfg, b, it, s.Since)
			if g != "" {
				byID[g].Rows = append(byID[g].Rows, Row{Board: b, Item: it, Marker: marker})
			}
		}
	}
	return s
}

// Count is the number of rows in all groups.
func (s Summary) Count() int {
	n := 0
	for _, g := range s.Groups {
		n += len(g.Rows)
	}
	return n
}

// Rows are all rows, group after group.
func (s Summary) Rows() []Row {
	var rows []Row
	for _, g := range s.Groups {
		rows = append(rows, g.Rows...)
	}
	return rows
}

func place(cfg config.Config, b board.Board, it app.Item, since time.Time) (app.StatusGroup, string) {
	switch it.State {
	case app.StateMerged:
		if !it.MergedAt.Before(since) {
			return app.GroupDone, "merged"
		}
		return "", ""
	case app.StateClosed:
		if it.Kind == app.KindIssue && !it.ClosedAt.Before(since) {
			return app.GroupDone, "done"
		}
		return "", ""
	}
	g := GroupOf(cfg, b.Ref(), it.Status)
	if g == app.GroupDone && it.UpdatedAt.Before(since) {
		return "", ""
	}
	if it.Kind == app.KindPullRequest && it.ReviewRequestedFrom(b.Profile.User) {
		return g, app.ReviewRequested
	}
	return g, it.Status
}
