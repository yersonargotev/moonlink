package desktop

import (
	"context"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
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
	// its title.
	Project      string `json:"project"`
	ProjectTitle string `json:"projectTitle"`
	Repo         string `json:"repo"`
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
// pinned project project: an item of the project or one of its related
// pull requests. It reads the last refreshed snapshot with the local edits
// on it (see Sidebar) and makes no GitHub call.
func (s *Service) Detail(ctx context.Context, project, ref string) (ItemDetail, error) {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return ItemDetail{}, err
	}
	b, err := s.board(project)
	if err != nil {
		return ItemDetail{}, err
	}
	it, err := b.Content(ref)
	if err != nil {
		return ItemDetail{}, err
	}
	d := ItemDetail{Ref: it.Key(), Kind: string(it.Kind), Title: it.Title, URL: it.URL, State: it.StateLabel(),
		Review: b.ReviewLabel(it), Status: it.Status, InProject: it.InProject(), Comments: it.Comments,
		Project: b.Ref(), ProjectTitle: b.Project.Title, Repo: it.Repo, Assignees: append([]string{}, it.Assignees...),
		Labels: labels(it), Branches: append([]string{}, it.Branches...), PullRequests: []string{}}
	if it.Status != "" {
		d.StatusGroup = string(today.GroupOf(cfg, b.Ref(), it.Status))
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
	if it.Kind == app.KindPullRequest {
		d.Author = it.Author
		if it.State == app.StateOpen {
			d.Checks = &PullChecks{Checks: string(it.Checks), Conflict: it.Conflict}
		}
	} else {
		for _, p := range it.PullRequests {
			d.PullRequests = append(d.PullRequests, p.Key())
		}
	}
	return d, nil
}
