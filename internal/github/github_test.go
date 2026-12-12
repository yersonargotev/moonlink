package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/github"
)

// replay answers every request with one canned GraphQL response and records
// the Authorization header it saw.
type replay struct {
	status int
	body   string
	auth   string
	url    string
}

func (r *replay) RoundTrip(req *http.Request) (*http.Response, error) {
	r.auth = req.Header.Get("Authorization")
	r.url = req.URL.String()
	return &http.Response{
		StatusCode: r.status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(r.body)),
		Request:    req,
	}, nil
}

func TestOrgAccessClassifiesGraphQLResponses(t *testing.T) {
	cases := []struct {
		name string
		body string
		want app.OrgAccess
	}{
		{"ok", `{"data":{"organization":{"projectsV2":{"totalCount":3}}}}`, app.OrgAccessOK},
		{"saml", `{"data":{"organization":null},"errors":[{"type":"FORBIDDEN","path":["organization","projectsV2"],
			"message":"Resource protected by organization SAML enforcement. You must grant your OAuth token access to this organization."}]}`,
			app.OrgAccessSSORequired},
		{"not found", `{"data":{"organization":null},"errors":[{"type":"NOT_FOUND","path":["organization"],
			"message":"Could not resolve to an Organization with the login of 'nope'."}]}`, app.OrgAccessNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &replay{status: 200, body: tc.body}
			c := github.New(github.WithTransport(rt))

			got, err := c.OrgAccess(context.Background(), app.Auth{Host: "github.com", Token: "tok-1"}, "acme")

			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("OrgAccess = %q, want %q", got, tc.want)
			}
			if rt.auth != "token tok-1" || rt.url != "https://api.github.com/graphql" {
				t.Errorf("request went to %s with auth %q", rt.url, rt.auth)
			}
		})
	}
}

func TestOrgAccessReturnsOtherErrors(t *testing.T) {
	rt := &replay{status: 200, body: `{"errors":[{"type":"INSUFFICIENT_SCOPES","message":"needs read:project"}]}`}
	c := github.New(github.WithTransport(rt))

	_, err := c.OrgAccess(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme")

	if err == nil || !strings.Contains(err.Error(), "read:project") {
		t.Fatalf("err = %v, want the scopes error", err)
	}
}

// routes answers each request path with its canned JSON body and records
// the requests it saw.
type routes struct {
	bodies map[string]string
	seen   []string
}

func (r *routes) RoundTrip(req *http.Request) (*http.Response, error) {
	r.seen = append(r.seen, req.Header.Get("Authorization")+" "+req.URL.String())
	body, ok := r.bodies[req.URL.Path]
	status := 200
	if !ok {
		status, body = 404, `{"message":"Not Found"}`
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// Each use is listed on its own, so an account whose token cannot read its
// signing keys still lists its authentication keys.
func TestSSHKeysListsOneUseOfKeys(t *testing.T) {
	rt := &routes{bodies: map[string]string{
		"/api/v3/user/keys":             `[{"id":1,"key":"ssh-ed25519 AAAAauth","title":"laptop"}]`,
		"/api/v3/user/ssh_signing_keys": `[{"id":2,"key":"ssh-ed25519 AAAAsign","title":"laptop"}]`,
	}}
	c := github.New(github.WithTransport(rt))
	auth := app.Auth{Host: "ghe.example.com", Token: "tok-1"}

	authKeys, err := c.SSHKeys(context.Background(), auth, app.SSHKeyAuthentication)
	if err != nil {
		t.Fatal(err)
	}
	signKeys, err := c.SSHKeys(context.Background(), auth, app.SSHKeySigning)
	if err != nil {
		t.Fatal(err)
	}

	if want := []app.SSHKey{{Key: "ssh-ed25519 AAAAauth", Type: app.SSHKeyAuthentication}}; !slices.Equal(authKeys, want) {
		t.Errorf("authentication keys = %v, want %v", authKeys, want)
	}
	if want := []app.SSHKey{{Key: "ssh-ed25519 AAAAsign", Type: app.SSHKeySigning}}; !slices.Equal(signKeys, want) {
		t.Errorf("signing keys = %v, want %v", signKeys, want)
	}
	if len(rt.seen) != 2 {
		t.Fatalf("requests = %v, want one per use", rt.seen)
	}
	for _, s := range rt.seen {
		if !strings.HasPrefix(s, "token tok-1 https://ghe.example.com/api/v3/user/") {
			t.Errorf("request %q, want it authenticated to the enterprise host", s)
		}
	}
}

// pages answers successive requests with successive bodies, then with empty
// data (Board's last request, for open pull requests, when a test has none),
// and records each request's GraphQL variables.
type pages struct {
	bodies  []string
	vars    []map[string]any
	queries []string
}

func (p *pages) RoundTrip(req *http.Request) (*http.Response, error) {
	var in struct {
		Query     string
		Variables map[string]any
	}
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		return nil, err
	}
	p.vars = append(p.vars, in.Variables)
	p.queries = append(p.queries, in.Query)
	body := `{"data":{}}`
	if len(p.bodies) > 0 {
		body, p.bodies = p.bodies[0], p.bodies[1:]
	}
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func TestProjectsFollowsPagesAndKeepsOwnerLogin(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"login":"Acme","projectsV2":{"pageInfo":{"hasNextPage":true,"endCursor":"C1"},
			"nodes":[{"id":"PVT_1","number":12,"title":"Roadmap","url":"https://github.com/orgs/Acme/projects/12","closed":false}]}}}}`,
		`{"data":{"repositoryOwner":{"login":"Acme","projectsV2":{"pageInfo":{"hasNextPage":false,"endCursor":"C2"},
			"nodes":[{"id":"PVT_2","number":7,"title":"Old","url":"https://github.com/orgs/Acme/projects/7","closed":true}]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Projects(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme")

	if err != nil {
		t.Fatal(err)
	}
	want := []app.Project{
		{ID: "PVT_1", Owner: "Acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/Acme/projects/12"},
		{ID: "PVT_2", Owner: "Acme", Number: 7, Title: "Old", URL: "https://github.com/orgs/Acme/projects/7", Closed: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Projects =\n%+v\nwant\n%+v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["login"] != "acme" || rt.vars[0]["after"] != nil || rt.vars[1]["after"] != "C1" {
		t.Errorf("request variables = %v", rt.vars)
	}
}

func TestOrganizationsFollowsPages(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"viewer":{"organizations":{"pageInfo":{"hasNextPage":true,"endCursor":"C1"},"nodes":[{"login":"acme"}]}}}}`,
		`{"data":{"viewer":{"organizations":{"pageInfo":{"hasNextPage":false,"endCursor":"C2"},"nodes":[{"login":"acme-oss"}]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Organizations(context.Background(), app.Auth{Host: "github.com", Token: "t"})

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme", "acme-oss"}; !slices.Equal(got, want) {
		t.Errorf("Organizations = %v, want %v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["after"] != nil || rt.vars[1]["after"] != "C1" {
		t.Errorf("request variables = %v", rt.vars)
	}
}

func TestProjectsReportsUnknownOwner(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repositoryOwner":null}}`}))

	_, err := c.Projects(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "nope")

	if err == nil || !strings.Contains(err.Error(), `no user or organization "nope"`) {
		t.Fatalf("err = %v, want unknown owner", err)
	}
}

// Besides the project's items across pages, Board reads the related pull
// requests: those closing its issues and the open ones of its items'
// repositories, each once, without the project's own, newest first.
func TestBoardReadsStatusFieldAndIssueAndPRItemsAcrossPages(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"login":"Acme","projectV2":{
			"id":"PVT_1","number":12,"title":"Roadmap","url":"https://github.com/orgs/Acme/projects/12","closed":false,
			"status":{"id":"PVTSSF_1","name":"Status","options":[{"id":"f75ad846","name":"Todo"},{"id":"47fc9ee4","name":"In Progress"}]},
			"items":{"pageInfo":{"hasNextPage":true,"endCursor":"C1"},"nodes":[
				{"id":"PVTI_1","type":"ISSUE","isArchived":false,
				 "status":{"optionId":"47fc9ee4","name":"In Progress"},
				 "content":{"__typename":"Issue","id":"I_1","number":18,"title":"Fix login","url":"https://github.com/acme/web/issues/18",
					"state":"OPEN","closedAt":null,"updatedAt":"2026-01-04T10:00:00Z",
					"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},
					"assignees":{"nodes":[{"login":"alice"},{"login":"carol"}]},"comments":{"totalCount":3},
					"linkedBranches":{"nodes":[{"ref":{"name":"18-fix-login"}}]},
					"closedByPullRequestsReferences":{"nodes":[
						{"__typename":"PullRequest","id":"PR_1","number":21,"url":"https://github.com/acme/web/pull/21","state":"MERGED","repository":{"nameWithOwner":"acme/web"}},
						{"__typename":"PullRequest","id":"PR_25","number":25,"title":"Login cookie","url":"https://github.com/acme/web/pull/25","state":"OPEN","isDraft":false,"mergedAt":null,"closedAt":null,"updatedAt":"2026-01-03T09:00:00Z","headRefName":"b25","reviewDecision":"","repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},"assignees":{"nodes":[]},"comments":{"totalCount":0}}]}}},
				{"id":"PVTI_2","type":"DRAFT_ISSUE","isArchived":false,"status":null,"content":{"__typename":"DraftIssue","id":"DI_1","title":"Idea"}},
				{"id":"PVTI_3","type":"ISSUE","isArchived":true,"status":null,
				 "content":{"__typename":"Issue","id":"I_3","number":2,"title":"Archived","url":"u","state":"CLOSED",
					"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},"assignees":{"nodes":[]},"comments":{"totalCount":0},
					"linkedBranches":{"nodes":[]},"closedByPullRequestsReferences":{"nodes":[]}}}
			]}}}}}`,
		`{"data":{"repositoryOwner":{"login":"Acme","projectV2":{
			"id":"PVT_1","number":12,"title":"Roadmap","url":"https://github.com/orgs/Acme/projects/12","closed":false,
			"status":{"id":"PVTSSF_1","name":"Status","options":[{"id":"f75ad846","name":"Todo"},{"id":"47fc9ee4","name":"In Progress"}]},
			"items":{"pageInfo":{"hasNextPage":false,"endCursor":"C2"},"nodes":[
				{"id":"PVTI_4","type":"PULL_REQUEST","isArchived":false,"status":null,
				 "content":{"__typename":"PullRequest","id":"PR_1","number":21,"title":"Fix login redirect","url":"https://github.com/acme/web/pull/21",
					"state":"MERGED","isDraft":false,"mergedAt":"2026-01-04T12:00:00Z","closedAt":"2026-01-04T12:00:00Z","updatedAt":"2026-01-04T12:00:00Z",
					"headRefName":"18-fix-login","reviewDecision":"APPROVED",
					"repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},
					"assignees":{"nodes":[]},"comments":{"totalCount":1}}}
			]}}}}}`,
		// the open pull requests of the items' repositories; errors next to data are tolerated
		`{"data":{"r0":{"pullRequests":{"nodes":[
			{"__typename":"PullRequest","id":"PR_25","number":25,"title":"Login cookie","url":"https://github.com/acme/web/pull/25","state":"OPEN","isDraft":false,"mergedAt":null,"closedAt":null,"updatedAt":"2026-01-03T09:00:00Z","headRefName":"b25","reviewDecision":"","repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},"assignees":{"nodes":[]},"comments":{"totalCount":0}},
			{"__typename":"PullRequest","id":"PR_30","number":30,"title":"Dark mode","url":"https://github.com/acme/web/pull/30","state":"OPEN","isDraft":false,"mergedAt":null,"closedAt":null,"updatedAt":"2026-01-05T09:00:00Z","headRefName":"b30","reviewDecision":"","repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},"assignees":{"nodes":[]},"comments":{"totalCount":0}}]}}},
		  "errors":[{"type":"NOT_FOUND","path":["r1"],"message":"Could not resolve to a Repository"}]}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	want := app.Board{
		Project: app.Project{ID: "PVT_1", Owner: "Acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/Acme/projects/12"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "f75ad846", Name: "Todo"}, {ID: "47fc9ee4", Name: "In Progress"}}},
		Items: []app.Item{
			{ID: "PVTI_1", ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
				URL: "https://github.com/acme/web/issues/18", State: app.StateOpen,
				Status: "In Progress", StatusOptionID: "47fc9ee4", Author: "bob", Assignees: []string{"alice", "carol"},
				Comments: 3, Branches: []string{"18-fix-login"},
				PullRequests: []app.PullRef{{Repo: "acme/web", Number: 21, URL: "https://github.com/acme/web/pull/21", State: app.StateMerged},
					{Repo: "acme/web", Number: 25, URL: "https://github.com/acme/web/pull/25", State: app.StateOpen}},
				UpdatedAt: at("2026-01-04T10:00:00Z")},
			{ID: "PVTI_4", ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix login redirect",
				URL: "https://github.com/acme/web/pull/21", State: app.StateMerged, ReviewDecision: "APPROVED",
				Author: "alice", Comments: 1, Branches: []string{"18-fix-login"},
				ClosedAt: at("2026-01-04T12:00:00Z"), MergedAt: at("2026-01-04T12:00:00Z"), UpdatedAt: at("2026-01-04T12:00:00Z")},
		},
		Related: []app.Item{
			{ContentID: "PR_30", Kind: app.KindPullRequest, Repo: "acme/web", Number: 30, Title: "Dark mode",
				URL: "https://github.com/acme/web/pull/30", State: app.StateOpen, Author: "alice", Branches: []string{"b30"},
				UpdatedAt: at("2026-01-05T09:00:00Z")},
			{ContentID: "PR_25", Kind: app.KindPullRequest, Repo: "acme/web", Number: 25, Title: "Login cookie",
				URL: "https://github.com/acme/web/pull/25", State: app.StateOpen, Author: "alice", Branches: []string{"b25"},
				UpdatedAt: at("2026-01-03T09:00:00Z")},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Board =\n%+v\nwant\n%+v", got, want)
	}
	if len(rt.vars) != 3 || rt.vars[0]["login"] != "acme" || rt.vars[0]["number"] != float64(12) ||
		rt.vars[0]["after"] != nil || rt.vars[1]["after"] != "C1" || rt.vars[2]["o0"] != "acme" || rt.vars[2]["n0"] != "web" {
		t.Errorf("request variables = %v", rt.vars)
	}
}

// Asked for no related pull requests, Board stops after the project's own
// pages: it does not read the open pull requests of the items' repositories
// and reports no related pull request, not even one closing an issue.
func TestBoardWithoutRelatedReadsOnlyTheProject(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repositoryOwner":{"login":"acme","projectV2":{
		"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
		"items":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
			{"id":"PVTI_1","type":"ISSUE","isArchived":false,"status":null,
			 "content":{"__typename":"Issue","id":"I_1","number":18,"title":"Fix login","url":"u18","state":"OPEN",
				"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},"assignees":{"nodes":[]},"comments":{"totalCount":0},
				"linkedBranches":{"nodes":[]},
				"closedByPullRequestsReferences":{"nodes":[
					{"__typename":"PullRequest","id":"PR_25","number":25,"title":"Login cookie","url":"u25","state":"OPEN","repository":{"nameWithOwner":"acme/web"},"author":{"login":"alice"},"assignees":{"nodes":[]},"comments":{"totalCount":0}}]}}}]}}}}}`}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithoutRelated)

	if err != nil {
		t.Fatal(err)
	}
	if len(rt.vars) != 1 {
		t.Errorf("made %d requests, want only the project's page: %v", len(rt.vars), rt.vars)
	}
	if len(b.Items) != 1 || len(b.Items[0].PullRequests) != 1 || b.Items[0].PullRequests[0].Number != 25 {
		t.Errorf("Items = %+v, want acme/web#18 with its closing pull request #25", b.Items)
	}
	if len(b.Related) != 0 {
		t.Errorf("Related = %+v, want none", b.Related)
	}
}

func TestBoardReportsMissingProject(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repositoryOwner":{"login":"acme","projectV2":null}}}`}))

	_, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 99, app.WithRelated)

	if err == nil || !strings.Contains(err.Error(), "acme/99") {
		t.Fatalf("err = %v, want project not found", err)
	}
}

func TestItemReadsAnIssueByRepoAndNumber(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":{"__typename":"Issue","id":"I_1","number":18,"title":"Fix login",
		"url":"https://github.com/acme/web/issues/18","state":"OPEN","closedAt":null,"updatedAt":"2026-01-04T10:00:00Z",
		"repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},
		"assignees":{"nodes":[{"login":"alice"}]},"comments":{"totalCount":2},
		"linkedBranches":{"nodes":[]},"closedByPullRequestsReferences":{"nodes":[]}}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Item(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 18)

	if err != nil {
		t.Fatal(err)
	}
	updated, _ := time.Parse(time.RFC3339, "2026-01-04T10:00:00Z")
	want := app.Item{ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
		URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Author: "bob",
		Assignees: []string{"alice"}, Comments: 2, UpdatedAt: updated}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Item =\n%+v\nwant\n%+v", got, want)
	}
	if v := rt.vars[0]; v["owner"] != "acme" || v["name"] != "web" || v["number"] != float64(18) {
		t.Errorf("request variables = %v", v)
	}
}

func TestItemReadsAPullRequestByRepoAndNumber(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repository":{"issueOrPullRequest":{"__typename":"PullRequest","id":"PR_1","number":21,
		"title":"Fix login redirect","url":"https://github.com/acme/web/pull/21","state":"MERGED","isDraft":false,
		"mergedAt":"2026-01-05T10:00:00Z","closedAt":"2026-01-05T10:00:00Z","updatedAt":"2026-01-05T10:00:00Z",
		"headRefName":"18-fix-login","reviewDecision":"APPROVED","repository":{"nameWithOwner":"acme/web"},
		"author":{"login":"alice"},"assignees":{"nodes":[{"login":"alice"}]},
		"reviewRequests":{"nodes":[{"requestedReviewer":{"login":"carol"}}]},"comments":{"totalCount":3}}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Item(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 21)

	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	want := app.Item{ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix login redirect",
		URL: "https://github.com/acme/web/pull/21", State: app.StateMerged, Author: "alice", Assignees: []string{"alice"},
		Branches: []string{"18-fix-login"}, ReviewDecision: "APPROVED", ReviewRequests: []string{"carol"},
		Comments: 3, MergedAt: at, ClosedAt: at, UpdatedAt: at}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Item =\n%+v\nwant\n%+v", got, want)
	}
	if v := rt.vars[0]; v["owner"] != "acme" || v["name"] != "web" || v["number"] != float64(21) {
		t.Errorf("request variables = %v", v)
	}
}

func TestItemReportsMissingItem(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"Null", `{"data":{"repository":{"issueOrPullRequest":null}}}`},
		{"NoSuchNumber", `{"data":{"repository":{"issueOrPullRequest":null}},"errors":[{"type":"NOT_FOUND",
			"path":["repository","issueOrPullRequest"],"message":"Could not resolve to an issue or pull request with the number of 99."}]}`},
		{"NoSuchRepository", `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND",
			"path":["repository"],"message":"Could not resolve to a Repository with the name 'acme/web'."}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := github.New(github.WithTransport(&replay{status: 200, body: tc.body}))

			_, err := c.Item(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 99)

			if err == nil || err.Error() != "acme/web#99 not found on github.com" {
				t.Fatalf("err = %v, want item not found", err)
			}
		})
	}
}

func TestAddSubIssueSendsTheParentAndSubIssue(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"addSubIssue":{"issue":{"id":"I_1"},"subIssue":{"id":"I_9"}}}}`}}
	c := github.New(github.WithTransport(rt))

	err := c.AddSubIssue(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "I_9")

	if err != nil {
		t.Fatal(err)
	}
	if want := []map[string]any{{"parent": "I_1", "subIssue": "I_9"}}; !reflect.DeepEqual(rt.vars, want) {
		t.Errorf("variables = %v, want %v", rt.vars, want)
	}
}

func TestAddSubIssueReturnsGraphQLErrors(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200,
		body: `{"data":{"addSubIssue":null},"errors":[{"type":"UNPROCESSABLE","path":["addSubIssue"],"message":"Issue may not contain duplicate sub-issues"}]}`}))

	err := c.AddSubIssue(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "I_9")

	if err == nil || !strings.Contains(err.Error(), "duplicate sub-issues") {
		t.Fatalf("err = %v, want GitHub's message", err)
	}
}

func TestAddAssigneeResolvesTheLoginThenAssigns(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"user":{"id":"U_alice"}}}`,
		`{"data":{"addAssigneesToAssignable":{"assignable":{"assignees":{"nodes":[{"login":"bob"},{"login":"alice"}]}}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.AddAssignee(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "alice")

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bob", "alice"}; !slices.Equal(got, want) {
		t.Errorf("assignees = %v, want %v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["login"] != "alice" || rt.vars[1]["assignable"] != "I_1" ||
		!reflect.DeepEqual(rt.vars[1]["users"], []any{"U_alice"}) {
		t.Errorf("request variables = %v", rt.vars)
	}
}

func TestAddCommentPostsTheBodyAndReturnsTheCommentURL(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"addComment":{"commentEdge":{"node":{"id":"IC_1",
		"url":"https://github.com/acme/web/issues/18#issuecomment-9","createdAt":"2026-01-03T10:00:00Z","body":"On it\nsoon"}},"subject":{"id":"I_1"}}}}`}}
	c := github.New(github.WithTransport(rt))

	got, err := c.AddComment(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "On it\nsoon")

	if err != nil {
		t.Fatal(err)
	}
	want := app.Message{ID: "IC_1", URL: "https://github.com/acme/web/issues/18#issuecomment-9", CreatedAt: time.Date(2026, 1, 3, 10, 0, 0, 0, time.UTC), Body: "On it\nsoon"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("comment = %+v, want %+v", got, want)
	}
	if v := rt.vars[0]; v["subject"] != "I_1" || v["body"] != "On it\nsoon" {
		t.Errorf("request variables = %v", v)
	}
}

func TestRemoveAssigneeResolvesTheLoginThenUnassigns(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"user":{"id":"U_alice"}}}`,
		`{"data":{"removeAssigneesFromAssignable":{"assignable":{"assignees":{"nodes":[{"login":"bob"}]}}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.RemoveAssignee(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "alice")

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bob"}; !slices.Equal(got, want) {
		t.Errorf("assignees = %v, want %v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["login"] != "alice" || rt.vars[1]["assignable"] != "I_1" ||
		!reflect.DeepEqual(rt.vars[1]["users"], []any{"U_alice"}) {
		t.Errorf("request variables = %v", rt.vars)
	}
}

func TestRemoveAssigneeReportsUnknownUser(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"user":null}}`}))

	_, err := c.RemoveAssignee(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "nobody")

	if err == nil || !strings.Contains(err.Error(), `no user "nobody"`) {
		t.Fatalf("err = %v, want unknown user", err)
	}
}

func TestAddAssigneeReportsUnknownUser(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"user":null}}`}))

	_, err := c.AddAssignee(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "I_1", "nobody")

	if err == nil || !strings.Contains(err.Error(), `no user "nobody"`) {
		t.Fatalf("err = %v, want unknown user", err)
	}
}

func TestSetItemStatusSendsTheFieldValueMutation(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"updateProjectV2ItemFieldValue":{"projectV2Item":{"id":"PVTI_1"}}}}`}}
	c := github.New(github.WithTransport(rt))

	err := c.SetItemStatus(context.Background(), app.Auth{Host: "github.com", Token: "t"},
		app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_1", FieldID: "PVTSSF_1", OptionID: "o3"})

	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"project": "PVT_12", "item": "PVTI_1", "field": "PVTSSF_1", "option": "o3"}
	if len(rt.vars) != 1 || !reflect.DeepEqual(rt.vars[0], want) {
		t.Errorf("variables = %v, want %v", rt.vars, want)
	}
}

func TestSetItemStatusReturnsGraphQLErrors(t *testing.T) {
	rt := &replay{status: 200, body: `{"data":{"updateProjectV2ItemFieldValue":null},
		"errors":[{"type":"FORBIDDEN","message":"Resource not accessible by integration"}]}`}
	c := github.New(github.WithTransport(rt))

	err := c.SetItemStatus(context.Background(), app.Auth{Host: "github.com", Token: "t"},
		app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_1", FieldID: "PVTSSF_1", OptionID: "o3"})

	if err == nil || !strings.Contains(err.Error(), "Resource not accessible") {
		t.Fatalf("err = %v, want the GraphQL error", err)
	}
}

func TestCreateIssueResolvesRepositoryAndAssigneesThenCreates(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repository":{"id":"R_1"},"u0":{"id":"U_1"}}}`,
		`{"data":{"createIssue":{"issue":{"id":"I_9","number":31,"title":"Cache tokens","url":"https://github.com/acme/api/issues/31",
			"state":"OPEN","repository":{"nameWithOwner":"acme/api"},"author":{"login":"alice"},"assignees":{"nodes":[{"login":"alice"}]}}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.CreateIssue(context.Background(), app.Auth{Host: "github.com", Token: "t"},
		app.NewIssue{Repo: "acme/api", Title: "Cache tokens", Body: "b", Assignees: []string{"alice"}})

	if err != nil {
		t.Fatal(err)
	}
	want := app.Item{ContentID: "I_9", Kind: app.KindIssue, Repo: "acme/api", Number: 31, Title: "Cache tokens",
		URL: "https://github.com/acme/api/issues/31", State: app.StateOpen, Author: "alice", Assignees: []string{"alice"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CreateIssue =\n%+v\nwant\n%+v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["owner"] != "acme" || rt.vars[0]["name"] != "api" || rt.vars[0]["u0"] != "alice" {
		t.Fatalf("lookup variables = %v", rt.vars)
	}
	if v := rt.vars[1]; v["repo"] != "R_1" || v["title"] != "Cache tokens" || v["body"] != "b" ||
		!reflect.DeepEqual(v["assignees"], []any{"U_1"}) {
		t.Errorf("create variables = %v", v)
	}
}

func TestCreateIssueReportsUnknownRepository(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repository":null}}`}))

	_, err := c.CreateIssue(context.Background(), app.Auth{Host: "github.com", Token: "t"}, app.NewIssue{Repo: "acme/nope", Title: "x"})

	if err == nil || !strings.Contains(err.Error(), "acme/nope") {
		t.Fatalf("err = %v, want repository not found", err)
	}
}

func TestAddToProjectReturnsTheItemID(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"addProjectV2ItemById":{"item":{"id":"PVTI_9"}}}}`}}
	c := github.New(github.WithTransport(rt))

	id, err := c.AddToProject(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "PVT_1", "I_9")

	if err != nil || id != "PVTI_9" {
		t.Fatalf("AddToProject = %q, %v", id, err)
	}
	if want := []map[string]any{{"project": "PVT_1", "content": "I_9"}}; !reflect.DeepEqual(rt.vars, want) {
		t.Errorf("variables = %v, want %v", rt.vars, want)
	}
}

func TestBoardReadsLinkedRepositoriesSorted(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repositoryOwner":{"login":"acme","projectV2":{
		"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
		"repositories":{"nodes":[{"nameWithOwner":"acme/web"},{"nameWithOwner":"acme/API"}]},
		"items":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]}}}}}`}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme/API", "acme/web"}; !slices.Equal(b.Linked, want) {
		t.Errorf("Linked = %v, want %v", b.Linked, want)
	}
}

func TestBoardReadsParentIssueAndSubIssueProgress(t *testing.T) {
	rt := &pages{bodies: []string{`{"data":{"repositoryOwner":{"login":"acme","projectV2":{
		"id":"PVT_1","number":12,"title":"Roadmap","url":"u","closed":false,"status":null,
		"items":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
			{"id":"PVTI_1","isArchived":false,"status":null,"content":{"__typename":"Issue","id":"I_1","number":5,"title":"Child",
				"url":"u","state":"OPEN","repository":{"nameWithOwner":"acme/api"},"assignees":{"nodes":[]},"comments":{"totalCount":0},
				"parent":{"number":18,"repository":{"nameWithOwner":"acme/web"}},
				"subIssuesSummary":{"total":3,"completed":1}}},
			{"id":"PVTI_2","isArchived":false,"status":null,"content":{"__typename":"Issue","id":"I_2","number":6,"title":"Leaf",
				"url":"u","state":"OPEN","repository":{"nameWithOwner":"acme/api"},"assignees":{"nodes":[]},"comments":{"totalCount":0},
				"parent":null,"subIssuesSummary":{"total":0,"completed":0}}},
			{"id":"PVTI_3","isArchived":false,"status":null,"content":{"__typename":"PullRequest","id":"PR_1","number":7,"title":"PR",
				"url":"u","state":"OPEN","repository":{"nameWithOwner":"acme/api"},"assignees":{"nodes":[]},"comments":{"totalCount":0}}}
		]}}}}}`}}
	c := github.New(github.WithTransport(rt))

	b, err := c.Board(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme", 12, app.WithRelated)

	if err != nil {
		t.Fatal(err)
	}
	type rel struct {
		Parent    *app.IssueRef
		SubIssues app.SubIssueProgress
	}
	var got []rel
	for _, it := range b.Items {
		got = append(got, rel{it.Parent, it.SubIssues})
	}
	want := []rel{
		{&app.IssueRef{Repo: "acme/web", Number: 18}, app.SubIssueProgress{Completed: 1, Total: 3}},
		{nil, app.SubIssueProgress{}},
		{nil, app.SubIssueProgress{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parent and sub-issues = %+v, want %+v", got, want)
	}
}

func TestRepositoriesFollowsPagesAndKeepsOwnedUnarchivedRepos(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repositoryOwner":{"repositories":{"pageInfo":{"hasNextPage":true,"endCursor":"C1"},
			"nodes":[{"nameWithOwner":"alice/web","isArchived":false},{"nameWithOwner":"bob/shared","isArchived":false}]}}}}`,
		`{"data":{"repositoryOwner":{"repositories":{"pageInfo":{"hasNextPage":false,"endCursor":"C2"},
			"nodes":[{"nameWithOwner":"alice/old","isArchived":true},{"nameWithOwner":"Alice/api","isArchived":false}]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Repositories(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "alice")

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Alice/api", "alice/web"}; !slices.Equal(got, want) {
		t.Errorf("Repositories = %v, want %v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[1]["after"] != "C1" {
		t.Errorf("variables = %v, want the second page after C1", rt.vars)
	}
}

func TestRepositoriesReportsUnknownOwner(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repositoryOwner":null}}`}))

	_, err := c.Repositories(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "nope")

	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want unknown owner", err)
	}
}

func TestLinkAndUnlinkRepoResolveTheRepositoryThenMutate(t *testing.T) {
	for name, call := range map[string]func(*github.Client) error{
		"link": func(c *github.Client) error {
			return c.LinkRepo(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "PVT_1", "acme/web")
		},
		"unlink": func(c *github.Client) error {
			return c.UnlinkRepo(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "PVT_1", "acme/web")
		},
	} {
		t.Run(name, func(t *testing.T) {
			rt := &pages{bodies: []string{`{"data":{"repository":{"id":"R_1"}}}`, `{"data":{}}`}}

			if err := call(github.New(github.WithTransport(rt))); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{{"owner": "acme", "name": "web"}, {"project": "PVT_1", "repo": "R_1"}}
			if !reflect.DeepEqual(rt.vars, want) {
				t.Errorf("variables = %v, want %v", rt.vars, want)
			}
		})
	}
}

func TestLinkRepoReportsUnknownRepository(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repository":null}}`}))

	err := c.LinkRepo(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "PVT_1", "acme/nope")

	if err == nil || !strings.Contains(err.Error(), "acme/nope") {
		t.Fatalf("err = %v, want repository not found", err)
	}
}

// Conversation reads the description and every page of comments, the
// later pages through the item's node, in the order they were written.
func TestConversationReadsTheDescriptionAndEveryPageOfComments(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repository":{"issueOrPullRequest":{"__typename":"Issue","id":"I_1","title":"Fix login",
			"url":"https://github.com/acme/web/issues/18",
			"author":{"login":"bob"},"authorAssociation":"MEMBER","body":"Login **fails**.","bodyHTML":"<p dir=\"auto\">Login <strong>fails</strong>.</p>",
			"createdAt":"2026-01-01T10:00:00Z","lastEditedAt":"2026-01-01T11:00:00Z",
			"comments":{"pageInfo":{"hasNextPage":true,"endCursor":"C1"},"nodes":[
				{"id":"IC_1","url":"https://github.com/acme/web/issues/18#issuecomment-1","author":{"login":"alice"},
				 "authorAssociation":"OWNER","body":"On it","bodyHTML":"<p dir=\"auto\">On it</p>","createdAt":"2026-01-02T10:00:00Z","lastEditedAt":null}]}}}}}`,
		`{"data":{"node":{"comments":{"pageInfo":{"hasNextPage":false,"endCursor":"C2"},"nodes":[
				{"id":"IC_2","url":"https://github.com/acme/web/issues/18#issuecomment-2","author":null,
				 "authorAssociation":"NONE","body":"+1","createdAt":"2026-01-03T10:00:00Z","lastEditedAt":null}]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 18)

	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	want := app.Conversation{
		Kind: app.KindIssue, Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		Description: app.Message{ID: "I_1", Author: "bob", Association: "MEMBER", CreatedAt: at("2026-01-01T10:00:00Z"),
			Edited: true, Body: "Login **fails**.", BodyHTML: `<p dir="auto">Login <strong>fails</strong>.</p>`, URL: "https://github.com/acme/web/issues/18"},
		Entries: []app.Entry{
			{Message: app.Message{ID: "IC_1", Author: "alice", Association: "OWNER", CreatedAt: at("2026-01-02T10:00:00Z"),
				Body: "On it", BodyHTML: `<p dir="auto">On it</p>`, URL: "https://github.com/acme/web/issues/18#issuecomment-1"}},
			{Message: app.Message{ID: "IC_2", Author: "ghost", Association: "NONE", CreatedAt: at("2026-01-03T10:00:00Z"),
				Body: "+1", URL: "https://github.com/acme/web/issues/18#issuecomment-2"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Conversation =\n%+v\nwant\n%+v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[0]["owner"] != "acme" || rt.vars[0]["name"] != "web" || rt.vars[0]["number"] != float64(18) ||
		rt.vars[1]["id"] != "I_1" || rt.vars[1]["after"] != "C1" {
		t.Errorf("request variables = %v", rt.vars)
	}
	for _, q := range rt.queries {
		if !strings.Contains(q, "bodyHTML") {
			t.Errorf("query does not ask for bodyHTML, the HTML GitHub renders:\n%s", q)
		}
	}
}

// On a pull request, Conversation also reads every page of reviews,
// leaves out pending reviews and empty "commented" ones (thread replies),
// and orders reviews among the comments by when they were submitted.
func TestConversationInterleavesAPullRequestsReviewsAcrossPages(t *testing.T) {
	rt := &pages{bodies: []string{
		`{"data":{"repository":{"issueOrPullRequest":{"__typename":"PullRequest","id":"PR_1","title":"Fix login redirect",
			"url":"https://github.com/acme/web/pull/21",
			"author":{"login":"carol"},"authorAssociation":"CONTRIBUTOR","body":"Fixes #18.",
			"createdAt":"2026-01-01T10:00:00Z","lastEditedAt":null,
			"comments":{"pageInfo":{"hasNextPage":false,"endCursor":"C1"},"nodes":[
				{"id":"IC_1","url":"https://github.com/acme/web/pull/21#issuecomment-1","author":{"login":"bob"},
				 "authorAssociation":"MEMBER","body":"Looking","createdAt":"2026-01-02T10:00:00Z","lastEditedAt":null}]},
			"reviews":{"pageInfo":{"hasNextPage":true,"endCursor":"R1"},"nodes":[
				{"id":"PRR_1","url":"https://github.com/acme/web/pull/21#pullrequestreview-1","author":{"login":"alice"},
				 "authorAssociation":"OWNER","body":"Needs a test.","state":"CHANGES_REQUESTED",
				 "createdAt":"2026-01-01T12:00:00Z","submittedAt":"2026-01-03T10:00:00Z","lastEditedAt":null},
				{"id":"PRR_2","url":"https://github.com/acme/web/pull/21#pullrequestreview-2","author":{"login":"bob"},
				 "authorAssociation":"MEMBER","body":"","state":"COMMENTED",
				 "createdAt":"2026-01-03T11:00:00Z","submittedAt":"2026-01-03T11:00:00Z","lastEditedAt":null}]}}}}}`,
		`{"data":{"node":{"reviews":{"pageInfo":{"hasNextPage":false,"endCursor":"R2"},"nodes":[
				{"id":"PRR_3","url":"https://github.com/acme/web/pull/21#pullrequestreview-3","author":{"login":"dave"},
				 "authorAssociation":"MEMBER","body":"Draft notes","state":"PENDING",
				 "createdAt":"2026-01-04T09:00:00Z","submittedAt":null,"lastEditedAt":null},
				{"id":"PRR_4","url":"https://github.com/acme/web/pull/21#pullrequestreview-4","author":{"login":"alice"},
				 "authorAssociation":"OWNER","body":"","state":"APPROVED",
				 "createdAt":"2026-01-01T13:00:00Z","submittedAt":"2026-01-04T10:00:00Z","lastEditedAt":null}]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 21)

	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	want := app.Conversation{
		Kind: app.KindPullRequest, Title: "Fix login redirect", URL: "https://github.com/acme/web/pull/21",
		Description: app.Message{ID: "PR_1", Author: "carol", Association: "CONTRIBUTOR", CreatedAt: at("2026-01-01T10:00:00Z"),
			Body: "Fixes #18.", URL: "https://github.com/acme/web/pull/21"},
		Entries: []app.Entry{
			{Message: app.Message{ID: "IC_1", Author: "bob", Association: "MEMBER", CreatedAt: at("2026-01-02T10:00:00Z"),
				Body: "Looking", URL: "https://github.com/acme/web/pull/21#issuecomment-1"}},
			{Message: app.Message{ID: "PRR_1", Author: "alice", Association: "OWNER", CreatedAt: at("2026-01-03T10:00:00Z"),
				Body: "Needs a test.", URL: "https://github.com/acme/web/pull/21#pullrequestreview-1"},
				Review: &app.Review{State: app.ReviewChangesRequested}},
			{Message: app.Message{ID: "PRR_4", Author: "alice", Association: "OWNER", CreatedAt: at("2026-01-04T10:00:00Z"),
				URL: "https://github.com/acme/web/pull/21#pullrequestreview-4"},
				Review: &app.Review{State: app.ReviewApproved}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Conversation =\n%+v\nwant\n%+v", got, want)
	}
	if len(rt.vars) != 2 || rt.vars[1]["id"] != "PR_1" || rt.vars[1]["after"] != "R1" {
		t.Errorf("request variables = %v", rt.vars)
	}
}

// On a pull request, Conversation reads every page of review threads and
// of each thread's comments, and puts each thread under the review that
// opened it (its first comment's), with every reply, however late. An
// empty "commented" review that opened a thread is kept; one that only
// replied is not; a thread opened in a pending review is not shown.
func TestConversationPutsEveryReviewThreadUnderTheReviewThatOpenedIt(t *testing.T) {
	const pr = "https://github.com/acme/web/pull/21"
	comment := func(id, author, review, at, body string) string {
		return `{"id":"` + id + `","url":"` + pr + `#discussion_r` + id + `","author":{"login":"` + author + `"},
			"authorAssociation":"MEMBER","body":"` + body + `","createdAt":"` + at + `","lastEditedAt":null,
			"state":"SUBMITTED","diffHunk":"@@ -1,3 +1,3 @@\n-a\n+b","pullRequestReview":{"id":"` + review + `"}}`
	}
	review := func(id, state, body, at string) string {
		return `{"id":"` + id + `","url":"` + pr + `#pullrequestreview-` + id + `","author":{"login":"bob"},
			"authorAssociation":"MEMBER","body":"` + body + `","state":"` + state + `",
			"createdAt":"` + at + `","submittedAt":"` + at + `","lastEditedAt":null}`
	}
	rt := &pages{bodies: []string{
		`{"data":{"repository":{"issueOrPullRequest":{"__typename":"PullRequest","id":"PR_1","title":"Fix login redirect",
			"url":"` + pr + `","author":{"login":"carol"},"authorAssociation":"CONTRIBUTOR","body":"Fixes #18.",
			"createdAt":"2026-01-01T10:00:00Z","lastEditedAt":null,
			"comments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[]},
			"reviews":{"pageInfo":{"hasNextPage":false,"endCursor":"R1"},"nodes":[
				` + review("PRR_1", "CHANGES_REQUESTED", "Needs a test.", "2026-01-02T10:00:00Z") + `,
				` + review("PRR_2", "COMMENTED", "", "2026-01-03T10:00:00Z") + `,
				` + review("PRR_3", "COMMENTED", "", "2026-01-06T10:00:00Z") + `,
				{"id":"PRR_4","url":"","author":{"login":"dave"},"authorAssociation":"MEMBER","body":"","state":"PENDING",
				 "createdAt":"2026-01-07T10:00:00Z","submittedAt":null,"lastEditedAt":null}]},
			"reviewThreads":{"pageInfo":{"hasNextPage":true,"endCursor":"T1"},"nodes":[
				{"id":"PRRT_1","isResolved":false,"isOutdated":false,"path":"auth/login.go","line":12,"startLine":null,
				 "originalLine":12,"originalStartLine":null,"diffSide":"RIGHT",
				 "comments":{"pageInfo":{"hasNextPage":true,"endCursor":"TC1"},"nodes":[
					` + comment("1", "bob", "PRR_1", "2026-01-02T09:00:00Z", "Why here?") + `]}},
				{"id":"PRRT_2","isResolved":false,"isOutdated":true,"path":"auth/old.go","line":null,"startLine":null,
				 "originalLine":7,"originalStartLine":null,"diffSide":"LEFT",
				 "comments":{"pageInfo":{"hasNextPage":false,"endCursor":"x"},"nodes":[
					` + comment("2", "bob", "PRR_1", "2026-01-02T09:30:00Z", "Gone now.") + `]}}]}}}}}`,
		`{"data":{"node":{"reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":"T2"},"nodes":[
				{"id":"PRRT_3","isResolved":true,"isOutdated":false,"path":"auth/cookie.go","line":14,"startLine":10,
				 "originalLine":14,"originalStartLine":10,"diffSide":"RIGHT",
				 "comments":{"pageInfo":{"hasNextPage":false,"endCursor":"x"},"nodes":[
					` + comment("3", "bob", "PRR_2", "2026-01-03T10:00:00Z", "Rename?") + `]}},
				{"id":"PRRT_4","isResolved":false,"isOutdated":false,"path":"auth/draft.go","line":1,"startLine":null,
				 "originalLine":1,"originalStartLine":null,"diffSide":"RIGHT",
				 "comments":{"pageInfo":{"hasNextPage":false,"endCursor":"x"},"nodes":[
					` + comment("4", "dave", "PRR_4", "2026-01-07T10:00:00Z", "Draft") + `]}}]}}}}`,
		`{"data":{"node":{"comments":{"pageInfo":{"hasNextPage":false,"endCursor":"TC2"},"nodes":[
					` + comment("5", "carol", "PRR_3", "2026-01-06T10:00:00Z", "Because.") + `]}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 21)

	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	msg := func(id, author, when, body string) app.Message {
		return app.Message{ID: id, Author: author, Association: "MEMBER", CreatedAt: at(when), Body: body, URL: pr + "#discussion_r" + id}
	}
	const hunk = "@@ -1,3 +1,3 @@\n-a\n+b"
	want := []app.Entry{
		{Message: app.Message{ID: "PRR_1", Author: "bob", Association: "MEMBER", CreatedAt: at("2026-01-02T10:00:00Z"),
			Body: "Needs a test.", URL: pr + "#pullrequestreview-PRR_1"},
			Review: &app.Review{State: app.ReviewChangesRequested, ReviewThreads: []app.ReviewThread{
				{ID: "PRRT_1", Path: "auth/login.go", Line: 12, Side: "RIGHT", DiffHunk: hunk, Comments: []app.Message{
					msg("1", "bob", "2026-01-02T09:00:00Z", "Why here?"), msg("5", "carol", "2026-01-06T10:00:00Z", "Because.")}},
				{ID: "PRRT_2", Path: "auth/old.go", Line: 7, Side: "LEFT", Outdated: true, DiffHunk: hunk, Comments: []app.Message{
					msg("2", "bob", "2026-01-02T09:30:00Z", "Gone now.")}},
			}}},
		{Message: app.Message{ID: "PRR_2", Author: "bob", Association: "MEMBER", CreatedAt: at("2026-01-03T10:00:00Z"),
			URL: pr + "#pullrequestreview-PRR_2"},
			Review: &app.Review{State: app.ReviewCommented, ReviewThreads: []app.ReviewThread{
				{ID: "PRRT_3", Path: "auth/cookie.go", Line: 14, StartLine: 10, Side: "RIGHT", Resolved: true, DiffHunk: hunk,
					Comments: []app.Message{msg("3", "bob", "2026-01-03T10:00:00Z", "Rename?")}},
			}}},
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Errorf("entries =\n%+v\nwant\n%+v", got.Entries, want)
	}
	if len(rt.vars) != 3 || rt.vars[1]["id"] != "PR_1" || rt.vars[1]["after"] != "T1" ||
		rt.vars[2]["id"] != "PRRT_1" || rt.vars[2]["after"] != "TC1" {
		t.Errorf("request variables = %v", rt.vars)
	}
}

// Every message (description, comment, review, review thread comment)
// carries whether GitHub hid it and why, and its reactions by reactor
// count, those nobody gave left out, in GitHub's order. GitHub spells
// some reasons in uppercase (SPAM, LOW_QUALITY); they read as the rest do.
func TestConversationReadsHiddenStateAndReactionsOfEveryMessage(t *testing.T) {
	const pr = "https://github.com/acme/web/pull/21"
	const none = `"isMinimized":false,"minimizedReason":null,"reactionGroups":[]`
	rt := &pages{bodies: []string{
		`{"data":{"repository":{"issueOrPullRequest":{"__typename":"PullRequest","id":"PR_1","title":"Fix login redirect",
			"url":"` + pr + `","author":{"login":"carol"},"authorAssociation":"CONTRIBUTOR","body":"Fixes #18.",
			"createdAt":"2026-01-01T10:00:00Z","lastEditedAt":null,
			"reactionGroups":[{"content":"THUMBS_UP","reactors":{"totalCount":3}},{"content":"THUMBS_DOWN","reactors":{"totalCount":0}},
				{"content":"HOORAY","reactors":{"totalCount":1}}],
			"comments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
				{"id":"IC_1","url":"` + pr + `#issuecomment-1","author":{"login":"eve"},"authorAssociation":"NONE","body":"Buy now",
				 "createdAt":"2026-01-02T10:00:00Z","lastEditedAt":null,"isMinimized":true,"minimizedReason":"SPAM","reactionGroups":[]}]},
			"reviews":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
				{"id":"PRR_1","url":"` + pr + `#pullrequestreview-1","author":{"login":"bob"},"authorAssociation":"MEMBER",
				 "body":"Old news","state":"COMMENTED","createdAt":"2026-01-03T10:00:00Z","submittedAt":"2026-01-03T10:00:00Z",
				 "lastEditedAt":null,"isMinimized":true,"minimizedReason":"LOW_QUALITY",
				 "reactionGroups":[{"content":"HEART","reactors":{"totalCount":2}}]}]},
			"reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
				{"id":"PRRT_1","isResolved":false,"isOutdated":false,"path":"a.go","line":1,"startLine":null,
				 "originalLine":1,"originalStartLine":null,"diffSide":"RIGHT",
				 "comments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[
					{"id":"PRRC_1","url":"` + pr + `#discussion_r1","author":{"login":"bob"},"authorAssociation":"MEMBER",
					 "body":"Why?","createdAt":"2026-01-03T09:00:00Z","lastEditedAt":null,"state":"SUBMITTED","diffHunk":"@@",
					 "pullRequestReview":{"id":"PRR_1"},` + none + `},
					{"id":"PRRC_2","url":"` + pr + `#discussion_r2","author":{"login":"eve"},"authorAssociation":"NONE",
					 "body":"lol","createdAt":"2026-01-03T09:30:00Z","lastEditedAt":null,"state":"SUBMITTED","diffHunk":"@@",
					 "pullRequestReview":{"id":"PRR_2"},"isMinimized":true,"minimizedReason":"off-topic",
					 "reactionGroups":[{"content":"LAUGH","reactors":{"totalCount":1}},{"content":"EYES","reactors":{"totalCount":4}}]}]}}]}}}}}`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 21)

	if err != nil {
		t.Fatal(err)
	}
	if d := got.Description; d.Hidden || !reflect.DeepEqual(d.Reactions, []app.Reaction{{Content: "THUMBS_UP", Count: 3}, {Content: "HOORAY", Count: 1}}) {
		t.Errorf("description hidden %v, reactions %+v; want shown, 👍 3 🎉 1", d.Hidden, d.Reactions)
	}
	if len(got.Entries) != 2 {
		t.Fatalf("entries = %+v, want the comment and the review", got.Entries)
	}
	if e := got.Entries[0]; !e.Hidden || e.HiddenReason != "spam" || e.Reactions != nil {
		t.Errorf("comment hidden %v %q, reactions %+v; want hidden as spam, no reactions", e.Hidden, e.HiddenReason, e.Reactions)
	}
	r := got.Entries[1]
	if !r.Hidden || r.HiddenReason != "low-quality" || !reflect.DeepEqual(r.Reactions, []app.Reaction{{Content: "HEART", Count: 2}}) {
		t.Errorf("review hidden %v %q, reactions %+v; want hidden as low-quality, ❤️ 2", r.Hidden, r.HiddenReason, r.Reactions)
	}
	tc := r.Review.ReviewThreads[0].Comments
	if tc[0].Hidden || !tc[1].Hidden || tc[1].HiddenReason != "off-topic" ||
		!reflect.DeepEqual(tc[1].Reactions, []app.Reaction{{Content: "LAUGH", Count: 1}, {Content: "EYES", Count: 4}}) {
		t.Errorf("thread comments = %+v, want the reply hidden as off-topic with 😄 1 👀 4", tc)
	}
}

func TestConversationReportsMissingItem(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"Null", `{"data":{"repository":{"issueOrPullRequest":null}}}`},
		{"NoSuchNumber", `{"data":{"repository":{"issueOrPullRequest":null}},"errors":[{"type":"NOT_FOUND",
			"path":["repository","issueOrPullRequest"],"message":"Could not resolve to an issue or pull request with the number of 99."}]}`},
		{"NoSuchRepository", `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND",
			"path":["repository"],"message":"Could not resolve to a Repository with the name 'acme/web'."}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := github.New(github.WithTransport(&replay{status: 200, body: tc.body}))

			_, err := c.Conversation(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme/web", 99)

			if err == nil || err.Error() != "acme/web#99 not found on github.com" {
				t.Fatalf("err = %v, want item not found", err)
			}
		})
	}
}

// scopeErrors is GitHub's answer to the Projects query from a token without
// the project scope: one error per requested field, each with the same
// sentence.
func scopeErrors() string {
	var errs []string
	for _, field := range []string{"id", "number", "title", "url", "closed"} {
		errs = append(errs, `{"type":"INSUFFICIENT_SCOPES","locations":[{"line":7,"column":17}],"message":"Your token has not been granted the required scopes to execute this query. The '`+field+
			`' field requires one of the following scopes: ['read:project'], but your token has only been granted the: ['admin:public_key', 'gist', 'read:org', 'repo'] scopes. Please modify your token's scopes at: https://github.com/settings/tokens."}`)
	}
	return `{"data":{"repositoryOwner":null},"errors":[` + strings.Join(errs, ",") + `]}`
}

func TestAMissingScopeIsOneShortError(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: scopeErrors()}))
	auth := app.Auth{Host: "github.com", Token: "t"}

	_, projectsErr := c.Projects(context.Background(), auth, "acme")
	_, boardErr := c.Board(context.Background(), auth, "acme", 12, app.WithRelated)

	for name, err := range map[string]error{"Projects": projectsErr, "Board": boardErr} {
		var scope *app.ScopeError
		if !errors.As(err, &scope) || scope.Scope != "read:project" {
			t.Fatalf("%s: err = %v, want a ScopeError for read:project", name, err)
		}
		if want := `token lacks the read:project scope; run "moonlink doctor" for the fix`; err.Error() != want {
			t.Errorf("%s: err = %q, want %q", name, err, want)
		}
	}
}

func TestOtherGraphQLErrorsKeepTheirText(t *testing.T) {
	body := `{"data":{"repositoryOwner":null},"errors":[
		{"type":"INSUFFICIENT_SCOPES","message":"The 'id' field requires one of the following scopes: ['read:project'], but your token has only been granted the: ['repo'] scopes."},
		{"type":"FORBIDDEN","message":"Resource protected by organization SAML enforcement."}]}`
	c := github.New(github.WithTransport(&replay{status: 200, body: body}))

	_, err := c.Projects(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "acme")

	var scope *app.ScopeError
	if err == nil || errors.As(err, &scope) || !strings.Contains(err.Error(), "SAML enforcement") {
		t.Fatalf("err = %v, want GitHub's full text", err)
	}
}
