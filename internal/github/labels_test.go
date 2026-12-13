package github_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

const (
	bugLabel  = `{"name":"bug","color":"d73a4a"}`
	docsLabel = `{"name":"docs","color":"0075ca"}`
)

var (
	bug  = app.Label{Name: "bug", Color: "d73a4a"}
	docs = app.Label{Name: "docs", Color: "0075ca"}
)

// labelledPull is a pull request node numbered number with the labels JSON
// given (no labels field at all when labels is "").
func labelledPull(id, number, labels string) string {
	l := ""
	if labels != "" {
		l = `,"labels":{"nodes":[` + labels + `]}`
	}
	return `{"__typename":"PullRequest","id":"` + id + `","number":` + number + `,"title":"T","url":"u","state":"OPEN",
		"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"}` + l + `}`
}

func labelledIssue(id, number, labels, closing string) string {
	return `{"__typename":"Issue","id":"` + id + `","number":` + number + `,"title":"T","url":"u","state":"OPEN",
		"repository":{"nameWithOwner":"acme/web"},"labels":{"nodes":[` + labels + `]},
		"closedByPullRequestsReferences":{"nodes":[` + closing + `]}}`
}

func labelsByNumber(items ...[]app.Item) map[int][]app.Label {
	got := map[int][]app.Label{}
	for _, its := range items {
		for _, it := range its {
			got[it.Number] = it.Labels
		}
	}
	return got
}

// Board reads the Labels, in GitHub's order, of the project's issues and
// pull requests and of the related pull requests: those that close an
// issue and the open ones of the project repositories. An item without
// labels in the response has none.
func TestBoardReadsLabelsOfItemsAndRelatedPullRequests(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"login":"acme","projectV2":{"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
			"items":{"pageInfo":{"hasNextPage":false,"endCursor":"C1"},"nodes":[
				{"id":"PVTI_1","isArchived":false,"status":null,"content":` + labelledIssue("I_1", "1", docsLabel+","+bugLabel, labelledPull("PR_4", "4", bugLabel)) + `},
				{"id":"PVTI_2","isArchived":false,"status":null,"content":` + labelledPull("PR_2", "2", bugLabel) + `},
				{"id":"PVTI_3","isArchived":false,"status":null,"content":` + labelledPull("PR_3", "3", "") + `}
			]}}}}}`,
		`{"data":{"r0":{"pullRequests":{"nodes":[` + labelledPull("PR_5", "5", docsLabel) + `]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	got := labelsByNumber(b.Items, b.Related)
	want := map[int][]app.Label{1: {docs, bug}, 2: {bug}, 3: nil, 4: {bug}, 5: {docs}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("labels by number = %v, want %v", got, want)
	}
}

func TestMyWorkReadsLabels(t *testing.T) {
	rt := &searches{results: map[string]string{
		"is:open archived:false assignee:@me sort:updated-desc": `{"issueCount":2,"nodes":[` +
			labelledIssue("I_1", "1", bugLabel+","+docsLabel, "") + `,` + labelledPull("PR_2", "2", docsLabel) + `]}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.MyWork(context.Background(), app.Auth{Host: "github.com", Token: "t"}, app.OpenItems)

	if err != nil {
		t.Fatal(err)
	}
	if l, want := labelsByNumber(got.Items), (map[int][]app.Label{1: {bug, docs}, 2: {docs}}); !reflect.DeepEqual(l, want) {
		t.Errorf("labels by number = %v, want %v", l, want)
	}
}

func TestRepoItemsReadsLabels(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{
		"issues":{"totalCount":1,"nodes":[` + labelledIssue("I_1", "1", bugLabel, "") + `]},
		"pullRequests":{"totalCount":1,"nodes":[` + labelledPull("PR_2", "2", docsLabel+","+bugLabel) + `]}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.RepoItems(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 100)

	if err != nil {
		t.Fatal(err)
	}
	if l, want := labelsByNumber(got.Items), (map[int][]app.Label{1: {bug}, 2: {docs, bug}}); !reflect.DeepEqual(l, want) {
		t.Errorf("labels by number = %v, want %v", l, want)
	}
}

// Conversation reads the item's Labels too, for view's header.
func TestConversationReadsLabels(t *testing.T) {
	for _, tc := range []struct {
		name, typename, labels string
		want                   []app.Label
	}{
		{"Issue", "Issue", bugLabel + "," + docsLabel, []app.Label{bug, docs}},
		{"PullRequest", "PullRequest", docsLabel, []app.Label{docs}},
		{"None", "Issue", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":{"__typename":"` + tc.typename + `","id":"X_1",
				"title":"T","url":"u","author":{"login":"bob"},"authorAssociation":"MEMBER","body":"","createdAt":"2026-01-01T10:00:00Z",
				"labels":{"nodes":[` + tc.labels + `]},"comments":{"nodes":[]},"reviews":{"nodes":[]},"reviewThreads":{"nodes":[]}}}}}`}}
			c := github.New(github.WithTransport(rt))

			got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 1)

			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Labels, tc.want) {
				t.Errorf("Labels = %v, want %v", got.Labels, tc.want)
			}
		})
	}
}

func TestItemReadsLabels(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []app.Label
	}{
		{"Issue", labelledIssue("I_1", "1", bugLabel+","+docsLabel, ""), []app.Label{bug, docs}},
		{"PullRequest", labelledPull("PR_1", "1", docsLabel), []app.Label{docs}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":` + tc.body + `}}}`}}
			c := github.New(github.WithTransport(rt))

			got, err := c.Item(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 1)

			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Labels, tc.want) {
				t.Errorf("Labels = %v, want %v", got.Labels, tc.want)
			}
		})
	}
}
