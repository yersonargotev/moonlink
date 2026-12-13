package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/today"
)

// IssueList is what the Issues tab shows for a pinned project: its issues
// in the scope, narrowed to a project repository or not, as a tree of
// sub-issues under their parent issues. Which parents are folded is the
// frontend's to keep.
type IssueList struct {
	Project string `json:"project"` // the pinned project's "<owner>/<number>"
	// Repo is the project repository the list is narrowed to, or "" for
	// the whole project: a narrowing to a repository that is not one of the
	// project's project repositories (any more) is dropped, as in the TUI.
	Repo string `json:"repo"`
	All  bool   `json:"all"` // the scope: the whole project, or only the profile user's issues
	// Shown is how many issues the scope selects, and Total how many the
	// (narrowed) project has in either scope.
	Shown int        `json:"shown"`
	Total int        `json:"total"`
	Rows  []IssueRow `json:"rows"`
	// Statuses are the project's Status options, in order; empty when it
	// has no Status field.
	Statuses []string `json:"statuses"`
	// StatusGroups maps each Status option to the Today group it maps to
	// (see IssueRow.StatusGroup), so a Status picked shows its color at once.
	StatusGroups map[string]string `json:"statusGroups"`
	// Repositories are the repositories an issue can be created in: the
	// linked repositories and those of the project's items.
	Repositories []string `json:"repositories"`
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

// Issues is the Issues tab of pinned project project ("<owner>/<number>")
// in the scope (all, or only the profile user's issues), narrowed to
// project repository repo unless it is "". It reads the last refreshed
// snapshot (see Sidebar) and makes no GitHub call.
func (s *Service) Issues(ctx context.Context, project, repo string, all bool) (IssueList, error) {
	cfg, b, repo, err := s.list(project, repo)
	if err != nil {
		return IssueList{}, err
	}
	q := board.Query{Kind: app.KindIssue, All: all, Repo: repo}
	tree := b.IssueTree(q)
	whole := q
	whole.All = true
	list := IssueList{Project: project, Repo: repo, All: all, Shown: len(tree), Total: len(b.Select(whole)), Rows: []IssueRow{}}
	for _, r := range tree {
		list.Rows = append(list.Rows, issueRow(cfg, b, r))
	}
	list.Statuses, list.StatusGroups, list.Repositories = statuses(b), statusGroups(cfg, b), append([]string{}, b.Repos()...)
	return list, nil
}

// list is what a list of pinned project project narrowed to repo reads:
// the config, the project's board, and the narrowing it keeps. A
// narrowing to a repository that is not one of its project repositories
// (any more) is dropped, as in the TUI.
func (s *Service) list(project, repo string) (config.Config, board.Board, string, error) {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return config.Config{}, board.Board{}, "", err
	}
	b, err := s.board(project)
	if err != nil {
		return config.Config{}, board.Board{}, "", err
	}
	if !isProjectRepo(b, repo) {
		repo = ""
	}
	return cfg, b, repo, nil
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

func issueRow(cfg config.Config, b board.Board, r board.TreeRow) IssueRow {
	it := r.Item
	row := IssueRow{Ref: it.Key(), Repo: it.Repo, Number: it.Number, Title: it.Title, URL: it.URL, State: string(it.State),
		Status: it.Status, Assignees: append([]string{}, it.Assignees...), Labels: labels(it),
		Depth: r.Depth, Up: r.Up, Children: r.Children}
	if it.Status != "" {
		row.StatusGroup = string(today.GroupOf(cfg, b.Ref(), it.Status))
	}
	if it.Parent != nil {
		row.Parent = it.Parent.Key()
	}
	if p := it.SubIssues; p.Total > 0 {
		row.SubIssues = &SubIssueProgress{Completed: p.Completed, Total: p.Total}
	}
	if !it.UpdatedAt.IsZero() {
		row.UpdatedAt = it.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return row
}
