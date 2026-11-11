package github

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// The conversation is read on demand: one query for the item and the first
// page of each connection, then one query per further page through the
// item's node, so no request nears GraphQL's 10-second timeout. See
// docs/research/github-conversations.md.

const conversationQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue { id title url ...message comments(first: 100) { ...comments } }
      ... on PullRequest { id title url ...message comments(first: 100) { ...comments } }
    }
  }
}` + messageFragments

const conversationCommentsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on Issue { comments(first: 100, after: $after) { ...comments } }
    ... on PullRequest { comments(first: 100, after: $after) { ...comments } }
  }
}` + messageFragments

// messageFragments select what an app.Message carries.
const messageFragments = `
fragment message on Comment { author { login } authorAssociation body createdAt lastEditedAt }
fragment comments on IssueCommentConnection { pageInfo { hasNextPage endCursor } nodes { id url ...message } }`

// gqlMessage is the message fragment with the node's id and url.
type gqlMessage struct {
	ID                string
	URL               string
	Author            *struct{ Login string }
	AuthorAssociation string
	Body              string
	CreatedAt         time.Time
	LastEditedAt      *time.Time
}

func (g gqlMessage) toMessage() app.Message {
	author := "ghost" // what GitHub shows for a deleted account
	if g.Author != nil {
		author = g.Author.Login
	}
	return app.Message{
		ID: g.ID, Author: author, Association: app.Association(g.AuthorAssociation),
		CreatedAt: g.CreatedAt, Edited: g.LastEditedAt != nil, Body: g.Body, URL: g.URL,
	}
}

type gqlComments struct {
	PageInfo struct {
		HasNextPage bool
		EndCursor   string
	}
	Nodes []gqlMessage
}

// Conversation reads the item's description and all of its comments, each
// connection to its last page, and orders the entries by creation time.
func (c *Client) Conversation(ctx context.Context, auth app.Auth, repo string, number int) (app.Conversation, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.Conversation{}, err
	}
	owner, name, _ := strings.Cut(repo, "/")
	var resp struct {
		Repository *struct {
			IssueOrPullRequest *struct {
				Typename string `json:"__typename"`
				Title    string
				gqlMessage
				Comments gqlComments
			}
		}
	}
	err = gql.DoWithContext(ctx, conversationQuery, map[string]any{"owner": owner, "name": name, "number": number}, &resp)
	var gqlErr *api.GraphQLError
	notFound := errors.As(err, &gqlErr) &&
		(gqlErr.Match("NOT_FOUND", "repository") || gqlErr.Match("NOT_FOUND", "repository.issueOrPullRequest"))
	if notFound || err == nil && (resp.Repository == nil || resp.Repository.IssueOrPullRequest == nil) {
		return app.Conversation{}, fmt.Errorf("%s#%d not found on %s", repo, number, auth.Host)
	}
	if err != nil {
		return app.Conversation{}, err
	}
	it := resp.Repository.IssueOrPullRequest
	conv := app.Conversation{Kind: app.KindIssue, Title: it.Title, URL: it.URL, Description: it.toMessage()}
	if it.Typename == "PullRequest" {
		conv.Kind = app.KindPullRequest
	}
	comments, err := c.restOfComments(ctx, gql, it.ID, it.Comments)
	if err != nil {
		return app.Conversation{}, err
	}
	for _, m := range comments {
		conv.Entries = append(conv.Entries, app.Entry{Message: m.toMessage()})
	}
	slices.SortStableFunc(conv.Entries, func(x, y app.Entry) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return conv, nil
}

// restOfComments follows first, the first page of item id's comments, to
// its last page and returns every comment.
func (c *Client) restOfComments(ctx context.Context, gql *api.GraphQLClient, id string, first gqlComments) ([]gqlMessage, error) {
	out, page := first.Nodes, first
	for page.PageInfo.HasNextPage {
		var resp struct {
			Node *struct{ Comments gqlComments }
		}
		vars := map[string]any{"id": id, "after": page.PageInfo.EndCursor}
		if err := gql.DoWithContext(ctx, conversationCommentsQuery, vars, &resp); err != nil {
			return nil, err
		}
		if resp.Node == nil {
			return nil, fmt.Errorf("item %s disappeared while reading its comments", id)
		}
		page = resp.Node.Comments
		out = append(out, page.Nodes...)
	}
	return out, nil
}
