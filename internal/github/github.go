// Package github is the production adapter for the app.GitHub port, built on
// go-gh's API clients. Every call builds its client from the app.Auth it is
// given (explicit host and token), never from gh's active account.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/yersonargotev/moonlink/internal/app"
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

func (c *Client) graphQL(auth app.Auth) (*graphQLClient, error) {
	gql, err := api.NewGraphQLClient(api.ClientOptions{
		Host:      auth.Host,
		AuthToken: auth.Token,
		Timeout:   30 * time.Second,
		Transport: c.transport,
	})
	if err != nil {
		return nil, err
	}
	return &graphQLClient{gql}, nil
}

// graphQLClient is go-gh's client with missing-scope failures reported as
// an app.ScopeError.
type graphQLClient struct{ raw *api.GraphQLClient }

func (g *graphQLClient) DoWithContext(ctx context.Context, query string, variables map[string]any, response any) error {
	return scopeError(g.raw.DoWithContext(ctx, query, variables, response))
}

// requiredScopes matches the scopes in GitHub's INSUFFICIENT_SCOPES message:
// "The 'id' field requires one of the following scopes: ['read:project'], but ...".
var requiredScopes = regexp.MustCompile(`requires one of the following scopes: \[([^\]]+)\]`)

// scopeError returns err as an app.ScopeError when every GraphQL error in
// it is the same missing scope (GitHub sends one per requested field), and
// err itself otherwise.
func scopeError(err error) error {
	var gqlErr *api.GraphQLError
	if !errors.As(err, &gqlErr) || len(gqlErr.Errors) == 0 {
		return err
	}
	var list string // "'read:project'", or "'a', 'b'" when either scope would do
	for i, e := range gqlErr.Errors {
		m := requiredScopes.FindStringSubmatch(e.Message)
		if e.Type != "INSUFFICIENT_SCOPES" || m == nil {
			return err
		}
		if i > 0 && m[1] != list {
			return err
		}
		list = m[1]
	}
	scopes := strings.Split(strings.ReplaceAll(list, "'", ""), ", ")
	return &app.ScopeError{Scope: strings.Join(scopes, " or "), Err: err}
}

const orgAccessQuery = `query($org: String!) { organization(login: $org) { projectsV2(first: 1) { totalCount } } }`

// OrgAccess reads the org's Projects, which SAML enforcement protects. It
// asks go-gh's client itself: doctor prints its error, and an
// app.ScopeError would send the reader of `moonlink doctor` to doctor.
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
	err = gql.raw.DoWithContext(ctx, orgAccessQuery, map[string]any{"org": org}, &resp)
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

const organizationsQuery = `query($after: String) {
  viewer {
    organizations(first: 100, after: $after) {
      pageInfo { hasNextPage endCursor }
      nodes { login }
    }
  }
}`

// Organizations reads the viewer's organizations, every page.
func (c *Client) Organizations(ctx context.Context, auth app.Auth) ([]string, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return nil, err
	}
	var out []string
	vars := map[string]any{"after": nil}
	for {
		var resp struct {
			Viewer struct {
				Organizations struct {
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
					Nodes []struct{ Login string }
				}
			}
		}
		if err := gql.DoWithContext(ctx, organizationsQuery, vars, &resp); err != nil {
			return nil, err
		}
		orgs := resp.Viewer.Organizations
		for _, n := range orgs.Nodes {
			out = append(out, n.Login)
		}
		if !orgs.PageInfo.HasNextPage {
			return out, nil
		}
		vars["after"] = orgs.PageInfo.EndCursor
	}
}

// SSHKeys reads the account's keys for use over REST: user/keys for
// authentication, user/ssh_signing_keys for signing. Only the first 100 are
// read.
func (c *Client) SSHKeys(ctx context.Context, auth app.Auth, use app.SSHKeyType) ([]app.SSHKey, error) {
	path := "user/keys?per_page=100"
	if use == app.SSHKeySigning {
		path = "user/ssh_signing_keys?per_page=100"
	}
	rest, err := api.NewRESTClient(api.ClientOptions{
		Host:      auth.Host,
		AuthToken: auth.Token,
		Timeout:   30 * time.Second,
		Transport: c.transport,
	})
	if err != nil {
		return nil, err
	}
	var resp []struct {
		Key string `json:"key"`
	}
	if err := rest.DoWithContext(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	keys := make([]app.SSHKey, len(resp))
	for i, k := range resp {
		keys[i] = app.SSHKey{Key: k.Key, Type: use}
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

// boardQuery is the query of a page of a project's items; closing is the
// selection on each pull request that closes an issue (see issueFragment).
func boardQuery(closing string) string {
	return `query($login: String!, $number: Int!, $after: String) {
  repositoryOwner(login: $login) {
    login
    ... on ProjectV2Owner {
      projectV2(number: $number) {
        id number title url closed
        status: field(name: "Status") {
          ... on ProjectV2SingleSelectField { id options { id name } }
        }
        repositories(first: 100) { nodes { nameWithOwner } }
        items(first: 100, after: $after) {
          pageInfo { hasNextPage endCursor }
          nodes {
            id type isArchived
            status: fieldValueByName(name: "Status") {
              ... on ProjectV2ItemFieldSingleSelectValue { optionId name }
            }
            content {
              __typename
              ...issue
              ...pull
            }
          }
        }
      }
    }
  }
}` + issueFragment(closing) + pullFragment
}

// issueFragment is the issue fields an Item carries, from every source:
// boards, Item, My work, and pinned repositories. closing is the selection
// on each pull request that closes the issue: pullRefFields where only the
// reference is shown (app.Item.PullRequests), or "...pull" where they are
// related pull requests too (Board with app.WithRelated), whose Labels,
// Checks, and Conflict are shown. Issues and pull requests read their
// first 100 Labels, GitHub's page limit and in practice every Label: the
// rate-limit cost counts a connection's parents, not its size, so 100 costs
// no more than 20.
func issueFragment(closing string) string {
	return `
fragment issue on Issue {
  __typename id number title url state closedAt updatedAt
  repository { nameWithOwner }
  author { login }
  assignees(first: 20) { nodes { login } }
  labels(first: 100) { nodes { name color } }
  comments { totalCount }
  linkedBranches(first: 5) { nodes { ref { name } } }
  closedByPullRequestsReferences(first: 5) { nodes { ` + closing + ` } }
  parent { number repository { nameWithOwner } }
  subIssuesSummary { total completed }
}`
}

// pullRefFields are the fields of an app.PullRef.
const pullRefFields = "number url state repository { nameWithOwner }"

// pullFragment is the pull request fields an Item carries. Of its review
// requests only those made to a user have a login; a team's has none.
const pullFragment = `
fragment pull on PullRequest {
  __typename id number title url state isDraft mergedAt closedAt updatedAt headRefName reviewDecision
  repository { nameWithOwner }
  author { login }
  assignees(first: 20) { nodes { login } }
  labels(first: 100) { nodes { name color } }
  reviewRequests(first: 20) { nodes { requestedReviewer { ... on User { login } } } }
  comments { totalCount }
  mergeable
  statusCheckRollup { state }
}`

type boardResponse struct {
	RepositoryOwner *struct {
		Login     string
		ProjectV2 *struct {
			ID     string
			Number int
			Title  string
			URL    string
			Closed bool
			Status *struct {
				ID      string
				Options []app.StatusOption
			}
			Repositories struct {
				Nodes []struct{ NameWithOwner string }
			}
			Items struct {
				PageInfo struct {
					HasNextPage bool
					EndCursor   string
				}
				Nodes []struct {
					ID         string
					IsArchived bool
					Status     *struct{ OptionID, Name string }
					Content    *boardContent
				}
			}
		}
	}
}

// boardContent is the union of the Issue and PullRequest fields queried.
type boardContent struct {
	Typename       string `json:"__typename"`
	ID             string
	Number         int
	Title          string
	URL            string
	State          string
	IsDraft        bool
	MergedAt       time.Time
	ClosedAt       time.Time
	UpdatedAt      time.Time
	HeadRefName    string
	ReviewDecision string
	pullChecks
	Repository     struct{ NameWithOwner string }
	Author         *struct{ Login string }
	Assignees      struct{ Nodes []struct{ Login string } }
	Labels         gqlLabels
	ReviewRequests struct {
		Nodes []struct{ RequestedReviewer *struct{ Login string } }
	}
	Comments       struct{ TotalCount int }
	LinkedBranches struct {
		Nodes []struct{ Ref *struct{ Name string } }
	}
	ClosedByPullRequestsReferences struct{ Nodes []boardContent }
	Parent                         *struct {
		Number     int
		Repository struct{ NameWithOwner string }
	}
	SubIssuesSummary struct{ Total, Completed int }
}

// Board pages through the project's items, then, when related, adds the
// related pull requests (see relatedPulls). Project fields repeat on every
// page; the first page's are kept.
func (c *Client) Board(ctx context.Context, auth app.Auth, owner string, number int, related app.RelatedPulls) (app.Board, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.Board{}, err
	}
	query := boardQuery(pullRefFields)
	if related {
		query = boardQuery("...pull")
	}
	var b app.Board
	var closing []app.Item // pull requests that close the project's issues
	vars := map[string]any{"login": owner, "number": number, "after": nil}
	for page := 0; ; page++ {
		var resp boardResponse
		if err := gql.DoWithContext(ctx, query, vars, &resp); err != nil {
			return app.Board{}, err
		}
		o := resp.RepositoryOwner
		if o == nil || o.ProjectV2 == nil {
			return app.Board{}, fmt.Errorf("project %s/%d not found on %s", owner, number, auth.Host)
		}
		p := o.ProjectV2
		if page == 0 {
			b.Project = app.Project{ID: p.ID, Owner: o.Login, Number: p.Number, Title: p.Title, URL: p.URL, Closed: p.Closed}
			if p.Status != nil {
				b.Status = app.StatusField{ID: p.Status.ID, Options: p.Status.Options}
			}
			for _, r := range p.Repositories.Nodes {
				b.Linked = append(b.Linked, r.NameWithOwner)
			}
			sortRepos(b.Linked)
		}
		for _, n := range p.Items.Nodes {
			if n.IsArchived || n.Content == nil {
				continue
			}
			it, ok := toItem(n.Content)
			if !ok {
				continue
			}
			it.ID = n.ID
			if n.Status != nil {
				it.Status, it.StatusOptionID = n.Status.Name, n.Status.OptionID
			}
			b.Items = append(b.Items, it)
			if !related {
				continue
			}
			for i := range n.Content.ClosedByPullRequestsReferences.Nodes {
				if pr, ok := toItem(&n.Content.ClosedByPullRequestsReferences.Nodes[i]); ok {
					closing = append(closing, pr)
				}
			}
		}
		if !p.Items.PageInfo.HasNextPage {
			break
		}
		vars["after"] = p.Items.PageInfo.EndCursor
	}
	if !related {
		return b, nil
	}
	open, err := c.openPulls(ctx, gql, b.Items)
	if err != nil {
		return app.Board{}, err
	}
	b.Related = relatedPulls(b.Items, append(closing, open...))
	return b, nil
}

// relatedPulls are the pulls that are not among items, each once: open ones
// first, then the most recently updated.
func relatedPulls(items, pulls []app.Item) []app.Item {
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.ContentID] = true
	}
	var out []app.Item
	for _, pr := range pulls {
		if !seen[pr.ContentID] {
			seen[pr.ContentID] = true
			out = append(out, pr)
		}
	}
	slices.SortStableFunc(out, func(x, y app.Item) int {
		if xo, yo := x.State == app.StateOpen, y.State == app.StateOpen; xo != yo {
			if xo {
				return -1
			}
			return 1
		}
		return y.UpdatedAt.Compare(x.UpdatedAt)
	})
	return out
}

const (
	openPullsPerRepo  = 50 // most recently updated open pull requests read per repository
	openPullsPerQuery = 20 // repositories per request
)

// openPulls reads the open pull requests of the repositories of items, the
// most recently updated openPullsPerRepo of each. A repository the token
// cannot read contributes none.
func (c *Client) openPulls(ctx context.Context, gql *graphQLClient, items []app.Item) ([]app.Item, error) {
	var repos []string
	for _, it := range items {
		if !slices.ContainsFunc(repos, func(r string) bool { return strings.EqualFold(r, it.Repo) }) {
			repos = append(repos, it.Repo)
		}
	}
	var out []app.Item
	for chunk := range slices.Chunk(repos, openPullsPerQuery) {
		var params, fields []string
		vars := map[string]any{}
		for i, repo := range chunk {
			owner, name, _ := strings.Cut(repo, "/")
			vars[fmt.Sprintf("o%d", i)], vars[fmt.Sprintf("n%d", i)] = owner, name
			params = append(params, fmt.Sprintf("$o%d: String!, $n%d: String!", i, i))
			fields = append(fields, fmt.Sprintf(
				"r%d: repository(owner: $o%d, name: $n%d) { pullRequests(states: OPEN, first: %d, orderBy: {field: UPDATED_AT, direction: DESC}) { nodes { ...pull } } }",
				i, i, i, openPullsPerRepo))
		}
		query := "query(" + strings.Join(params, ", ") + ") {\n  " + strings.Join(fields, "\n  ") + "\n}" + pullFragment
		var resp map[string]*struct {
			PullRequests struct{ Nodes []boardContent }
		}
		// A repository that is gone or unreadable is an error next to the
		// other repositories' data, which is kept.
		var gqlErr *api.GraphQLError
		if err := gql.DoWithContext(ctx, query, vars, &resp); err != nil && !errors.As(err, &gqlErr) {
			return nil, err
		}
		for i := range chunk {
			r := resp[fmt.Sprintf("r%d", i)]
			if r == nil {
				continue
			}
			for j := range r.PullRequests.Nodes {
				if pr, ok := toItem(&r.PullRequests.Nodes[j]); ok {
					out = append(out, pr)
				}
			}
		}
	}
	return out, nil
}

// gqlLabels is the first page of an issue's or pull request's labels.
type gqlLabels struct {
	Nodes []struct{ Name, Color string }
}

// labels is the Labels, in GitHub's order; nil when none.
func (l gqlLabels) labels() []app.Label {
	var out []app.Label
	for _, n := range l.Nodes {
		out = append(out, app.Label{Name: n.Name, Color: n.Color})
	}
	return out
}

// pullChecks is a pull request's mergeability and status check rollup.
type pullChecks struct {
	Mergeable         string
	StatusCheckRollup *struct{ State string }
}

// read is the Checks and Conflict of a pull request in state (GitHub's
// OPEN, MERGED, CLOSED): none unless it is open. UNKNOWN mergeability, not
// computed yet, is no Conflict.
func (p pullChecks) read(state string) (app.Checks, bool) {
	if state != "OPEN" {
		return "", false
	}
	var checks app.Checks
	if r := p.StatusCheckRollup; r != nil {
		checks = app.ChecksFromRollup(r.State)
	}
	return checks, p.Mergeable == "CONFLICTING"
}

// toItem converts issue or pull request content; anything else (draft
// issues, redacted items) reports false.
func toItem(ct *boardContent) (app.Item, bool) {
	it := app.Item{
		ContentID: ct.ID, Repo: ct.Repository.NameWithOwner, Number: ct.Number,
		Title: ct.Title, URL: ct.URL, State: app.ItemState(strings.ToLower(ct.State)),
		Comments: ct.Comments.TotalCount, ClosedAt: ct.ClosedAt, UpdatedAt: ct.UpdatedAt,
	}
	switch ct.Typename {
	case "Issue":
		it.Kind = app.KindIssue
		for _, br := range ct.LinkedBranches.Nodes {
			if br.Ref != nil {
				it.Branches = append(it.Branches, br.Ref.Name)
			}
		}
		for _, pr := range ct.ClosedByPullRequestsReferences.Nodes {
			it.PullRequests = append(it.PullRequests, app.PullRef{Repo: pr.Repository.NameWithOwner, Number: pr.Number, URL: pr.URL,
				State: app.ItemState(strings.ToLower(pr.State))})
		}
		if p := ct.Parent; p != nil {
			it.Parent = &app.IssueRef{Repo: p.Repository.NameWithOwner, Number: p.Number}
		}
		it.SubIssues = app.SubIssueProgress{Completed: ct.SubIssuesSummary.Completed, Total: ct.SubIssuesSummary.Total}
	case "PullRequest":
		it.Kind = app.KindPullRequest
		it.Draft, it.MergedAt, it.ReviewDecision = ct.IsDraft, ct.MergedAt, ct.ReviewDecision
		it.Checks, it.Conflict = ct.pullChecks.read(ct.State)
		if ct.HeadRefName != "" {
			it.Branches = []string{ct.HeadRefName}
		}
		for _, r := range ct.ReviewRequests.Nodes {
			if u := r.RequestedReviewer; u != nil && u.Login != "" {
				it.ReviewRequests = append(it.ReviewRequests, u.Login)
			}
		}
	default:
		return app.Item{}, false
	}
	if ct.Author != nil {
		it.Author = ct.Author.Login
	}
	for _, a := range ct.Assignees.Nodes {
		it.Assignees = append(it.Assignees, a.Login)
	}
	it.Labels = ct.Labels.labels()
	return it, true
}

var itemQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issueOrPullRequest(number: $number) {
      ...issue
      ...pull
    }
  }
}` + issueFragment(pullRefFields) + pullFragment

// Item reads one issue or pull request with the fields a Board item
// carries.
func (c *Client) Item(ctx context.Context, auth app.Auth, repo string, number int) (app.Item, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.Item{}, err
	}
	owner, name, _ := strings.Cut(repo, "/")
	var resp struct {
		Repository *struct{ IssueOrPullRequest *boardContent }
	}
	err = gql.DoWithContext(ctx, itemQuery, map[string]any{"owner": owner, "name": name, "number": number}, &resp)
	var gqlErr *api.GraphQLError
	notFound := errors.As(err, &gqlErr) &&
		(gqlErr.Match("NOT_FOUND", "repository") || gqlErr.Match("NOT_FOUND", "repository.issueOrPullRequest"))
	if notFound || err == nil && (resp.Repository == nil || resp.Repository.IssueOrPullRequest == nil) {
		return app.Item{}, fmt.Errorf("%s#%d not found on %s", repo, number, auth.Host)
	}
	if err != nil {
		return app.Item{}, err
	}
	it, _ := toItem(resp.Repository.IssueOrPullRequest)
	return it, nil
}

const userIDQuery = `query($login: String!) { user(login: $login) { id } }`

// assigneesMutation is the mutation that runs field, addAssigneesToAssignable
// or removeAssigneesFromAssignable, and reads the assignees afterwards.
func assigneesMutation(field string) string {
	return `mutation($assignable: ID!, $users: [ID!]!) {
  ` + field + `(input: {assignableId: $assignable, assigneeIds: $users}) {
    assignable {
      ... on Issue { assignees(first: 20) { nodes { login } } }
      ... on PullRequest { assignees(first: 20) { nodes { login } } }
    }
  }
}`
}

// AddAssignee resolves login to a user node ID, then assigns it.
func (c *Client) AddAssignee(ctx context.Context, auth app.Auth, assignableID, login string) ([]string, error) {
	return c.changeAssignees(ctx, auth, "addAssigneesToAssignable", assignableID, login)
}

// RemoveAssignee resolves login to a user node ID, then unassigns it.
func (c *Client) RemoveAssignee(ctx context.Context, auth app.Auth, assignableID, login string) ([]string, error) {
	return c.changeAssignees(ctx, auth, "removeAssigneesFromAssignable", assignableID, login)
}

// changeAssignees resolves login to a user node ID, then runs the assignees
// mutation field (assigneesMutation) on assignableID with it, and returns
// the assignees afterwards, read from that field of the response.
func (c *Client) changeAssignees(ctx context.Context, auth app.Auth, field, assignableID, login string) ([]string, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return nil, err
	}
	var user struct{ User *struct{ ID string } }
	err = gql.DoWithContext(ctx, userIDQuery, map[string]any{"login": login}, &user)
	var gqlErr *api.GraphQLError
	notFound := errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "user")
	if notFound || err == nil && user.User == nil {
		return nil, fmt.Errorf("no user %q on %s", login, auth.Host)
	}
	if err != nil {
		return nil, err
	}
	var resp map[string]struct {
		Assignable struct {
			Assignees struct{ Nodes []struct{ Login string } }
		}
	}
	vars := map[string]any{"assignable": assignableID, "users": []string{user.User.ID}}
	if err := gql.DoWithContext(ctx, assigneesMutation(field), vars, &resp); err != nil {
		return nil, err
	}
	var out []string
	for _, n := range resp[field].Assignable.Assignees.Nodes {
		out = append(out, n.Login)
	}
	return out, nil
}

const addCommentMutation = `mutation($subject: ID!, $body: String!) {
  addComment(input: {subjectId: $subject, body: $body}) { commentEdge { node { id url createdAt body } } }
}`

// AddComment posts body on the issue or pull request.
func (c *Client) AddComment(ctx context.Context, auth app.Auth, subjectID, body string) (app.Message, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.Message{}, err
	}
	var resp struct {
		AddComment struct {
			CommentEdge struct {
				Node struct {
					ID        string
					URL       string
					CreatedAt time.Time
					Body      string
				}
			}
		}
	}
	if err := gql.DoWithContext(ctx, addCommentMutation, map[string]any{"subject": subjectID, "body": body}, &resp); err != nil {
		return app.Message{}, err
	}
	n := resp.AddComment.CommentEdge.Node
	return app.Message{ID: n.ID, URL: n.URL, CreatedAt: n.CreatedAt, Body: n.Body}, nil
}

const setItemStatusMutation = `mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
  updateProjectV2ItemFieldValue(input: {projectId: $project, itemId: $item, fieldId: $field,
    value: {singleSelectOptionId: $option}}) { projectV2Item { id } }
}`

// SetItemStatus sets the item's single-select Status field.
func (c *Client) SetItemStatus(ctx context.Context, auth app.Auth, s app.StatusChange) error {
	gql, err := c.graphQL(auth)
	if err != nil {
		return err
	}
	vars := map[string]any{"project": s.ProjectID, "item": s.ItemID, "field": s.FieldID, "option": s.OptionID}
	var resp struct{ UpdateProjectV2ItemFieldValue *struct{} }
	return gql.DoWithContext(ctx, setItemStatusMutation, vars, &resp)
}
