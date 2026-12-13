package desktop

import (
	"context"

	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/today"
)

// TodayList is what the Today tab shows: the items across every pinned
// project grouped into In progress, Up next, and Done, as in the TUI and
// `moonlink today` (internal/today).
type TodayList struct {
	// Since is the day Done starts at, the previous working day, as the
	// TUI shows it ("Fri Jan 2").
	Since string `json:"since"`
	// Repo is the project repository the current project is narrowed to,
	// or "": the narrowing applies to the current project only, and one to
	// a repository that is not a project repository is dropped.
	Repo string `json:"repo"`
	All  bool   `json:"all"` // the scope: everyone's items, or only the profile user's
	// Shown is how many rows the scope selects, and Total how many there
	// are in either scope.
	Shown  int          `json:"shown"`
	Total  int          `json:"total"`
	Notice string       `json:"notice"` // the open items left out for an unmapped Status, or ""
	Groups []TodayGroup `json:"groups"` // always In progress, Up next, Done, in that order
}

// TodayGroup is one Today group.
type TodayGroup struct {
	ID    string     `json:"id"`    // "in_progress", "up_next", or "done"
	Title string     `json:"title"` // e.g. "Done since Friday"
	Rows  []TodayRow `json:"rows"`
}

// TodayRow is an item in a Today group.
type TodayRow struct {
	Ref     string `json:"ref"`  // "<owner>/<repo>#<number>"
	Kind    string `json:"kind"` // "issue" or "pull_request"
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	State   string `json:"state"`   // "open", "closed", or "merged"
	Project string `json:"project"` // the pinned project's "<owner>/<number>"
	// Marker is "merged", "done" (a closed issue), "requested" (a review
	// request for the profile user), or the item's Status name.
	Marker string `json:"marker"`
	Parent string `json:"parent"` // the parent issue's reference, "" when none
	Checks string `json:"checks"` // a pull request's checks cell (see PullRow.Checks); "" on an issue
	// Status and Assignees are what the list search matches, with the
	// reference and title (as the TUI's filter does).
	Status    string   `json:"status"`
	Assignees []string `json:"assignees"`
}

// Today is the Today tab in the scope (all, or only the profile user's
// items) as of the app's clock, with pinned project project narrowed to
// its project repository repo unless it is "". It reads the last
// refreshed snapshot (see Sidebar) and makes no GitHub call.
func (s *Service) Today(ctx context.Context, project, repo string, all bool) (TodayList, error) {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return TodayList{}, err
	}
	snap := s.snapshot()
	if b, ok := snap.Board(project); !ok || !isProjectRepo(b, repo) {
		repo = ""
	}
	build := func(all bool) today.Summary {
		return today.Build(cfg, snap, s.app.Clock.Now(), func(b board.Board) board.Query {
			q := board.Query{All: all}
			if b.Ref() == project {
				q.Repo = repo
			}
			return q
		})
	}
	sum := build(all)
	list := TodayList{Since: sum.Since.Format("Mon Jan 2"), Repo: repo, All: all, Shown: sum.Count(),
		Total: build(true).Count(), Notice: sum.Notice(), Groups: []TodayGroup{}}
	for _, g := range sum.Groups {
		group := TodayGroup{ID: string(g.ID), Title: g.Title, Rows: []TodayRow{}}
		for _, r := range g.Rows {
			it := r.Item
			row := TodayRow{Ref: it.Key(), Kind: string(it.Kind), Repo: it.Repo, Number: it.Number, Title: it.Title,
				URL: it.URL, State: string(it.State), Project: r.Board.Ref(), Marker: r.Marker, Checks: string(it.ChecksCell()),
				Status: it.Status, Assignees: append([]string{}, it.Assignees...)}
			if it.Parent != nil {
				row.Parent = it.Parent.Key()
			}
			group.Rows = append(group.Rows, row)
		}
		list.Groups = append(list.Groups, group)
	}
	return list, nil
}
