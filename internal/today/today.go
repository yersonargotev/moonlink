// Package today builds the Today summary: the user's items across the
// pinned projects and My work, grouped into In progress, Up next, and Done.
// The CLI (`moonlink today`), the TUI's Today tab, and the desktop app all
// build it here from a board.Snapshot (board.Refresh): the boards in pin
// order, then My work (board.Snapshot.Work) in profile order. An item is
// shown once: one in a pinned project is placed by its project Status, as
// the project's item, even when My work found it and the project's scope
// left it out; only one in no pinned project is placed by its derived
// state. Projects that are not pinned are never read.
//
// By project Status, an open item goes to the group its Status maps to
// (per-project config overrides first, then the default names below); open
// items with an unmapped Status, or none, are left out and counted in
// Summary.Unmapped. The Done group holds issues closed and pull requests
// merged since the start of the previous working day (Since), plus open
// items whose Status maps to done and that were updated since then. Older
// done items and closed, unmerged pull requests are left out.
//
// By derived state, with the roles of every profile that found the item:
// open pull requests the user authored or is assigned to, draft or not, and
// assigned open issues with an open pull request that closes them are In
// progress; other assigned open issues, and open pull requests with a review
// request for the user (marker "requested"), are Up next; issues closed and
// pull requests merged since the cut where the user is assignee or author
// are Done. Closed, unmerged pull requests are left out.
package today

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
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
}

// Summary is the Today view.
type Summary struct {
	Since    time.Time  // start of the previous working day (Since)
	Groups   []Group    // always one per app.StatusGroups, in that order
	Unmapped []Unmapped // open items left out for their Status, in board order, then by Status
}

// Unmapped counts the selected open items of one board whose Status maps to
// no group. Status is "" for items with no Status.
type Unmapped struct {
	Board  board.Board
	Status string
	Count  int
}

// Group is one Today group.
type Group struct {
	ID    app.StatusGroup
	Title string
	Rows  []Row
}

// Row is an item with the board it belongs to and its marker: "merged" for
// a merged pull request, "done" for a closed issue, "requested" for an open
// pull request with a review request for the user, else its Status name
// ("" without one). An item in no pinned project belongs to the My work of
// the profile it is read as (board.WorkItem): a board with no project, so
// Board.Ref() is "".
type Row struct {
	Board  board.Board
	Item   app.Item
	Marker string
}

// Since is the start of the previous working day: the most recent day
// before now's, in now's location, that is Monday to Friday. From Tuesday to
// Friday that is yesterday; on Saturday, Sunday, and Monday it is Friday.
func Since(now time.Time) time.Time {
	y, m, d := now.Date()
	for {
		d--
		day := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			return day
		}
	}
}

// doneTitle is the Done group's title for the cut since as of now: "Done
// since yesterday" when the cut is yesterday's start, else "Done since
// Friday".
func doneTitle(now, since time.Time) string {
	y, m, d := now.Date()
	if since.Equal(time.Date(y, m, d-1, 0, 0, 0, 0, now.Location())) {
		return "Done since yesterday"
	}
	return "Done since Friday"
}

// GroupOf is the group status maps to in project ref, or "" if none.
func GroupOf(cfg config.Config, ref, status string) app.StatusGroup {
	if g, ok := cfg.StatusOverride(ref, status); ok {
		return g
	}
	return defaults[strings.ToLower(strings.TrimSpace(status))]
}

// Build groups, as of now, the items of each of snap's boards selected by
// query(board), in board order and then project order, each board followed
// by the items of My work its query left out, then the items of My work
// that no pinned project has, selected by query of the My work board of
// each profile (always the mine scope). Kind is ignored.
func Build(cfg config.Config, snap board.Snapshot, now time.Time, query func(board.Board) board.Query) Summary {
	s := Summary{Since: Since(now)}
	byID := map[app.StatusGroup]*Group{}
	for _, id := range app.StatusGroups {
		title := titles[id]
		if id == app.GroupDone {
			title = doneTitle(now, s.Since)
		}
		s.Groups = append(s.Groups, Group{ID: id, Title: title})
	}
	for i := range s.Groups {
		byID[s.Groups[i].ID] = &s.Groups[i]
	}
	scoped := func(b board.Board) board.Query {
		q := query(b)
		q.Kind = ""
		return q
	}
	shown := map[string]bool{} // board.ItemKey of every item shown, or left to a pinned project
	for _, b := range snap.Boards {
		for _, it := range b.Select(scoped(b)) {
			shown[board.ItemKey(b.Profile.Host, it)] = true
		}
	}
	// My work's items in a pinned project that its query left out (read as
	// another profile, say) are placed there too, so none is shown zero
	// times; the rest are placed by derived state.
	adopted := map[string][]app.Item{} // by board Ref
	var derived []board.WorkItem
	for _, w := range snap.Work(scoped) {
		k := board.ItemKey(w.Board.Profile.Host, w.Item)
		if shown[k] {
			continue
		}
		shown[k] = true
		if b, it, ok := snap.InProject(w.Board.Profile.Host, w.Item); ok {
			if q := scoped(b); b.Selects(board.Query{Kind: q.Kind, All: true, Text: q.Text, Repo: q.Repo, State: q.State}, it) {
				adopted[b.Ref()] = append(adopted[b.Ref()], it)
			}
			continue
		}
		derived = append(derived, w)
	}
	for _, b := range snap.Boards {
		hidden := map[string]int{}
		for _, it := range append(b.Select(scoped(b)), adopted[b.Ref()]...) {
			g, marker, unmapped := place(cfg, b, it, s.Since)
			switch {
			case unmapped:
				hidden[it.Status]++
			case g != "":
				byID[g].Rows = append(byID[g].Rows, Row{Board: b, Item: it, Marker: marker})
			}
		}
		for _, status := range slices.Sorted(maps.Keys(hidden)) {
			s.Unmapped = append(s.Unmapped, Unmapped{Board: b, Status: status, Count: hidden[status]})
		}
	}
	for _, w := range derived {
		if g, marker := derive(w, s.Since); g != "" {
			byID[g].Rows = append(byID[g].Rows, Row{Board: w.Board, Item: w.Item, Marker: marker})
		}
	}
	return s
}

// derive is the group and marker of w, an item in no pinned project, by
// the state derived from the item itself, or "" when it is left out.
func derive(w board.WorkItem, since time.Time) (app.StatusGroup, string) {
	it := w.Item
	switch it.State {
	case app.StateMerged:
		if (w.Authored() || w.Assigned()) && !it.MergedAt.Before(since) {
			return app.GroupDone, "merged"
		}
	case app.StateClosed:
		if it.Kind == app.KindIssue && (w.Authored() || w.Assigned()) && !it.ClosedAt.Before(since) {
			return app.GroupDone, "done"
		}
	case app.StateOpen:
		switch {
		case it.Kind == app.KindPullRequest && (w.Authored() || w.Assigned()):
			return app.GroupInProgress, ""
		case w.ReviewRequested():
			return app.GroupUpNext, app.ReviewRequested
		case it.Kind == app.KindIssue && w.Assigned():
			if slices.ContainsFunc(it.PullRequests, func(p app.PullRef) bool { return p.State == app.StateOpen }) {
				return app.GroupInProgress, ""
			}
			return app.GroupUpNext, ""
		}
	}
	return "", ""
}

// Notice is the notice for the open items left out for an unmapped Status,
// e.g. "3 items hidden: Status not mapped (Backlog 2, QA 1)", counting each
// Status name across projects, by name with "no Status" last, or "" when
// none.
func (s Summary) Notice() string {
	counts := map[string]int{}
	total := 0
	for _, u := range s.Unmapped {
		counts[u.Status] += u.Count
		total += u.Count
	}
	if total == 0 {
		return ""
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		if name != "" {
			parts = append(parts, fmt.Sprintf("%s %d", name, counts[name]))
		}
	}
	if n := counts[""]; n > 0 {
		parts = append(parts, fmt.Sprintf("no Status %d", n))
	}
	noun := "items"
	if total == 1 {
		noun = "item"
	}
	return fmt.Sprintf("%d %s hidden: Status not mapped (%s)", total, noun, strings.Join(parts, ", "))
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

// place is the group and marker of it, or "" when it is left out; unmapped
// is true for an open item whose Status maps to no group.
func place(cfg config.Config, b board.Board, it app.Item, since time.Time) (g app.StatusGroup, marker string, unmapped bool) {
	switch it.State {
	case app.StateMerged:
		if !it.MergedAt.Before(since) {
			return app.GroupDone, "merged", false
		}
		return "", "", false
	case app.StateClosed:
		if it.Kind == app.KindIssue && !it.ClosedAt.Before(since) {
			return app.GroupDone, "done", false
		}
		return "", "", false
	}
	g = GroupOf(cfg, b.Ref(), it.Status)
	if g == "" {
		return "", "", true
	}
	if g == app.GroupDone && it.UpdatedAt.Before(since) {
		return "", "", false
	}
	if b.ReviewLabel(it) == app.ReviewRequested {
		return g, app.ReviewRequested, false
	}
	return g, it.Status, false
}
