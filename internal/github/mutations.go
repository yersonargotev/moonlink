package github

import (
	"context"
	"fmt"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// CreateIssue looks up the repository and assignee node IDs in one query,
// then runs createIssue.
func (c *Client) CreateIssue(ctx context.Context, auth app.Auth, n app.NewIssue) (app.Item, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.Item{}, err
	}
	owner, name, ok := strings.Cut(n.Repo, "/")
	if !ok {
		return app.Item{}, fmt.Errorf("repository %q: want <owner>/<name>", n.Repo)
	}
	params := []string{"$owner: String!", "$name: String!"}
	fields := []string{"repository(owner: $owner, name: $name) { id }"}
	vars := map[string]any{"owner": owner, "name": name}
	for i, login := range n.Assignees {
		alias := fmt.Sprintf("u%d", i)
		params = append(params, "$"+alias+": String!")
		fields = append(fields, fmt.Sprintf("%s: user(login: $%s) { id }", alias, alias))
		vars[alias] = login
	}
	lookup := fmt.Sprintf("query(%s) { %s }", strings.Join(params, ", "), strings.Join(fields, " "))
	var ids map[string]*struct{ ID string }
	if err := gql.DoWithContext(ctx, lookup, vars, &ids); err != nil {
		return app.Item{}, err
	}
	if ids["repository"] == nil {
		return app.Item{}, fmt.Errorf("repository %s not found on %s", n.Repo, auth.Host)
	}
	assignees := []string{}
	for i, login := range n.Assignees {
		u := ids[fmt.Sprintf("u%d", i)]
		if u == nil {
			return app.Item{}, fmt.Errorf("user %s not found on %s", login, auth.Host)
		}
		assignees = append(assignees, u.ID)
	}
	var resp struct{ CreateIssue struct{ Issue boardContent } }
	err = gql.DoWithContext(ctx, createIssueMutation, map[string]any{
		"repo": ids["repository"].ID, "title": n.Title, "body": n.Body, "assignees": assignees,
	}, &resp)
	if err != nil {
		return app.Item{}, err
	}
	ct := resp.CreateIssue.Issue
	ct.Typename = "Issue"
	it, _ := toItem(&ct)
	return it, nil
}

const createIssueMutation = `mutation($repo: ID!, $title: String!, $body: String, $assignees: [ID!]) {
  createIssue(input: {repositoryId: $repo, title: $title, body: $body, assigneeIds: $assignees}) {
    issue {
      id number title url state
      repository { nameWithOwner }
      author { login }
      assignees(first: 20) { nodes { login } }
    }
  }
}`

const addToProjectMutation = `mutation($project: ID!, $content: ID!) {
  addProjectV2ItemById(input: {projectId: $project, contentId: $content}) { item { id } }
}`

// AddToProject adds content to the project. GitHub returns the existing
// item when the content is already in it.
func (c *Client) AddToProject(ctx context.Context, auth app.Auth, projectID, contentID string) (string, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return "", err
	}
	var resp struct {
		AddProjectV2ItemByID struct{ Item struct{ ID string } } `json:"addProjectV2ItemById"`
	}
	if err := gql.DoWithContext(ctx, addToProjectMutation, map[string]any{"project": projectID, "content": contentID}, &resp); err != nil {
		return "", err
	}
	return resp.AddProjectV2ItemByID.Item.ID, nil
}

const setItemStatusMutation = `mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
  updateProjectV2ItemFieldValue(input: {projectId: $project, itemId: $item, fieldId: $field, value: {singleSelectOptionId: $option}}) {
    projectV2Item { id }
  }
}`

// SetItemStatus sets a single-select field value on a project item.
func (c *Client) SetItemStatus(ctx context.Context, auth app.Auth, projectID, itemID, fieldID, optionID string) error {
	gql, err := c.graphQL(auth)
	if err != nil {
		return err
	}
	vars := map[string]any{"project": projectID, "item": itemID, "field": fieldID, "option": optionID}
	return gql.DoWithContext(ctx, setItemStatusMutation, vars, &struct{}{})
}
