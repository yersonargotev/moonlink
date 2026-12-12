package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/yersonargotev/moonlink/internal/app"
)

const repositoriesQuery = `query($login: String!, $after: String) {
  repositoryOwner(login: $login) {
    repositories(first: 100, after: $after, orderBy: {field: NAME, direction: ASC}) {
      pageInfo { hasNextPage endCursor }
      nodes { nameWithOwner isArchived }
    }
  }
}`

// Repositories pages through the owner's repositories. A user's
// repositories include ones they only collaborate on, so the list keeps
// those whose owner is owner.
func (c *Client) Repositories(ctx context.Context, auth app.Auth, owner string) ([]string, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return nil, err
	}
	var out []string
	vars := map[string]any{"login": owner, "after": nil}
	for {
		var resp struct {
			RepositoryOwner *struct {
				Repositories struct {
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
					Nodes []struct {
						NameWithOwner string
						IsArchived    bool
					}
				}
			}
		}
		if err := gql.DoWithContext(ctx, repositoriesQuery, vars, &resp); err != nil {
			return nil, err
		}
		o := resp.RepositoryOwner
		if o == nil {
			return nil, fmt.Errorf("no user or organization %q on %s", owner, auth.Host)
		}
		for _, n := range o.Repositories.Nodes {
			if r, _, _ := strings.Cut(n.NameWithOwner, "/"); !n.IsArchived && strings.EqualFold(r, owner) {
				out = append(out, n.NameWithOwner)
			}
		}
		if !o.Repositories.PageInfo.HasNextPage {
			sortRepos(out)
			return out, nil
		}
		vars["after"] = o.Repositories.PageInfo.EndCursor
	}
}

// sortRepos sorts "<owner>/<name>" case-insensitively.
func sortRepos(repos []string) {
	slices.SortFunc(repos, func(x, y string) int { return cmp.Compare(strings.ToLower(x), strings.ToLower(y)) })
}

const repoItemsQuery = `query($owner: String!, $name: String!, $first: Int!) {
  repository(owner: $owner, name: $name) {
    issues(states: OPEN, first: $first, orderBy: {field: UPDATED_AT, direction: DESC}) {
      totalCount
      nodes {
        __typename id number title url state closedAt updatedAt
        repository { nameWithOwner }
        author { login }
        assignees(first: 20) { nodes { login } }
        comments { totalCount }
        linkedBranches(first: 5) { nodes { ref { name } } }
        closedByPullRequestsReferences(first: 5) { nodes { ...pull } }
        parent { number repository { nameWithOwner } }
        subIssuesSummary { total completed }
      }
    }
    pullRequests(states: OPEN, first: $first, orderBy: {field: UPDATED_AT, direction: DESC}) {
      totalCount
      nodes { ...pull }
    }
  }
}` + pullFragment

// RepoItems reads the repository's most recently updated open issues and
// pull requests in one request, with the same fields as a board item.
func (c *Client) RepoItems(ctx context.Context, auth app.Auth, repo string, limit int) (app.RepoItems, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.RepoItems{}, err
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return app.RepoItems{}, fmt.Errorf("repository %q: want <owner>/<name>", repo)
	}
	type page struct {
		TotalCount int
		Nodes      []boardContent
	}
	var resp struct {
		Repository *struct{ Issues, PullRequests page }
	}
	err = gql.DoWithContext(ctx, repoItemsQuery, map[string]any{"owner": owner, "name": name, "first": limit}, &resp)
	var gqlErr *api.GraphQLError
	if errors.As(err, &gqlErr) && gqlErr.Match("NOT_FOUND", "repository") || err == nil && resp.Repository == nil {
		return app.RepoItems{}, fmt.Errorf("repository %s not found on %s", repo, auth.Host)
	}
	if err != nil {
		return app.RepoItems{}, err
	}
	r := resp.Repository
	out := app.RepoItems{OpenCounts: app.OpenCounts{Issues: r.Issues.TotalCount, PullRequests: r.PullRequests.TotalCount}}
	for _, p := range []page{r.Issues, r.PullRequests} {
		for i := range p.Nodes {
			if it, ok := toItem(&p.Nodes[i]); ok {
				out.Items = append(out.Items, it)
			}
		}
	}
	return out, nil
}

const repositoryIDQuery = `query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { id } }`

const linkRepoMutation = `mutation($project: ID!, $repo: ID!) {
  linkProjectV2ToRepository(input: {projectId: $project, repositoryId: $repo}) { repository { id } }
}`

const unlinkRepoMutation = `mutation($project: ID!, $repo: ID!) {
  unlinkProjectV2FromRepository(input: {projectId: $project, repositoryId: $repo}) { repository { id } }
}`

func (c *Client) LinkRepo(ctx context.Context, auth app.Auth, projectID, repo string) error {
	return c.repoLink(ctx, auth, linkRepoMutation, projectID, repo)
}

func (c *Client) UnlinkRepo(ctx context.Context, auth app.Auth, projectID, repo string) error {
	return c.repoLink(ctx, auth, unlinkRepoMutation, projectID, repo)
}

// repoLink looks up repo's node ID, then runs mutation on it and projectID.
func (c *Client) repoLink(ctx context.Context, auth app.Auth, mutation, projectID, repo string) error {
	gql, err := c.graphQL(auth)
	if err != nil {
		return err
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return fmt.Errorf("repository %q: want <owner>/<name>", repo)
	}
	var ids struct{ Repository *struct{ ID string } }
	if err := gql.DoWithContext(ctx, repositoryIDQuery, map[string]any{"owner": owner, "name": name}, &ids); err != nil {
		return err
	}
	if ids.Repository == nil {
		return fmt.Errorf("repository %s not found on %s", repo, auth.Host)
	}
	var resp struct{}
	return gql.DoWithContext(ctx, mutation, map[string]any{"project": projectID, "repo": ids.Repository.ID}, &resp)
}
