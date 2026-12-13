package desktop_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// The pull request and sub-issue writes are the TUI's: a project Status
// (not on a related pull request, which has none), assigning the owning
// profile's user, and a comment. MoonLink has no write of its own for
// sub-issues or releases; a sub-issue is an issue, written as any other.

// loadedWith is a service over a healthy machine whose acme/12 is board,
// after reading its pinned projects once.
func loadedWith(t *testing.T, board func(user string) app.Board) (*desktop.Service, *fake.GitHub) {
	t.Helper()
	a, _, gh := healthyMachine(t)
	b := board("alice-acme")
	b.Status = fake.RoadmapBoard("alice-acme").Status
	gh.SetBoard("github.com", "tok-acme", b)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, gh
}

// pullRow is the PRs tab's row for ref in acme/12, in the whole project.
func pullRow(t *testing.T, s *desktop.Service, ref string) desktop.PullRow {
	t.Helper()
	list, err := s.PullRequests(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list.Rows {
		if r.Ref == ref {
			return r
		}
	}
	t.Fatalf("%s is not in the PRs tab", ref)
	return desktop.PullRow{}
}

func TestPullRequestsOfferTheProjectsStatuses(t *testing.T) {
	s, _ := loaded(t)

	list, err := s.PullRequests(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Todo", "In Progress", "Done"}; !slices.Equal(list.StatusFields["acme/12"].Options, want) {
		t.Errorf("Statuses = %v, want %v", list.StatusFields["acme/12"].Options, want)
	}
}

func TestSetStatusOnAPullRequestWritesAsTheOwningProfileAndShowsIt(t *testing.T) {
	s, gh := loaded(t)

	got, err := s.SetStatus(context.Background(), "acme/12", "acme/web#21", "In Progress")
	if err != nil {
		t.Fatal(err)
	}

	if want := "Set acme/web#21 to In Progress"; got != want {
		t.Errorf("outcome = %q, want %q", got, want)
	}
	changes := gh.StatusChanges()
	if len(changes) != 1 || changes[0].Auth.Token != "tok-acme" || changes[0].ItemID != "PVTI_3" || changes[0].OptionID != "o2" {
		t.Errorf("status changes = %+v, want PVTI_3 to o2 as tok-acme", changes)
	}
	if r := pullRow(t, s, "acme/web#21"); r.Status != "In Progress" || r.StatusGroup != "in_progress" {
		t.Errorf("row = %+v, want In Progress", r)
	}
}

func TestAFailedSetStatusOnAPullRequestIsRolledBack(t *testing.T) {
	s, gh := loaded(t)
	gh.FailStatusChanges(errors.New("forbidden"))

	_, err := s.SetStatus(context.Background(), "acme/12", "acme/web#22", "Done")

	if err == nil || !strings.Contains(err.Error(), "acme/web#22") || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("err = %v, want one naming acme/web#22 and GitHub's error", err)
	}
	if got := pullRow(t, s, "acme/web#22").Status; got != "In Progress" {
		t.Errorf("Status = %q, want In Progress back", got)
	}
}

func TestARelatedPullRequestHasNoStatusToSet(t *testing.T) {
	s, gh := loadedWith(t, fake.ReviewRequestsBoard)

	if _, err := s.SetStatus(context.Background(), "acme/12", "acme/web#53", "Todo"); err == nil {
		t.Error("err = nil, want acme/web#53 is not in the project")
	}
	if n := len(gh.StatusChanges()); n != 0 {
		t.Errorf("%d status changes, want none", n)
	}
}

func TestAssignAndCommentOnARelatedPullRequestWriteAsTheOwningProfile(t *testing.T) {
	s, gh := loadedWith(t, fake.ReviewRequestsBoard)

	assigned, err := s.Assign(context.Background(), project("acme/12"), "acme/web#53")
	if err != nil {
		t.Fatal(err)
	}
	commented, err := s.Comment(context.Background(), project("acme/12"), "acme/web#53", "Looks good")
	if err != nil {
		t.Fatal(err)
	}

	if want := "Assigned alice-acme to acme/web#53"; assigned != want {
		t.Errorf("assign outcome = %q, want %q", assigned, want)
	}
	if !strings.HasPrefix(commented, "Commented on acme/web#53: ") {
		t.Errorf("comment outcome = %q, want Commented on acme/web#53", commented)
	}
	want := []string{"tok-acme AddAssignee PR_53 alice-acme", `tok-acme AddComment PR_53 "Looks good"`}
	if m := gh.Mutations(); !slices.Equal(m, want) {
		t.Errorf("mutations = %q, want %q", m, want)
	}
}

func TestAFailedCommentOnAPullRequestIsReported(t *testing.T) {
	s, gh := loaded(t)
	gh.FailMutation("AddComment", errors.New("locked"))

	if _, err := s.Comment(context.Background(), project("acme/12"), "acme/web#21", "On it"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("err = %v, want GitHub's error", err)
	}
}

func TestASubIssueIsWrittenAsAnyIssue(t *testing.T) {
	s, gh := loadedWith(t, fake.SubIssueTreeBoard)

	if _, err := s.SetStatus(context.Background(), "acme/12", "acme/web#20", "Done"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Comment(context.Background(), project("acme/12"), "acme/web#20", "Validated"); err != nil {
		t.Fatal(err)
	}

	if r := row(t, s, "acme/web#20"); r.Status != "Done" || r.Depth != 2 || r.Parent != "acme/web#19" {
		t.Errorf("row = %+v, want the sub-issue two levels down, Done", r)
	}
	if c := gh.StatusChanges(); len(c) != 1 || c[0].Auth.Token != "tok-acme" || c[0].ItemID != "PVTI_20" || c[0].OptionID != "o3" {
		t.Errorf("status changes = %+v, want PVTI_20 to o3 as tok-acme", c)
	}
	if m := gh.Mutations(); len(m) != 1 || m[0] != `tok-acme AddComment I_20 "Validated"` {
		t.Errorf("mutations = %q, want one AddComment on I_20 as tok-acme", m)
	}
}
