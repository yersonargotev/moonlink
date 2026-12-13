package desktop_test

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestSidebarDoesNotFoldAProjectWithOneRepository(t *testing.T) {
	a, _, gh := healthyMachine(t)
	side := fake.RoadmapBoard("alice")
	side.Project = app.Project{ID: "PVT_3", Owner: "alice-labs", Number: 3, Title: "Side project"}
	side.Items = side.Items[:1]
	gh.SetBoard("github.com", "tok-alice", side)

	got, err := desktop.New(a).Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if p := got.Projects[1]; p.Ref != "alice-labs/3" || len(p.Repos) != 0 {
		t.Errorf("Projects[1] = %+v, want alice-labs/3 without repositories", p)
	}
}

func TestSidebarStartsInTheConfigsDefaultScope(t *testing.T) {
	for _, c := range []struct {
		config string
		all    bool
	}{{"", false}, {"default_scope: all\n", true}, {"default_scope: mine\n", false}} {
		a, sys, _ := healthyMachine(t)
		sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfiles+c.config)

		got, err := desktop.New(a).Sidebar(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got.All != c.all {
			t.Errorf("with %q, All = %v, want %v", c.config, got.All, c.all)
		}
	}
}

// keys are the rows' item references, in order.
func keys(rows []desktop.IssueRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Ref)
	}
	return out
}

func TestIssuesListsAProjectsIssuesWithStatusAndAssignees(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Issues(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"acme/web#18", "acme/api#5", "acme/web#30", "acme/api#2"}; !reflect.DeepEqual(keys(got.Rows), want) {
		t.Fatalf("rows = %v, want %v (issues only, in project order)", keys(got.Rows), want)
	}
	want := desktop.IssueRow{Ref: "acme/web#18", Repo: "acme/web", Number: 18, Title: "Fix login",
		URL: "https://github.com/acme/web/issues/18", State: "open", Project: "acme/12", Status: "In Progress", StatusGroup: "in_progress",
		Assignees: []string{"Alice-acme", "carol"}, Labels: []desktop.Label{}, Up: -1}
	if !reflect.DeepEqual(got.Rows[0], want) {
		t.Errorf("row = %+v\nwant  %+v", got.Rows[0], want)
	}
	if r := got.Rows[2]; r.Status != "" || r.StatusGroup != "" || r.Assignees == nil {
		t.Errorf("acme/web#30 = %+v, want no Status and an empty, non-nil assignee list", r)
	}
	if got.Shown != 4 || got.Total != 4 || !got.All {
		t.Errorf("Shown/Total/All = %d/%d/%v, want 4/4/true", got.Shown, got.Total, got.All)
	}
}

func TestIssuesInTheMineScopeShowOnlyTheProfileUsersIssues(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Issues(context.Background(), project("acme/12"), "", false)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"acme/web#18", "acme/api#2"}; !reflect.DeepEqual(keys(got.Rows), want) {
		t.Errorf("rows = %v, want %v (assigned to the work profile's alice-acme)", keys(got.Rows), want)
	}
	if got.Shown != 2 || got.Total != 4 || got.All {
		t.Errorf("Shown/Total/All = %d/%d/%v, want 2/4/false", got.Shown, got.Total, got.All)
	}
}

func TestIssuesNarrowToAProjectRepository(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Issues(context.Background(), project("acme/12"), "ACME/Web", true)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"acme/web#18", "acme/web#30"}; !reflect.DeepEqual(keys(got.Rows), want) {
		t.Errorf("rows = %v, want %v", keys(got.Rows), want)
	}
	if got.Repo != "ACME/Web" || got.Total != 2 {
		t.Errorf("Repo/Total = %q/%d, want the narrowing kept and 2 issues", got.Repo, got.Total)
	}
}

func TestIssuesDropANarrowingToARepositoryTheProjectNoLongerHas(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Issues(context.Background(), project("acme/12"), "acme/gone", true)
	if err != nil {
		t.Fatal(err)
	}

	if got.Repo != "" || len(got.Rows) != 4 {
		t.Errorf("Repo = %q with %d rows, want the whole project's 4 issues", got.Repo, len(got.Rows))
	}
}

func TestIssuesNestSubIssuesUnderTheirParentWithProgress(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.SubIssuesBoard("alice-acme"))
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Issues(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	type place struct {
		Ref       string
		Depth, Up int
		Children  bool
		Parent    string
		Progress  string
	}
	var places []place
	for _, r := range got.Rows {
		p := place{Ref: r.Ref, Depth: r.Depth, Up: r.Up, Children: r.Children, Parent: r.Parent}
		if r.SubIssues != nil {
			p.Progress = fmt.Sprintf("%d/%d", r.SubIssues.Completed, r.SubIssues.Total)
		}
		places = append(places, p)
	}
	want := []place{
		{"acme/web#18", 0, -1, true, "", "1/3"},
		{"acme/api#5", 1, 0, false, "acme/web#18", ""},
		{"acme/web#19", 1, 0, true, "acme/web#18", "1/1"},
		{"acme/web#20", 2, 2, false, "acme/web#19", ""},
		{"acme/web#30", 0, -1, false, "acme/design#1", ""}, // its parent is outside the project
	}
	if !reflect.DeepEqual(places, want) {
		t.Errorf("tree =\n%+v\nwant\n%+v", places, want)
	}
}

func TestIssuesOfAProjectNotReadYetFail(t *testing.T) {
	a, _, _ := healthyMachine(t)

	if _, err := desktop.New(a).Issues(context.Background(), project("acme/99"), "", true); err == nil {
		t.Error("Issues of an unread project did not fail")
	}
}

func TestTheListsSayWhichTodayGroupEachStatusOptionMapsTo(t *testing.T) {
	s, _ := loaded(t)
	want := map[string]string{"Todo": "up_next", "In Progress": "in_progress", "Done": "done"}

	issues, err := s.Issues(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	pulls, err := s.PullRequests(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if got := issues.StatusFields["acme/12"].Groups; !maps.Equal(got, want) {
		t.Errorf("Issues StatusFields groups = %v, want %v", got, want)
	}
	if got := pulls.StatusFields["acme/12"].Groups; !maps.Equal(got, want) {
		t.Errorf("PullRequests StatusFields groups = %v, want %v", got, want)
	}
}
