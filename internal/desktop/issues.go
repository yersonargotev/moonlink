package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/today"
)

// IssueList is what the Issues tab shows for a Source: a pinned project's
// issues, narrowed to a project repository or not, or a pinned
// repository's open issues, in the scope, as a tree of sub-issues under
// their parent issues; or My work's open issues, flat and always in the
// mine scope. Which parents are folded is the frontend's to keep.
type IssueList struct {
	Source Source `json:"source"`
	// Repo is the project repository a pinned project's list is narrowed
	// to, or "" for the whole project: a narrowing to a repository that is
	// not one of the project's project repositories (any more) is dropped,
	// as in the TUI. It is always "" for the other Sources.
	Repo string `json:"repo"`
	All  bool   `json:"all"` // the scope: the whole source, or only the profile user's issues; always false for My work
	// Shown is how many issues the scope selects, and Total how many the
	// (narrowed) source has in either scope.
	Shown int        `json:"shown"`
	Total int        `json:"total"`
	Rows  []IssueRow `json:"rows"`
	// Cut is, for a pinned repository holding fewer open issues than it
	// has, how many it holds of how many ("100 of 1.2k"), else "".
	Cut string `json:"cut"`
	// StatusFields are the Status fields of the pinned projects the rows
	// show the Status of, and of a pinned project Source, by project.
	StatusFields map[string]StatusField `json:"statusFields"`
	// Repositories are the repositories an issue can be created in: a
	// pinned project's linked repositories and those of its items, or a
	// pinned repository itself; none for My work.
	Repositories []string `json:"repositories"`
}

// StatusField is a pinned project's Status options, in order (none when
// it has no Status field), and the Today group each maps to, which picks
// its color, so a Status picked shows its color at once.
type StatusField struct {
	Options []string          `json:"options"`
	Groups  map[string]string `json:"groups"`
}

// IssueRow is an issue in the tree: every parent comes before its
// children.
type IssueRow struct {
	Ref    string `json:"ref"` // the item reference, "<owner>/<repo>#<number>"
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	State  string `json:"state"` // "open" or "closed"
	// Project is the pinned project whose Status the row shows, "" when
	// the issue is in none (not in project).
	Project string `json:"project"`
	// Profile is the profile a My work row is read as, "" elsewhere.
	Profile string `json:"profile"`
	// Status is the project Status, "" when unset; StatusGroup is the
	// Today group it maps to ("in_progress", "up_next", "done"), which
	// picks its color, or "".
	Status      string   `json:"status"`
	StatusGroup string   `json:"statusGroup"`
	Assignees   []string `json:"assignees"`
	Labels      []Label  `json:"labels"` // in GitHub's order
	// Parent is the parent issue's reference, "" when none. A root with a
	// parent has its parent outside the list.
	Parent    string            `json:"parent"`
	SubIssues *SubIssueProgress `json:"subIssues"` // nil when it has no sub-issues
	Depth     int               `json:"depth"`     // 0 for a root
	Up        int               `json:"up"`        // index in Rows of its parent, or -1 for a root
	Children  bool              `json:"children"`  // it has children in Rows, so it folds
	UpdatedAt string            `json:"updatedAt"` // RFC 3339, "" when unknown
}

// Label is a GitHub label on an issue or pull request.
type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"` // GitHub's 6-digit hex color, without '#'
}

// labels is it's Labels as rows carry them: never nil.
func labels(it app.Item) []Label {
	out := []Label{}
	for _, l := range it.Labels {
		out = append(out, Label{Name: l.Name, Color: l.Color})
	}
	return out
}

// SubIssueProgress is how many of an issue's sub-issues are closed out of
// the total, counting sub-issues outside the project.
type SubIssueProgress struct {
	Completed int `json:"completed"`
	Total     int `json:"total"`
}

// Issues is the Issues tab of source in the scope (all, or only the
// profile user's issues), a pinned project's narrowed to its project
// repository repo unless it is "". It reads the last refreshed snapshot
// (see Sidebar) and makes no GitHub call.
func (s *Service) Issues(ctx context.Context, source Source, repo string, all bool) (IssueList, error) {
	v, err := s.view(source)
	if err != nil {
		return IssueList{}, err
	}
	list := IssueList{Source: source, Rows: []IssueRow{}, Repositories: []string{}}
	var rows []row
	var trees []board.TreeRow
	if source.Kind == SourceMyWork {
		rows = v.work(app.KindIssue)
		list.Shown, list.Total = len(rows), len(rows)
		for range rows {
			trees = append(trees, board.TreeRow{Up: -1})
		}
	} else {
		q := board.Query{Kind: app.KindIssue, All: all, Repo: v.narrowing(repo)}
		trees = v.b.IssueTree(q)
		whole := q
		whole.All = true
		list.Repo, list.All, list.Shown, list.Total = q.Repo, all, len(trees), len(v.b.Select(whole))
		for _, t := range trees {
			rows = append(rows, v.row(v.b, t.Item))
		}
		if source.Kind == SourceRepo {
			list.Repositories = append(list.Repositories, v.b.Ref())
		} else {
			list.Repositories = append(list.Repositories, v.b.Repos()...)
		}
		list.Cut = s.cut(source, app.KindIssue)
	}
	for i, r := range rows {
		list.Rows = append(list.Rows, v.issueRow(r, trees[i]))
	}
	list.StatusFields = v.statusFields(rows)
	return list, nil
}

// narrowing is the project repository a pinned project's list is narrowed
// to: repo, unless it is not one of the project's project repositories
// (any more), as in the TUI; always "" for the other Sources.
func (v view) narrowing(repo string) string {
	if v.src.Kind != SourceProject || !isProjectRepo(v.b, repo) {
		return ""
	}
	return repo
}

// cut is, for pinned repository source, how many open items of kind its
// board held when read out of how many it has, when fewer (board.Board.Cut).
func (s *Service) cut(source Source, kind app.ItemKind) string {
	if source.Kind != SourceRepo {
		return ""
	}
	b, _ := s.base().RepoBoard(source.Ref)
	return b.Cut(kind)
}

// statusFields are the Status fields of the pinned projects rows show the
// Status of, and of a pinned project source, by project.
func (v view) statusFields(rows []row) map[string]StatusField {
	out := map[string]StatusField{}
	if v.src.Kind == SourceProject {
		out[v.b.Ref()] = statusField(v.cfg, v.b)
	}
	for _, r := range rows {
		if p := r.project(); p != "" {
			out[p] = statusField(v.cfg, r.board)
		}
	}
	return out
}

// isProjectRepo reports whether repo is one of the project repositories b
// folds over in the sidebar.
func isProjectRepo(b board.Board, repo string) bool {
	for _, r := range projectRepos(b) {
		if strings.EqualFold(r.Repo, repo) {
			return true
		}
	}
	return false
}

// issueRow is r in the tree at t.
func (v view) issueRow(r row, t board.TreeRow) IssueRow {
	it := r.item
	out := IssueRow{Ref: it.Key(), Repo: it.Repo, Number: it.Number, Title: it.Title, URL: it.URL, State: string(it.State),
		Project: r.project(), Profile: v.profile(r), Status: it.Status, Assignees: append([]string{}, it.Assignees...), Labels: labels(it),
		Depth: t.Depth, Up: t.Up, Children: t.Children}
	if it.Status != "" {
		out.StatusGroup = string(today.GroupOf(v.cfg, r.board.Ref(), it.Status))
	}
	if it.Parent != nil {
		out.Parent = it.Parent.Key()
	}
	if p := it.SubIssues; p.Total > 0 {
		out.SubIssues = &SubIssueProgress{Completed: p.Completed, Total: p.Total}
	}
	if !it.UpdatedAt.IsZero() {
		out.UpdatedAt = it.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}
