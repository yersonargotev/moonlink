package desktop

import (
	"context"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/today"
)

// PullList is what the PRs tab shows for a pinned project: its pull
// requests in the scope, narrowed to a project repository or not, then its
// related pull requests, as in the TUI. In the mine scope that includes the
// open pull requests with a review request for the profile's user.
type PullList struct {
	Project string `json:"project"` // the pinned project's "<owner>/<number>"
	// Repo is the project repository the list is narrowed to, or "": a
	// narrowing to a repository that is not a project repository is dropped.
	Repo string `json:"repo"`
	All  bool   `json:"all"` // the scope: the whole project, or only the profile user's pull requests
	// Shown is how many pull requests the scope selects, and Total how many
	// the (narrowed) project has in either scope.
	Shown int       `json:"shown"`
	Total int       `json:"total"`
	Rows  []PullRow `json:"rows"`
	// Statuses are the project's Status options, in order; empty when it
	// has no Status field. A related pull request has no Status to set.
	Statuses []string `json:"statuses"`
	// StatusGroups maps each Status option to the Today group it maps to
	// (see IssueRow.StatusGroup), so a Status picked shows its color at once.
	StatusGroups map[string]string `json:"statusGroups"`
}

// PullRow is a pull request in the PRs tab.
type PullRow struct {
	Ref    string `json:"ref"` // the item reference, "<owner>/<repo>#<number>"
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	State  string `json:"state"` // "open", "draft", "merged", or "closed"
	// Review is the review label as shown to the profile's user:
	// "requested" for a review request for them, else "approved",
	// "changes", "review", or "".
	Review string `json:"review"`
	// Checks is the checks cell: an open pull request's worst signal,
	// "conflict", "failing", "pending", or "passing", or "" when it has
	// none or is merged or closed.
	Checks string `json:"checks"`
	// Status is the project Status, "" when unset (always on a related
	// pull request); StatusGroup is the Today group it maps to, or "".
	Status      string `json:"status"`
	StatusGroup string `json:"statusGroup"`
	// InProject is false on a related pull request: one that is not an item
	// of the project, so it has no project Status.
	InProject bool     `json:"inProject"`
	Assignees []string `json:"assignees"` // what the list search matches, with the reference, title, Status, and Labels
	Labels    []Label  `json:"labels"`    // in GitHub's order
	UpdatedAt string   `json:"updatedAt"` // RFC 3339, "" when unknown
}

// PullRequests is the PRs tab of pinned project project ("<owner>/<number>")
// in the scope (all, or only the profile user's), narrowed to project
// repository repo unless it is "". It reads the last refreshed snapshot
// (see Sidebar) and makes no GitHub call.
func (s *Service) PullRequests(ctx context.Context, project, repo string, all bool) (PullList, error) {
	cfg, b, repo, err := s.list(project, repo)
	if err != nil {
		return PullList{}, err
	}
	q := board.Query{Kind: app.KindPullRequest, All: all, Repo: repo}
	items := b.Select(q)
	whole := q
	whole.All = true
	list := PullList{Project: project, Repo: repo, All: all, Shown: len(items), Total: len(b.Select(whole)), Rows: []PullRow{},
		Statuses: statuses(b), StatusGroups: statusGroups(cfg, b)}
	for _, it := range items {
		row := PullRow{Ref: it.Key(), Repo: it.Repo, Number: it.Number, Title: it.Title, URL: it.URL, State: it.StateLabel(),
			Review: b.ReviewLabel(it), Checks: string(it.ChecksCell()), Status: it.Status, InProject: it.InProject(), Assignees: append([]string{}, it.Assignees...),
			Labels: labels(it)}
		if it.Status != "" {
			row.StatusGroup = string(today.GroupOf(cfg, b.Ref(), it.Status))
		}
		if !it.UpdatedAt.IsZero() {
			row.UpdatedAt = it.UpdatedAt.UTC().Format(time.RFC3339)
		}
		list.Rows = append(list.Rows, row)
	}
	return list, nil
}
