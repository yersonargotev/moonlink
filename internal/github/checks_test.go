package github_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

// checkedPull is a pull request node numbered number in state, with the
// status check rollup state given (no rollup when rollup is "") and the
// mergeability given (no mergeable field when mergeable is "").
func checkedPull(id, number, state, rollup, mergeable string) string {
	s := ""
	if rollup != "" {
		s = `,"statusCheckRollup":{"state":"` + rollup + `"}`
	} else {
		s = `,"statusCheckRollup":null`
	}
	if mergeable != "" {
		s += `,"mergeable":"` + mergeable + `"`
	}
	return `{"__typename":"PullRequest","id":"` + id + `","number":` + number + `,"title":"T","url":"u","state":"` + state + `",
		"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"}` + s + `}`
}

// checks is a pull request's Checks and whether it has a Conflict.
type checks struct {
	Checks   app.Checks
	Conflict bool
}

func checksByNumber(items ...[]app.Item) map[int]checks {
	got := map[int]checks{}
	for _, its := range items {
		for _, it := range its {
			got[it.Number] = checks{it.Checks, it.Conflict}
		}
	}
	return got
}

// Board reads the Checks and Conflict of every pull request it reads:
// project items, the pull requests that close a project's issues, and the
// open pull requests of the project repositories. The rollup state maps
// SUCCESS to passing, FAILURE and ERROR to failing, PENDING and EXPECTED
// to pending, and no rollup to none; only CONFLICTING mergeability is a
// Conflict. Merged and closed pull requests have neither; a draft has both.
func TestBoardReadsChecksAndConflictOfOpenPullRequests(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"login":"acme","projectV2":{"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
			"items":{"pageInfo":{"hasNextPage":false,"endCursor":"C1"},"nodes":[
				{"id":"PVTI_1","isArchived":false,"status":null,"content":` + checkedPull("PR_1", "1", "OPEN", "SUCCESS", "MERGEABLE") + `},
				{"id":"PVTI_2","isArchived":false,"status":null,"content":` + checkedPull("PR_2", "2", "OPEN", "FAILURE", "MERGEABLE") + `},
				{"id":"PVTI_3","isArchived":false,"status":null,"content":` + checkedPull("PR_3", "3", "OPEN", "ERROR", "UNKNOWN") + `},
				{"id":"PVTI_4","isArchived":false,"status":null,"content":` + checkedPull("PR_4", "4", "OPEN", "PENDING", "CONFLICTING") + `},
				{"id":"PVTI_5","isArchived":false,"status":null,"content":` + checkedPull("PR_5", "5", "OPEN", "EXPECTED", "") + `},
				{"id":"PVTI_6","isArchived":false,"status":null,"content":` + checkedPull("PR_6", "6", "OPEN", "", "UNKNOWN") + `},
				{"id":"PVTI_7","isArchived":false,"status":null,"content":` + checkedPull("PR_7", "7", "MERGED", "FAILURE", "UNKNOWN") + `},
				{"id":"PVTI_8","isArchived":false,"status":null,"content":` + checkedPull("PR_8", "8", "CLOSED", "PENDING", "CONFLICTING") + `},
				{"id":"PVTI_9","isArchived":false,"status":null,
				 "content":{"__typename":"Issue","id":"I_9","number":9,"title":"Fix login","url":"u","state":"OPEN",
					"repository":{"nameWithOwner":"acme/web"},"closedByPullRequestsReferences":{"nodes":[` +
			checkedPull("PR_10", "10", "OPEN", "FAILURE", "CONFLICTING") + `]}}}
			]}}}}}`,
		`{"data":{"r0":{"pullRequests":{"nodes":[` + checkedPull("PR_11", "11", "OPEN", "PENDING", "MERGEABLE") + `]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	got := checksByNumber(b.Items, b.Related)
	want := map[int]checks{
		1: {app.ChecksPassing, false}, 2: {app.ChecksFailing, false}, 3: {app.ChecksFailing, false},
		4: {app.ChecksPending, true}, 5: {app.ChecksPending, false}, 6: {"", false},
		7: {"", false}, 8: {"", false}, 9: {"", false},
		10: {app.ChecksFailing, true}, 11: {app.ChecksPending, false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("checks by number = %v, want %v", got, want)
	}
}

func TestMyWorkReadsChecksAndConflict(t *testing.T) {
	rt := &searches{results: map[string]string{
		"is:open archived:false assignee:@me sort:updated-desc": `{"issueCount":1,"nodes":[` +
			checkedPull("PR_1", "1", "OPEN", "FAILURE", "CONFLICTING") + `]}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.MyWork(context.Background(), app.Auth{Host: "github.com", Token: "t"}, app.OpenItems)

	if err != nil {
		t.Fatal(err)
	}
	if g, want := checksByNumber(got.Items), (map[int]checks{1: {app.ChecksFailing, true}}); !reflect.DeepEqual(g, want) {
		t.Errorf("checks by number = %v, want %v", g, want)
	}
}

func TestRepoItemsReadsChecksAndConflict(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{"issues":{"totalCount":0,"nodes":[]},
		"pullRequests":{"totalCount":1,"nodes":[` + checkedPull("PR_2", "2", "OPEN", "SUCCESS", "CONFLICTING") + `]}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.RepoItems(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 100)

	if err != nil {
		t.Fatal(err)
	}
	if g, want := checksByNumber(got.Items), (map[int]checks{2: {app.ChecksPassing, true}}); !reflect.DeepEqual(g, want) {
		t.Errorf("checks by number = %v, want %v", g, want)
	}
}

func TestItemReadsChecksAndConflict(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":` +
		checkedPull("PR_1", "1", "OPEN", "EXPECTED", "CONFLICTING") + `}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Item(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 1)

	if err != nil {
		t.Fatal(err)
	}
	if got.Checks != app.ChecksPending || !got.Conflict {
		t.Errorf("Checks, Conflict = %q, %v, want pending, true", got.Checks, got.Conflict)
	}
}

// Conversation reads a pull request's state, Checks, and Conflict too, for
// view; a merged one has neither, and an issue only its state.
func TestConversationReadsStateChecksAndConflict(t *testing.T) {
	for _, tc := range []struct {
		name, typename, fields string
		state                  app.ItemState
		draft                  bool
		want                   checks
	}{
		{"OpenPull", "PullRequest", `"state":"OPEN","isDraft":false,"statusCheckRollup":{"state":"ERROR"},"mergeable":"CONFLICTING"`,
			app.StateOpen, false, checks{app.ChecksFailing, true}},
		{"DraftPull", "PullRequest", `"state":"OPEN","isDraft":true,"statusCheckRollup":{"state":"SUCCESS"},"mergeable":"UNKNOWN"`,
			app.StateOpen, true, checks{app.ChecksPassing, false}},
		{"MergedPull", "PullRequest", `"state":"MERGED","isDraft":false,"statusCheckRollup":{"state":"FAILURE"},"mergeable":"UNKNOWN"`,
			app.StateMerged, false, checks{}},
		{"Issue", "Issue", `"state":"CLOSED"`, app.StateClosed, false, checks{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":{"__typename":"` + tc.typename + `","id":"X_1",
				"title":"T","url":"u","author":{"login":"bob"},"authorAssociation":"MEMBER","body":"","createdAt":"2026-01-01T10:00:00Z",` +
				tc.fields + `,"comments":{"nodes":[]},"reviews":{"nodes":[]},"reviewThreads":{"nodes":[]}}}}}`}}
			c := github.New(github.WithTransport(rt))

			got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 1)

			if err != nil {
				t.Fatal(err)
			}
			if got.State != tc.state || got.Draft != tc.draft || (checks{got.Checks, got.Conflict}) != tc.want {
				t.Errorf("State, Draft, Checks, Conflict = %q, %v, %q, %v, want %q, %v, %q, %v",
					got.State, got.Draft, got.Checks, got.Conflict, tc.state, tc.draft, tc.want.Checks, tc.want.Conflict)
			}
		})
	}
}
