package desktop_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// checksService is a service that has read fake.ChecksBoard as acme/12.
func checksService(t *testing.T) *desktop.Service {
	t.Helper()
	a, _, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.ChecksBoard("alice-acme"))
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

// Each PR row carries its checks cell: the worst signal of an open pull
// request, drafts and related ones included, and "" for merged and closed
// ones.
func TestPullRequestsCarryTheChecksCell(t *testing.T) {
	list, err := checksService(t).PullRequests(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range list.Rows {
		got[r.Ref] = r.Checks
	}
	want := map[string]string{"acme/web#21": "failing", "acme/web#22": "conflict", "acme/web#23": "passing", "acme/web#40": "pending",
		"acme/api#19": "", "acme/api#7": "", "acme/api#41": ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("checks cells = %v, want %v", got, want)
	}
}

// Today's pull request rows carry their checks cell; an issue's is "".
func TestTodayRowsCarryTheChecksCell(t *testing.T) {
	list, err := checksService(t).Today(context.Background(), "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, g := range list.Groups {
		for _, r := range g.Rows {
			got[r.Ref] = r.Checks
		}
	}
	for ref, want := range map[string]string{"acme/web#21": "failing", "acme/web#22": "conflict", "acme/web#18": ""} {
		if c, ok := got[ref]; !ok || c != want {
			t.Errorf("%s: checks cell %q (listed %v), want %q; rows %v", ref, c, ok, want, got)
		}
	}
}

// An open pull request's header has its Checks and Conflict apart, a draft
// included; a merged pull request's and an issue's have none.
func TestDetailOfAnOpenPullRequestHasChecksAndConflict(t *testing.T) {
	for _, tc := range []struct {
		ref  string
		want *desktop.PullChecks
	}{
		{"acme/web#21", &desktop.PullChecks{Checks: "failing"}},
		{"acme/web#22", &desktop.PullChecks{Checks: "passing", Conflict: true}},
		{"acme/web#40", &desktop.PullChecks{Checks: "pending"}},
		{"acme/api#19", nil},
		{"acme/web#18", nil},
	} {
		got, err := checksService(t).Detail(context.Background(), project("acme/12"), tc.ref)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Checks, tc.want) {
			t.Errorf("%s: Checks = %+v, want %+v", tc.ref, got.Checks, tc.want)
		}
	}
}
