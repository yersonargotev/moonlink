package github_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

func TestRepoItemsReadsOpenIssuesThenPullRequestsWithTheirTotals(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{
		"issues":{"totalCount":1234,"nodes":[{"__typename":"Issue","id":"I_40","number":40,"title":"Retry webhooks",
			"url":"https://github.com/acme/api/issues/40","state":"OPEN","repository":{"nameWithOwner":"acme/api"},
			"author":{"login":"carol"},"assignees":{"nodes":[{"login":"alice"}]},"comments":{"totalCount":2},
			"closedByPullRequestsReferences":{"nodes":[{"__typename":"PullRequest","number":42,"url":"https://github.com/acme/api/pull/42",
				"repository":{"nameWithOwner":"acme/api"}}]}}]},
		"pullRequests":{"totalCount":7,"nodes":[{"__typename":"PullRequest","id":"PR_42","number":42,"title":"Paginate search",
			"url":"https://github.com/acme/api/pull/42","state":"OPEN","isDraft":true,"repository":{"nameWithOwner":"acme/api"},
			"author":{"login":"alice"},"reviewRequests":{"nodes":[{"requestedReviewer":{"login":"bob"}},{"requestedReviewer":{}}]}}]}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.RepoItems(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/api", 100)

	if err != nil {
		t.Fatal(err)
	}
	want := app.RepoItems{OpenCounts: app.OpenCounts{Issues: 1234, PullRequests: 7}, Items: []app.Item{
		{ContentID: "I_40", Kind: app.KindIssue, Repo: "acme/api", Number: 40, Title: "Retry webhooks",
			URL: "https://github.com/acme/api/issues/40", State: app.StateOpen, Author: "carol", Assignees: []string{"alice"}, Comments: 2,
			PullRequests: []app.PullRef{{Repo: "acme/api", Number: 42, URL: "https://github.com/acme/api/pull/42"}}},
		{ContentID: "PR_42", Kind: app.KindPullRequest, Repo: "acme/api", Number: 42, Title: "Paginate search",
			URL: "https://github.com/acme/api/pull/42", State: app.StateOpen, Draft: true, Author: "alice", ReviewRequests: []string{"bob"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RepoItems =\n%+v\nwant\n%+v", got, want)
	}
	if v := rt.vars[0]; v["owner"] != "acme" || v["name"] != "api" || v["first"] != float64(100) {
		t.Errorf("variables = %v, want acme/api, first 100", v)
	}
	if q := rt.queries[0]; !strings.Contains(q, "issues(states: OPEN") || !strings.Contains(q, "pullRequests(states: OPEN") ||
		strings.Count(q, "orderBy: {field: UPDATED_AT, direction: DESC}") != 2 {
		t.Errorf("query does not read open items most recently updated first:\n%s", q)
	}
}

func TestRepoItemsReportsUnknownRepository(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repository":null},
		"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository with the name 'acme/nope'."}]}`}))

	_, err := c.RepoItems(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/nope", 100)

	if err == nil || !strings.Contains(err.Error(), "repository acme/nope not found on github.com") {
		t.Fatalf("err = %v, want not found", err)
	}
}
