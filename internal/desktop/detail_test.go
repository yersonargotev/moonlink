package desktop_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// detailOf is the detail header of ref in acme/12, read from a service
// that has read board as acme/12.
func detailOf(t *testing.T, board func(string) app.Board, ref string) desktop.ItemDetail {
	t.Helper()
	a, _, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", board("alice-acme"))
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := s.Detail(context.Background(), project("acme/12"), ref)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// An issue's header has the TUI detail's fields: its Status with the Today
// group that colors it, its project, assignees, Labels, linked branches,
// and linked pull requests; no author.
func TestDetailOfAnIssueHasTheTUIDetailsFields(t *testing.T) {
	got := detailOf(t, fake.LabelsBoard, "acme/web#18")

	want := desktop.ItemDetail{Ref: "acme/web#18", Kind: "issue", Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		State: "open", Status: "In Progress", StatusGroup: "in_progress", InProject: true,
		Project: "acme/12", ProjectTitle: "Roadmap", Repo: "acme/web", Assignees: []string{"Alice-acme", "carol"},
		Labels:   []desktop.Label{{Name: "bug", Color: "d73a4a"}, {Name: "good first issue", Color: "7057ff"}},
		Branches: []string{"18-fix-login"}, PullRequests: []string{"acme/web#21"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Detail =\n%+v\nwant\n%+v", got, want)
	}
}

// A pull request shows its author in place of linked pull requests, and
// its review as shown to the profile's user.
func TestDetailOfAPullRequestShowsItsAuthorInPlaceOfLinkedPullRequests(t *testing.T) {
	got := detailOf(t, fake.ReviewRequestsBoard, "acme/web#50")

	want := desktop.ItemDetail{Ref: "acme/web#50", Kind: "pull_request", Title: "Rotate session keys", URL: "https://github.com/acme/web/pull/50",
		State: "open", Review: "requested", Checks: &desktop.PullChecks{}, Status: "In Progress", StatusGroup: "in_progress", InProject: true,
		Project: "acme/12", ProjectTitle: "Roadmap", Repo: "acme/web", Assignees: []string{}, Labels: []desktop.Label{},
		Branches: []string{}, PullRequests: []string{}, Author: "bob"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Detail =\n%+v\nwant\n%+v", got, want)
	}
}

// A sub-issue names its parent, with the parent's title when the parent
// is an item of the project; a parent issue has its sub-issue progress.
func TestDetailOfASubIssueNamesItsParentAndAParentHasItsProgress(t *testing.T) {
	limit := detailOf(t, fake.SubIssuesBoard, "acme/api#5")
	if limit.Parent != "acme/web#18" || limit.ParentTitle != "Login revamp" || limit.SubIssues != nil {
		t.Errorf("acme/api#5 parent %q %q, sub-issues %v; want acme/web#18 Login revamp, none", limit.Parent, limit.ParentTitle, limit.SubIssues)
	}
	epic := detailOf(t, fake.SubIssuesBoard, "acme/web#18")
	if epic.Parent != "" || epic.SubIssues == nil || *epic.SubIssues != (desktop.SubIssueProgress{Completed: 1, Total: 3}) {
		t.Errorf("acme/web#18 parent %q, sub-issues %v; want none, 1/3", epic.Parent, epic.SubIssues)
	}
	dark := detailOf(t, fake.SubIssuesBoard, "acme/web#30")
	if dark.Parent != "acme/design#1" || dark.ParentTitle != "" {
		t.Errorf("acme/web#30 parent %q %q; want acme/design#1 without a title (outside the project)", dark.Parent, dark.ParentTitle)
	}
}

// A related pull request is not an item of the project: it has no Status.
func TestDetailOfARelatedPullRequestIsNotInTheProject(t *testing.T) {
	got := detailOf(t, fake.RelatedPullsBoard, "acme/web#40")

	if got.InProject || got.Status != "" || got.StatusGroup != "" || got.Author != "alice-acme" || got.State != "open" || got.Review != "review" {
		t.Errorf("Detail = %+v, want an open related pull request by alice-acme awaiting review, not in the project", got)
	}
}

func TestDetailReflectsAStatusChangeAndAnAssignAtOnce(t *testing.T) {
	s, _ := loaded(t)
	ctx := context.Background()

	if _, err := s.SetStatus(ctx, "acme/12", "acme/web#30", "Done"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Assign(ctx, project("acme/12"), "acme/web#30"); err != nil {
		t.Fatal(err)
	}

	got, err := s.Detail(ctx, project("acme/12"), "acme/web#30")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "Done" || got.StatusGroup != "done" || !reflect.DeepEqual(got.Assignees, []string{"alice-acme"}) {
		t.Errorf("Detail = %+v, want Done and assigned to alice-acme", got)
	}
}

func TestDetailOfAnItemOutsideTheSnapshotIsAnError(t *testing.T) {
	s, _ := loaded(t)

	if _, err := s.Detail(context.Background(), project("acme/12"), "acme/web#999"); err == nil {
		t.Error("err = nil, want acme/web#999 not found")
	}
	if _, err := s.Detail(context.Background(), project("acme/99"), "acme/web#18"); err == nil {
		t.Error("err = nil, want project acme/99 not read")
	}
}
