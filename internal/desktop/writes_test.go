package desktop_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// loaded is a service over a healthy machine that has read its pinned
// projects once, as the window does when it opens.
func loaded(t *testing.T) (*desktop.Service, *fake.GitHub) {
	t.Helper()
	a, _, gh := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, gh
}

// waitFor waits up to a second for cond, which another goroutine makes true.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

// row is the Issues tab's row for ref in acme/12, in the whole project.
func row(t *testing.T, s *desktop.Service, ref string) desktop.IssueRow {
	t.Helper()
	list, err := s.Issues(context.Background(), "acme/12", "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list.Rows {
		if r.Ref == ref {
			return r
		}
	}
	t.Fatalf("%s is not in the Issues tab", ref)
	return desktop.IssueRow{}
}

func TestSetStatusShowsAtOnceAndWritesAsTheOwningProfile(t *testing.T) {
	s, gh := loaded(t)
	release := gh.HoldStatusChanges()
	done := make(chan error, 1)
	go func() {
		_, err := s.SetStatus(context.Background(), "acme/12", "acme/api#5", "In Progress")
		done <- err
	}()

	waitFor(t, func() bool { return row(t, s, "acme/api#5").Status == "In Progress" })
	if _, err := s.Sidebar(context.Background()); err != nil { // a refresh that lands before GitHub answers
		t.Fatal(err)
	}
	if r := row(t, s, "acme/api#5"); r.Status != "In Progress" || r.StatusGroup != "in_progress" {
		t.Errorf("after a refresh while pending, row = %+v, want In Progress", r)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	changes := gh.StatusChanges()
	if len(changes) != 1 || changes[0].Auth.Token != "tok-acme" || changes[0].ItemID != "PVTI_2" || changes[0].OptionID != "o2" {
		t.Errorf("status changes = %+v, want PVTI_2 to o2 as tok-acme", changes)
	}
	if got := row(t, s, "acme/api#5").Status; got != "In Progress" {
		t.Errorf("after success, Status = %q, want In Progress", got)
	}
}

func TestAFailedSetStatusIsReportedAndRolledBack(t *testing.T) {
	s, gh := loaded(t)
	gh.FailStatusChanges(errors.New("forbidden"))

	_, err := s.SetStatus(context.Background(), "acme/12", "acme/api#5", "Done")

	if err == nil || !strings.Contains(err.Error(), "acme/api#5") || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("err = %v, want one naming acme/api#5 and GitHub's error", err)
	}
	if got := row(t, s, "acme/api#5").Status; got != "Todo" {
		t.Errorf("Status = %q, want Todo back", got)
	}
}

func TestSetStatusRefusesAnUnknownStatus(t *testing.T) {
	s, gh := loaded(t)

	if _, err := s.SetStatus(context.Background(), "acme/12", "acme/api#5", "Blocked"); err == nil {
		t.Error("err = nil, want unknown status")
	}
	if n := len(gh.StatusChanges()); n != 0 {
		t.Errorf("%d status changes, want none", n)
	}
}

func TestAssignAssignsTheOwningProfilesUserAndShowsIt(t *testing.T) {
	s, gh := loaded(t)

	got, err := s.Assign(context.Background(), "acme/12", "acme/web#30")
	if err != nil {
		t.Fatal(err)
	}

	if want := "Assigned alice-acme to acme/web#30"; got != want {
		t.Errorf("outcome = %q, want %q", got, want)
	}
	if m := gh.Mutations(); len(m) != 1 || m[0] != "tok-acme AddAssignee I_3 alice-acme" {
		t.Errorf("mutations = %q, want one AddAssignee as tok-acme", m)
	}
	if a := row(t, s, "acme/web#30").Assignees; len(a) != 1 || a[0] != "alice-acme" {
		t.Errorf("assignees = %v, want [alice-acme]", a)
	}
}

func TestAssignSomeoneAlreadyAssignedChangesNothing(t *testing.T) {
	s, gh := loaded(t)

	got, err := s.Assign(context.Background(), "acme/12", "acme/web#18")
	if err != nil {
		t.Fatal(err)
	}

	if want := "acme/web#18 is already assigned to alice-acme"; got != want {
		t.Errorf("outcome = %q, want %q", got, want)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestAFailedAssignIsReportedAndChangesNothing(t *testing.T) {
	s, gh := loaded(t)
	gh.FailMutation("AddAssignee", errors.New("forbidden"))

	if _, err := s.Assign(context.Background(), "acme/12", "acme/web#30"); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("err = %v, want GitHub's error", err)
	}
	if a := row(t, s, "acme/web#30").Assignees; len(a) != 0 {
		t.Errorf("assignees = %v, want none", a)
	}
}

func TestCommentPostsAsTheOwningProfile(t *testing.T) {
	s, gh := loaded(t)

	got, err := s.Comment(context.Background(), "acme/12", "acme/web#18", "On it")
	if err != nil {
		t.Fatal(err)
	}

	if want := "Commented on acme/web#18: https://github.com/acme/web/issues/18#issuecomment-1"; got != want {
		t.Errorf("outcome = %q, want %q", got, want)
	}
	if m := gh.Mutations(); len(m) != 1 || m[0] != `tok-acme AddComment I_1 "On it"` {
		t.Errorf("mutations = %q, want one AddComment as tok-acme", m)
	}
}

func TestCommentRefusesABlankComment(t *testing.T) {
	s, gh := loaded(t)

	if _, err := s.Comment(context.Background(), "acme/12", "acme/web#18", "  \n"); err == nil {
		t.Error("err = nil, want comment is empty")
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestAFailedCommentIsReported(t *testing.T) {
	s, gh := loaded(t)
	gh.FailMutation("AddComment", errors.New("locked"))

	if _, err := s.Comment(context.Background(), "acme/12", "acme/web#18", "On it"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("err = %v, want GitHub's error", err)
	}
}

func TestCreateIssueCreatesItInTheProjectAndListsItAtOnce(t *testing.T) {
	s, gh := loaded(t)

	got, err := s.CreateIssue(context.Background(), "acme/12", desktop.NewIssue{Repo: "acme/web", Title: "Export CSV", Body: "As a file", Status: "Todo"})
	if err != nil {
		t.Fatal(err)
	}

	want := desktop.Created{Ref: "acme/web#100", URL: "https://github.com/acme/web/issues/100", Mine: true,
		Message: "Created acme/web#100 https://github.com/acme/web/issues/100"}
	if got != want {
		t.Errorf("Created = %+v\nwant      %+v", got, want)
	}
	if b := gh.IssueBody("acme/web", 100); b != "As a file" {
		t.Errorf("body = %q, want As a file", b)
	}
	if c := gh.StatusChanges(); len(c) != 1 || c[0].Auth.Token != "tok-acme" {
		t.Errorf("status changes = %+v, want one as tok-acme", c)
	}
	if r := row(t, s, "acme/web#100"); r.Status != "Todo" || len(r.Assignees) != 1 || r.Assignees[0] != "alice-acme" {
		t.Errorf("row = %+v, want Todo, assigned to alice-acme", r)
	}
}

func TestCreateIssueRefusesAnEmptyTitle(t *testing.T) {
	s, _ := loaded(t)

	if _, err := s.CreateIssue(context.Background(), "acme/12", desktop.NewIssue{Repo: "acme/web", Title: " "}); err == nil {
		t.Error("err = nil, want title is empty")
	}
}

func TestCreateIssueReportsAnIssueCreatedButNotAddedToTheProject(t *testing.T) {
	s, gh := loaded(t)
	gh.FailMutation("AddToProject", errors.New("forbidden"))

	got, err := s.CreateIssue(context.Background(), "acme/12", desktop.NewIssue{Repo: "acme/web", Title: "Export CSV"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Ref != "acme/web#100" || !strings.Contains(got.Problem, "forbidden") || !strings.Contains(got.Problem, "acme/web#100") {
		t.Errorf("Created = %+v, want acme/web#100 with the problem", got)
	}
	list, _ := s.Issues(context.Background(), "acme/12", "", true)
	for _, r := range list.Rows {
		if r.Ref == "acme/web#100" {
			t.Error("acme/web#100 is listed, but it is not in the project")
		}
	}
}

func TestIssuesOffersTheProjectsStatusesAndRepositories(t *testing.T) {
	s, _ := loaded(t)

	list, err := s.Issues(context.Background(), "acme/12", "", true)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Todo", "In Progress", "Done"}; !slices.Equal(list.Statuses, want) {
		t.Errorf("Statuses = %v, want %v", list.Statuses, want)
	}
	if want := []string{"acme/api", "acme/web"}; !slices.Equal(list.Repositories, want) {
		t.Errorf("Repositories = %v, want %v", list.Repositories, want)
	}
}
