package github_test

import (
	"context"
	"io"
	"net/http"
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
