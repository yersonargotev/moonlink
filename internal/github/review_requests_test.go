package github_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

// Board reads the users whose review is requested on every pull request it
// reads: project items, the pull requests that close a project's issues,
// and the open pull requests of the project repositories. A request made
// to a team, or whose requestedReviewer GitHub returns as null, is left out.
func TestBoardReadsUserReviewRequestsOfEveryPullRequest(t *testing.T) {
	pull := func(id, number, reviewRequests string) string {
		return `{"__typename":"PullRequest","id":"` + id + `","number":` + number + `,"title":"T","url":"u","state":"OPEN","isDraft":false,
			"updatedAt":"2026-01-03T09:00:00Z","headRefName":"b","reviewDecision":"REVIEW_REQUIRED","repository":{"nameWithOwner":"acme/web"},
			"author":{"login":"bob"},"assignees":{"nodes":[]},"comments":{"totalCount":0},"reviewRequests":{"nodes":[` + reviewRequests + `]}}`
	}
	const alice, carol = `{"requestedReviewer":{"login":"alice"}}`, `{"requestedReviewer":{"login":"Carol"}}`
	const team, gone = `{"requestedReviewer":{}}`, `{"requestedReviewer":null}`
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"login":"acme","projectV2":{"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
			"items":{"pageInfo":{"hasNextPage":false,"endCursor":"C1"},"nodes":[
				{"id":"PVTI_1","isArchived":false,"status":null,"content":` + pull("PR_1", "1", alice+","+team+","+carol) + `},
				{"id":"PVTI_2","isArchived":false,"status":null,"content":` + pull("PR_2", "2", team+","+gone) + `},
				{"id":"PVTI_3","isArchived":false,"status":null,
				 "content":{"__typename":"Issue","id":"I_3","number":3,"title":"Fix login","url":"u","state":"OPEN",
					"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},"assignees":{"nodes":[]},"comments":{"totalCount":0},
					"linkedBranches":{"nodes":[]},"closedByPullRequestsReferences":{"nodes":[` + pull("PR_4", "4", alice) + `]}}}
			]}}}}}`,
		`{"data":{"r0":{"pullRequests":{"nodes":[` + pull("PR_5", "5", carol+","+alice) + `]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	got := map[int][]string{}
	for _, it := range append(b.Items, b.Related...) {
		got[it.Number] = it.ReviewRequests
	}
	want := map[int][]string{1: {"alice", "Carol"}, 2: nil, 3: nil, 4: {"alice"}, 5: {"Carol", "alice"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("review requests by pull request number = %v, want %v", got, want)
	}
}
