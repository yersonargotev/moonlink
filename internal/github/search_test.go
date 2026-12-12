package github_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

// searches answers each GraphQL search request by its query variable q
// (`{"data":{"search":{"issueCount":0,"nodes":[]}}}` for one it does not
// know) and records the searches and the queries, safe for the concurrent
// requests MyWork makes.
type searches struct {
	mu      sync.Mutex
	results map[string]string // the search field's JSON by q
	qs      []string
	queries []string
}

func (s *searches) RoundTrip(req *http.Request) (*http.Response, error) {
	var in struct {
		Query     string
		Variables struct{ Q string }
	}
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.qs = append(s.qs, in.Variables.Q)
	s.queries = append(s.queries, in.Query)
	result, ok := s.results[in.Variables.Q]
	s.mu.Unlock()
	if !ok {
		result = `{"issueCount":0,"nodes":[]}`
	}
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":{"search":` + result + `}}`)),
		Request:    req,
	}, nil
}

// The open My work searches, in order: assigned items, authored pull
// requests, and pull requests whose review is requested from the user
// (user-review-requested, so not from their teams).
func TestMyWorkSearchesTheMineScopeOfTheTokensUser(t *testing.T) {
	rt := &searches{results: map[string]string{
		"is:open archived:false assignee:@me sort:updated-desc": `{"issueCount":2,"nodes":[
    {"__typename":"Issue","id":"I_1","number":3,"title":"Third-party bug","url":"https://github.com/oss/tool/issues/3",
     "state":"OPEN","updatedAt":"2026-01-04T10:00:00Z","repository":{"nameWithOwner":"oss/tool"},"author":{"login":"bob"},
     "assignees":{"nodes":[{"login":"alice"}]},"comments":{"totalCount":0},"linkedBranches":{"nodes":[]},
     "closedByPullRequestsReferences":{"nodes":[{"__typename":"PullRequest","id":"PR_9","number":9,"state":"OPEN",
       "url":"https://github.com/oss/tool/pull/9","repository":{"nameWithOwner":"oss/tool"}}]}},
    {"__typename":"PullRequest","id":"PR_1","number":21,"title":"Fix redirect","url":"https://github.com/acme/web/pull/21",
     "state":"OPEN","isDraft":true,"updatedAt":"2026-01-03T10:00:00Z","repository":{"nameWithOwner":"acme/web"},
     "author":{"login":"alice"},"assignees":{"nodes":[{"login":"alice"}]},"reviewRequests":{"nodes":[]},"comments":{"totalCount":1}}]},
  "s1":{"issueCount":1,"nodes":[
    {"__typename":"PullRequest","id":"PR_1","number":21,"title":"Fix redirect","url":"https://github.com/acme/web/pull/21",
     "state":"OPEN","isDraft":true,"updatedAt":"2026-01-03T10:00:00Z","repository":{"nameWithOwner":"acme/web"},
     "author":{"login":"alice"},"assignees":{"nodes":[{"login":"alice"}]},"reviewRequests":{"nodes":[]},"comments":{"totalCount":1}}]}`,
		"is:open is:pr archived:false user-review-requested:@me sort:updated-desc": `{"issueCount":150,"nodes":[
    {"__typename":"PullRequest","id":"PR_2","number":7,"title":"Review me","url":"https://github.com/lib/core/pull/7",
     "state":"OPEN","updatedAt":"2026-01-05T08:00:00Z","repository":{"nameWithOwner":"lib/core"},"author":{"login":"bob"},
     "assignees":{"nodes":[]},"reviewRequests":{"nodes":[{"requestedReviewer":{"login":"alice"}},{"requestedReviewer":{}}]},
     "comments":{"totalCount":0}}]}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.MyWork(context.Background(), app.Auth{Host: "github.com", Token: "t"}, app.OpenItems)

	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(rt.qs)
	wantQs := []string{
		"is:open archived:false assignee:@me sort:updated-desc",
		"is:open is:pr archived:false author:@me sort:updated-desc",
		"is:open is:pr archived:false user-review-requested:@me sort:updated-desc",
	}
	if !reflect.DeepEqual(rt.qs, wantQs) {
		t.Errorf("searches = %q, want %q", rt.qs, wantQs)
	}
	if q := rt.queries[0]; !strings.Contains(q, "search(query: $q, type: ISSUE, first: 100)") {
		t.Errorf("query = %s", q)
	}
	ts := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	want := app.MyWork{Cut: true, Items: []app.Item{
		{ContentID: "PR_2", Kind: app.KindPullRequest, Repo: "lib/core", Number: 7, Title: "Review me",
			URL: "https://github.com/lib/core/pull/7", State: app.StateOpen, Author: "bob", ReviewRequests: []string{"alice"},
			UpdatedAt: ts("2026-01-05T08:00:00Z")},
		{ContentID: "I_1", Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug",
			URL: "https://github.com/oss/tool/issues/3", State: app.StateOpen, Author: "bob", Assignees: []string{"alice"},
			PullRequests: []app.PullRef{{Repo: "oss/tool", Number: 9, URL: "https://github.com/oss/tool/pull/9", State: app.StateOpen}},
			UpdatedAt:    ts("2026-01-04T10:00:00Z")},
		{ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix redirect",
			URL: "https://github.com/acme/web/pull/21", State: app.StateOpen, Draft: true, Author: "alice", Assignees: []string{"alice"},
			Comments: 1, UpdatedAt: ts("2026-01-03T10:00:00Z")},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MyWork =\n%+v\nwant\n%+v", got, want)
	}
}

// closedPull is a closed pull request node numbered n, updated n minutes
// after 2026-01-01.
func closedPull(n int) string {
	return fmt.Sprintf(`{"__typename":"PullRequest","id":"PR_%d","number":%d,"state":"MERGED","updatedAt":"%s",
     "repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},"assignees":{"nodes":[]},"reviewRequests":{"nodes":[]}}`,
		n, n, time.Date(2026, 1, 1, 0, n, 0, 0, time.UTC).Format(time.RFC3339))
}

// All states run the open and the closed searches. Closed pull requests
// come from two searches (authored, assigned) and are capped together at
// the 100 most recently updated; dropping some cuts the result.
func TestMyWorkCapsClosedPullRequestsAtTheMostRecentHundred(t *testing.T) {
	var authored, assigned []string
	for n := 1; n <= 60; n++ {
		authored = append(authored, closedPull(n))
		assigned = append(assigned, closedPull(60+n))
	}
	rt := &searches{results: map[string]string{
		"is:closed is:pr archived:false author:@me sort:updated-desc":   `{"issueCount":60,"nodes":[` + strings.Join(authored, ",") + `]}`,
		"is:closed is:pr archived:false assignee:@me sort:updated-desc": `{"issueCount":60,"nodes":[` + strings.Join(assigned, ",") + `]}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.MyWork(context.Background(), app.Auth{Host: "github.com", Token: "t"}, app.AllItems)

	if err != nil {
		t.Fatal(err)
	}
	if len(rt.qs) != 6 || !slices.Contains(rt.qs, "is:closed is:issue archived:false assignee:@me sort:updated-desc") {
		t.Errorf("searches = %q, want the three open and the three closed", rt.qs)
	}
	if len(got.Items) != 100 || got.Items[0].Number != 120 || got.Items[99].Number != 21 || !got.Cut {
		t.Errorf("got %d items, first #%d, last #%d, cut %v; want 100 from #120 to #21, cut",
			len(got.Items), got.Items[0].Number, got.Items[len(got.Items)-1].Number, got.Cut)
	}
}
