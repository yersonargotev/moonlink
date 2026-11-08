// Package github is the production adapter for the app.GitHub port, built on
// go-gh's API clients. Every call builds its client from the app.Auth it is
// given (explicit host and token), never from gh's active account.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// Client implements app.GitHub.
type Client struct {
	transport http.RoundTripper
}

// Option customizes a Client.
type Option func(*Client)

// WithTransport sends requests through rt instead of the network (tests).
func WithTransport(rt http.RoundTripper) Option { return func(c *Client) { c.transport = rt } }

// New returns a Client.
func New(opts ...Option) *Client {
	c := &Client{}
	for _, o := range opts {
		o(c)
	}
	return c
}

func (c *Client) graphQL(auth app.Auth) (*api.GraphQLClient, error) {
	return api.NewGraphQLClient(api.ClientOptions{
		Host:      auth.Host,
		AuthToken: auth.Token,
		Timeout:   30 * time.Second,
		Transport: c.transport,
	})
}

const orgAccessQuery = `query($org: String!) { organization(login: $org) { projectsV2(first: 1) { totalCount } } }`

// OrgAccess reads the org's Projects, which SAML enforcement protects.
func (c *Client) OrgAccess(ctx context.Context, auth app.Auth, org string) (app.OrgAccess, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return "", err
	}
	var resp struct {
		Organization *struct {
			ProjectsV2 struct{ TotalCount int }
		}
	}
	err = gql.DoWithContext(ctx, orgAccessQuery, map[string]any{"org": org}, &resp)
	var gqlErr *api.GraphQLError
	var httpErr *api.HTTPError
	switch {
	case err == nil:
		return app.OrgAccessOK, nil
	case errors.As(err, &gqlErr):
		for _, e := range gqlErr.Errors {
			if e.Type == "FORBIDDEN" && strings.Contains(e.Message, "SAML") {
				return app.OrgAccessSSORequired, nil
			}
		}
		if gqlErr.Match("NOT_FOUND", "organization") {
			return app.OrgAccessNotFound, nil
		}
	case errors.As(err, &httpErr):
		if strings.HasPrefix(httpErr.Headers.Get("X-GitHub-SSO"), "required") {
			return app.OrgAccessSSORequired, nil
		}
	}
	return "", err
}

// SSHKeys reads the account's authentication and signing keys over REST.
func (c *Client) SSHKeys(ctx context.Context, auth app.Auth) ([]app.SSHKey, error) {
	rest, err := api.NewRESTClient(api.ClientOptions{
		Host:      auth.Host,
		AuthToken: auth.Token,
		Timeout:   30 * time.Second,
		Transport: c.transport,
	})
	if err != nil {
		return nil, err
	}
	var keys []app.SSHKey
	for _, l := range []struct {
		path string
		typ  app.SSHKeyType
	}{
		{"user/keys?per_page=100", app.SSHKeyAuthentication},
		{"user/ssh_signing_keys?per_page=100", app.SSHKeySigning},
	} {
		var resp []struct {
			Key string `json:"key"`
		}
		if err := rest.DoWithContext(ctx, http.MethodGet, l.path, nil, &resp); err != nil {
			return nil, err
		}
		for _, k := range resp {
			keys = append(keys, app.SSHKey{Key: k.Key, Type: l.typ})
		}
	}
	return keys, nil
}

const projectsQuery = `query($login: String!, $after: String) {
  repositoryOwner(login: $login) {
    login
    ... on ProjectV2Owner {
      projectsV2(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { id number title url closed }
      }
    }
  }
}`

// Projects pages through the owner's Projects (v2). repositoryOwner resolves
// both organizations and users; an unknown login comes back as null.
func (c *Client) Projects(ctx context.Context, auth app.Auth, owner string) ([]app.Project, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return nil, err
	}
	var out []app.Project
	vars := map[string]any{"login": owner, "after": nil}
	for {
		var resp struct {
			RepositoryOwner *struct {
				Login      string
				ProjectsV2 struct {
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
					Nodes []struct {
						ID     string
						Number int
						Title  string
						URL    string
						Closed bool
					}
				}
			}
		}
		if err := gql.DoWithContext(ctx, projectsQuery, vars, &resp); err != nil {
			return nil, err
		}
		o := resp.RepositoryOwner
		if o == nil {
			return nil, fmt.Errorf("no user or organization %q on %s", owner, auth.Host)
		}
		for _, n := range o.ProjectsV2.Nodes {
			out = append(out, app.Project{ID: n.ID, Owner: o.Login, Number: n.Number, Title: n.Title, URL: n.URL, Closed: n.Closed})
		}
		if !o.ProjectsV2.PageInfo.HasNextPage {
			return out, nil
		}
		vars["after"] = o.ProjectsV2.PageInfo.EndCursor
	}
}
