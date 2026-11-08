package github_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/github"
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

func TestSSHKeysListsAuthenticationAndSigningKeys(t *testing.T) {
	rt := &routes{bodies: map[string]string{
		"/api/v3/user/keys":             `[{"id":1,"key":"ssh-ed25519 AAAAauth","title":"laptop"}]`,
		"/api/v3/user/ssh_signing_keys": `[{"id":2,"key":"ssh-ed25519 AAAAsign","title":"laptop"}]`,
	}}
	c := github.New(github.WithTransport(rt))

	got, err := c.SSHKeys(context.Background(), app.Auth{Host: "ghe.example.com", Token: "tok-1"})

	if err != nil {
		t.Fatal(err)
	}
	want := []app.SSHKey{
		{Key: "ssh-ed25519 AAAAauth", Type: app.SSHKeyAuthentication},
		{Key: "ssh-ed25519 AAAAsign", Type: app.SSHKeySigning},
	}
	if !slices.Equal(got, want) {
		t.Errorf("SSHKeys = %v, want %v", got, want)
	}
	if len(rt.seen) != 2 {
		t.Fatalf("requests = %v, want 2", rt.seen)
	}
	for _, s := range rt.seen {
		if !strings.HasPrefix(s, "token tok-1 https://ghe.example.com/api/v3/user/") {
			t.Errorf("request %q, want it authenticated to the enterprise host", s)
		}
	}
}

// pages answers successive requests with successive bodies and records each
// request's GraphQL variables.
type pages struct {
	bodies []string
	vars   []map[string]any
}

func (p *pages) RoundTrip(req *http.Request) (*http.Response, error) {
	var in struct{ Variables map[string]any }
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		return nil, err
	}
	p.vars = append(p.vars, in.Variables)
	body := p.bodies[0]
	p.bodies = p.bodies[1:]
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

func TestProjectsReportsUnknownOwner(t *testing.T) {
	c := github.New(github.WithTransport(&replay{status: 200, body: `{"data":{"repositoryOwner":null}}`}))

	_, err := c.Projects(context.Background(), app.Auth{Host: "github.com", Token: "t"}, "nope")

	if err == nil || !strings.Contains(err.Error(), `no user or organization "nope"`) {
		t.Fatalf("err = %v, want unknown owner", err)
	}
}
