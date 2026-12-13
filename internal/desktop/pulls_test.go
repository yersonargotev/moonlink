package desktop_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// pullKeys are the rows' item references, in order.
func pullKeys(rows []desktop.PullRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Ref)
	}
	return out
}

func TestPullRequestsListsTheProjectsThenTheRelatedOnesWithTheUsersReviewRequests(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.ReviewRequestsBoard("alice-acme"))
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	mine, err := s.PullRequests(context.Background(), project("acme/12"), "", false)
	if err != nil {
		t.Fatal(err)
	}

	// Mine: written by, assigned to, or asking a review of alice-acme; a
	// request left on the merged acme/api#54 no longer counts.
	want := []string{"acme/web#21", "acme/web#22", "acme/api#19", "acme/web#50", "acme/web#51", "acme/web#53"}
	if got := pullKeys(mine.Rows); !reflect.DeepEqual(got, want) {
		t.Errorf("mine rows = %v, want %v", got, want)
	}
	if mine.Shown != 6 || mine.Total != 10 || mine.All || mine.Source != project("acme/12") {
		t.Errorf("list = %+v, want mine 6/10 of acme/12", mine)
	}
	if got, want := mine.Rows[3], (desktop.PullRow{Ref: "acme/web#50", Repo: "acme/web", Number: 50, Title: "Rotate session keys",
		URL: "https://github.com/acme/web/pull/50", State: "open", Review: "requested", Project: "acme/12", Status: "In Progress",
		StatusGroup: "in_progress", InProject: true, Assignees: []string{}, Labels: []desktop.Label{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("acme/web#50 = %+v, want %+v", got, want)
	}
	if got := mine.Rows[1]; got.State != "draft" || got.Review != "" {
		t.Errorf("acme/web#22 = %+v, want a draft without a review", got)
	}
	if got := mine.Rows[5]; got.InProject || got.Status != "" || got.Review != "requested" {
		t.Errorf("related acme/web#53 = %+v, want it outside the project, requested", got)
	}

	all, err := s.PullRequests(context.Background(), project("acme/12"), "acme/api", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pullKeys(all.Rows), []string{"acme/api#19", "acme/api#7", "acme/api#52", "acme/api#54"}; !reflect.DeepEqual(got, want) {
		t.Errorf("all rows in acme/api = %v, want %v", got, want)
	}
	if got := all.Rows[3]; got.State != "merged" || got.Review != "approved" {
		t.Errorf("acme/api#54 = %+v, want merged and approved, not requested", got)
	}
	if all.Repo != "acme/api" || all.Shown != 4 || all.Total != 4 {
		t.Errorf("list = %+v, want all 4/4 in acme/api", all)
	}
}

func TestPullRequestsDropANarrowingToARepositoryOutsideTheProject(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.PullRequests(context.Background(), project("acme/12"), "acme/gone", true)
	if err != nil {
		t.Fatal(err)
	}

	if got.Repo != "" || got.Shown != 5 {
		t.Errorf("list = %+v, want the whole project's 5 pull requests", got)
	}
}
