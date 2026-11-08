// Package github is the production adapter for the app.GitHub port, built on
// go-gh's API clients. Every call builds its client from the app.Auth it is
// given (explicit host and token), never from gh's active account.
package github

import (
	"context"
	"errors"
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
