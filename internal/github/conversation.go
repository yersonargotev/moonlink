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
      ... on PullRequest { id title url ...message comments(first: 100) { ...comments } reviews(first: 100) { ...reviews } }
    }
  }
}` + messageFragment + commentsFragment + reviewsFragment

const conversationCommentsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on Issue { comments(first: 100, after: $after) { ...comments } }
    ... on PullRequest { comments(first: 100, after: $after) { ...comments } }
  }
}` + messageFragment + commentsFragment

const conversationReviewsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on PullRequest { reviews(first: 100, after: $after) { ...reviews } }
  }
}` + messageFragment + reviewsFragment

// The fragments select what an app.Message carries, and pages of comments
// and reviews. GraphQL rejects a fragment a query does not use, so each
// query appends only those it uses.
const (
	messageFragment  = "\nfragment message on Comment { author { login } authorAssociation body createdAt lastEditedAt }"
	commentsFragment = "\nfragment comments on IssueCommentConnection { pageInfo { hasNextPage endCursor } nodes { id url ...message } }"
	reviewsFragment  = "\nfragment reviews on PullRequestReviewConnection { pageInfo { hasNextPage endCursor } nodes { id url state submittedAt ...message } }"
)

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

// gqlReview is the reviews fragment's node.
type gqlReview struct {
	gqlMessage
	State       app.ReviewState
	SubmittedAt *time.Time
}

// displayable reports whether the review is an entry: submitted, and not
// an empty "commented" review, which only carries replies to review
// threads (gh's DisplayableReviews).
func (r gqlReview) displayable() bool {
	return r.State != "PENDING" && r.SubmittedAt != nil &&
		(r.State != app.ReviewCommented || strings.TrimSpace(r.Body) != "")
}

// toEntry is the review as an entry, written when it was submitted.
func (r gqlReview) toEntry() app.Entry {
	m := r.toMessage()
	m.CreatedAt = *r.SubmittedAt
	return app.Entry{Message: m, Review: &app.Review{State: r.State}}
}

// gqlPage is one page of a connection.
type gqlPage[T any] struct {
	PageInfo struct {
		HasNextPage bool
		EndCursor   string
	}
	Nodes []T
}

// Conversation reads the item's description, all of its comments and, on a
// pull request, its reviews, each connection to its last page, and orders
// the entries by when they were written (a review: submitted).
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
				Comments gqlPage[gqlMessage]
				Reviews  gqlPage[gqlReview]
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
	comments, err := restOf(ctx, gql, conversationCommentsQuery, it.ID, "comments", it.Comments)
	if err != nil {
		return app.Conversation{}, err
	}
	for _, m := range comments {
		conv.Entries = append(conv.Entries, app.Entry{Message: m.toMessage()})
	}
	if conv.Kind == app.KindPullRequest {
		reviews, err := restOf(ctx, gql, conversationReviewsQuery, it.ID, "reviews", it.Reviews)
		if err != nil {
			return app.Conversation{}, err
		}
		for _, r := range reviews {
			if r.displayable() {
				conv.Entries = append(conv.Entries, r.toEntry())
			}
		}
	}
	slices.SortStableFunc(conv.Entries, func(x, y app.Entry) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return conv, nil
}

// restOf follows first, the first page of node id's connection field, to
// its last page with query (taking $id and $after, and selecting field on
// the node) and returns every node of every page.
func restOf[T any](ctx context.Context, gql *api.GraphQLClient, query, id, field string, first gqlPage[T]) ([]T, error) {
	out, page := first.Nodes, first
	for page.PageInfo.HasNextPage {
		var resp struct {
			Node map[string]gqlPage[T]
		}
		vars := map[string]any{"id": id, "after": page.PageInfo.EndCursor}
		if err := gql.DoWithContext(ctx, query, vars, &resp); err != nil {
			return nil, err
		}
		next, ok := resp.Node[field]
		if !ok {
			return nil, fmt.Errorf("item %s disappeared while reading its %s", id, field)
		}
		page = next
		out = append(out, page.Nodes...)
	}
	return out, nil
}
