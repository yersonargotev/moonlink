package desktop

import (
	"context"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/today"
)

// PullList is what the PRs tab shows for a Source: a pinned project's pull
// requests in the scope, narrowed to a project repository or not, then its
// related pull requests, as in the TUI; a pinned repository's open pull
// requests in the scope; or My work's open pull requests, always in the
// mine scope. In the mine scope that includes the open pull requests with
// a review request for the profile's user.
type PullList struct {
	Source Source `json:"source"`
	// Repo is the project repository a pinned project's list is narrowed
	// to, or "": a narrowing to a repository that is not a project
	// repository is dropped. It is always "" for the other Sources.
	Repo string `json:"repo"`
	All  bool   `json:"all"` // the scope: the whole source, or only the profile user's pull requests; always false for My work
	// Shown is how many pull requests the scope selects, and Total how many
	// the (narrowed) source has in either scope.
	Shown int       `json:"shown"`
	Total int       `json:"total"`
	Rows  []PullRow `json:"rows"`
	// Cut is, for a pinned repository holding fewer open pull requests than
	// it has, how many it holds of how many ("100 of 855"), else "".
	Cut string `json:"cut"`
	// StatusFields are the Status fields of the pinned projects the rows
	// show the Status of, and of a pinned project Source, by project. A
	// pull request outside them has no Status to set.
	StatusFields map[string]StatusField `json:"statusFields"`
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
	// Project is the pinned project whose Status the row shows, "" when
	// the pull request is in none (a related pull request, or one outside
	// every pinned project).
	Project string `json:"project"`
	// Profile is the profile a My work row is read as, "" elsewhere.
	Profile string `json:"profile"`
	// Status is the project Status, "" when unset (always outside a
	// project); StatusGroup is the Today group it maps to, or "".
	Status      string `json:"status"`
	StatusGroup string `json:"statusGroup"`
	// InProject is false on a pull request that is not an item of a pinned
	// project, so it has no project Status.
	InProject bool     `json:"inProject"`
	Assignees []string `json:"assignees"` // what the list search matches, with the reference, title, Status, and Labels
	Labels    []Label  `json:"labels"`    // in GitHub's order
	UpdatedAt string   `json:"updatedAt"` // RFC 3339, "" when unknown
}

// PullRequests is the PRs tab of source in the scope (all, or only the
// profile user's), a pinned project's narrowed to its project repository
// repo unless it is "". It reads the last refreshed snapshot (see Sidebar)
// and makes no GitHub call.
func (s *Service) PullRequests(ctx context.Context, source Source, repo string, all bool) (PullList, error) {
	v, err := s.view(source)
	if err != nil {
		return PullList{}, err
	}
	list := PullList{Source: source, Rows: []PullRow{}}
	var rows []row
	if source.Kind == SourceMyWork {
		rows = v.work(app.KindPullRequest)
		list.Shown, list.Total = len(rows), len(rows)
	} else {
		q := board.Query{Kind: app.KindPullRequest, All: all, Repo: v.narrowing(repo)}
		for _, it := range v.b.Select(q) {
			rows = append(rows, v.row(v.b, it))
		}
		whole := q
		whole.All = true
		list.Repo, list.All, list.Shown, list.Total = q.Repo, all, len(rows), len(v.b.Select(whole))
		list.Cut = s.cut(source, app.KindPullRequest)
	}
	for _, r := range rows {
		it := r.item
		row := PullRow{Ref: it.Key(), Repo: it.Repo, Number: it.Number, Title: it.Title, URL: it.URL, State: it.StateLabel(),
			Review: r.board.ReviewLabel(it), Checks: string(it.ChecksCell()), Project: r.project(), Profile: v.profile(r),
			Status: it.Status, InProject: it.InProject(), Assignees: append([]string{}, it.Assignees...), Labels: labels(it)}
		if it.Status != "" {
			row.StatusGroup = string(today.GroupOf(v.cfg, r.board.Ref(), it.Status))
		}
		if !it.UpdatedAt.IsZero() {
			row.UpdatedAt = it.UpdatedAt.UTC().Format(time.RFC3339)
		}
		list.Rows = append(list.Rows, row)
	}
	list.StatusFields = v.statusFields(rows)
	return list, nil
}
