package desktop

import (
	"context"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/today"
)

// ItemDetail is the detail Pane's header for an item: the facts the TUI's
// detail shows (internal/tui viewDetail), so the frontend only renders
// them. Slices are never nil.
type ItemDetail struct {
	Ref   string `json:"ref"`  // "<owner>/<repo>#<number>"
	Kind  string `json:"kind"` // "issue" or "pull_request"
	Title string `json:"title"`
	URL   string `json:"url"`
	State string `json:"state"` // "open", "closed", or a pull request's "draft" or "merged"
	// Review is the review label as shown to the profile's user (see
	// PullRow.Review), "" on an issue or without one.
	Review string `json:"review"`
	// Checks is an open pull request's Checks and Conflict, a draft's
	// included; nil on an issue and a merged or closed pull request.
	Checks *PullChecks `json:"checks"`
	// Status is the project Status, "" when unset; StatusGroup is the
	// Today group that colors it, or "". InProject is false on a related
	// pull request, which shows "not in project" in place of a Status.
	Status      string `json:"status"`
	StatusGroup string `json:"statusGroup"`
	InProject   bool   `json:"inProject"`
	Comments    int    `json:"comments"`
	// Project is the pinned project's "<owner>/<number>", and ProjectTitle
	// its title; both are "" for an item outside every pinned project.
	Project      string `json:"project"`
	ProjectTitle string `json:"projectTitle"`
	// Profile is the profile a My work item outside every pinned project
	// is read as, the profile whose search found it; "" otherwise.
	Profile string `json:"profile"`
	Repo    string `json:"repo"`
	// Parent is the parent issue's reference, "" when none; ParentTitle
	// its title when it is an item of the project, else "".
	Parent      string            `json:"parent"`
	ParentTitle string            `json:"parentTitle"`
	SubIssues   *SubIssueProgress `json:"subIssues"` // nil when it has no sub-issues
	Assignees   []string          `json:"assignees"`
	Labels      []Label           `json:"labels"` // in GitHub's order
	Branches    []string          `json:"branches"`
	// PullRequests are an issue's linked pull requests' references; a pull
	// request has none and shows its Author instead ("" on an issue).
	PullRequests []string `json:"pullRequests"`
	Author       string   `json:"author"`
}

// PullChecks is an open pull request's Checks, "passing", "failing",
// "pending", or "" when it has none, and whether it has a Conflict.
type PullChecks struct {
	Checks   string `json:"checks"`
	Conflict bool   `json:"conflict"`
}

// Detail is the detail header of item ref ("<owner>/<repo>#<number>") of
// source: an item of a pinned project or one of its related pull requests,
// an open item of a pinned repository, or an item of My work. It reads the
// last refreshed snapshot with the local edits on it (see Sidebar) and
// makes no GitHub call.
func (s *Service) Detail(ctx context.Context, source Source, ref string) (ItemDetail, error) {
	v, err := s.view(source)
	if err != nil {
		return ItemDetail{}, err
	}
	r, err := v.find(ref)
	if err != nil {
		return ItemDetail{}, err
	}
	b, it := r.board, r.item
	d := ItemDetail{Ref: it.Key(), Kind: string(it.Kind), Title: it.Title, URL: it.URL, State: it.StateLabel(),
		Review: b.ReviewLabel(it), Status: it.Status, InProject: it.InProject(), Comments: it.Comments,
		Repo: it.Repo, Assignees: append([]string{}, it.Assignees...),
		Labels: labels(it), Branches: append([]string{}, it.Branches...), PullRequests: []string{}}
	switch {
	case b.Repo != nil: // a pinned repository's item outside every pinned project
	case b.Ref() == "": // a My work item outside every pinned project
		d.Profile = b.Profile.Name
	default:
		d.Project, d.ProjectTitle = b.Ref(), b.Project.Title
	}
	if it.Status != "" {
		d.StatusGroup = string(today.GroupOf(v.cfg, b.Ref(), it.Status))
	}
	if p := it.Parent; p != nil {
		d.Parent = p.Key()
		if parent, err := b.Item(p.Key()); err == nil {
			d.ParentTitle = parent.Title
		}
	}
	if p := it.SubIssues; p.Total > 0 {
		d.SubIssues = &SubIssueProgress{Completed: p.Completed, Total: p.Total}
	}
	if it.OpenPullRequest() {
		d.Checks = &PullChecks{Checks: string(it.Checks), Conflict: it.Conflict}
	}
	if it.Kind == app.KindPullRequest {
		d.Author = it.Author
	} else {
		for _, p := range it.PullRequests {
			d.PullRequests = append(d.PullRequests, p.Key())
		}
	}
	return d, nil
}
