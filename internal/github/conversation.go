package github

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/yersonargotev/moonlink/internal/app"
)

// The conversation is read on demand: one query for the item and the first
// page of each connection, then one query per further page through the
// item's node, so no request nears GraphQL's 10-second timeout. See
// docs/research/github-conversations.md.

const conversationQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue { id title url state labels(first: 20) { nodes { name color } } ...message comments(first: 100) { ...comments } }
      ... on PullRequest {
        id title url state isDraft mergeable statusCheckRollup { state } labels(first: 20) { nodes { name color } } ...message comments(first: 100) { ...comments } reviews(first: 100) { ...reviews }
        reviewThreads(first: 100) { ...reviewThreads }
      }
    }
  }
}` + messageFragment + commentsFragment + reviewsFragment + reviewThreadsFragment + reviewThreadCommentsFragment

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

const conversationReviewThreadsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on PullRequest { reviewThreads(first: 100, after: $after) { ...reviewThreads } }
  }
}` + messageFragment + reviewThreadsFragment + reviewThreadCommentsFragment

const conversationReviewThreadCommentsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on PullRequestReviewThread { comments(first: 100, after: $after) { ...reviewThreadComments } }
  }
}` + messageFragment + reviewThreadCommentsFragment

// The fragments select what an app.Message carries, and pages of comments,
// reviews, review threads, and a review thread's comments. GraphQL rejects a
// fragment a query does not use, so each query appends only those it uses.
const (
	messageFragment = "\nfragment message on Comment { author { login } authorAssociation body bodyHTML createdAt lastEditedAt" +
		" ... on Minimizable { isMinimized minimizedReason } ... on Reactable { reactionGroups { content reactors { totalCount } } } }"
	commentsFragment             = "\nfragment comments on IssueCommentConnection { pageInfo { hasNextPage endCursor } nodes { id url ...message } }"
	reviewsFragment              = "\nfragment reviews on PullRequestReviewConnection { pageInfo { hasNextPage endCursor } nodes { id url state submittedAt ...message } }"
	reviewThreadsFragment        = "\nfragment reviewThreads on PullRequestReviewThreadConnection { pageInfo { hasNextPage endCursor } nodes { id isResolved isOutdated path line startLine originalLine originalStartLine diffSide comments(first: 100) { ...reviewThreadComments } } }"
	reviewThreadCommentsFragment = "\nfragment reviewThreadComments on PullRequestReviewCommentConnection { pageInfo { hasNextPage endCursor } nodes { id url state diffHunk pullRequestReview { id } ...message } }"
)

// gqlMessage is the message fragment with the node's id and url.
type gqlMessage struct {
	ID                string
	URL               string
	Author            *struct{ Login string }
	AuthorAssociation string
	Body              string
	BodyHTML          string
	CreatedAt         time.Time
	LastEditedAt      *time.Time
	IsMinimized       bool
	MinimizedReason   string
	ReactionGroups    []struct {
		Content  app.ReactionContent
		Reactors struct{ TotalCount int }
	}
}

func (g gqlMessage) toMessage() app.Message {
	author := "ghost" // what GitHub shows for a deleted account
	if g.Author != nil {
		author = g.Author.Login
	}
	m := app.Message{
		ID: g.ID, Author: author, Association: app.Association(g.AuthorAssociation),
		CreatedAt: g.CreatedAt, Edited: g.LastEditedAt != nil, Body: g.Body, BodyHTML: g.BodyHTML, URL: g.URL,
		// GitHub spells most reasons "off-topic", some "SPAM" or "LOW_QUALITY".
		Hidden: g.IsMinimized, HiddenReason: strings.ReplaceAll(strings.ToLower(g.MinimizedReason), "_", "-"),
	}
	for _, r := range g.ReactionGroups {
		if r.Reactors.TotalCount > 0 {
			m.Reactions = append(m.Reactions, app.Reaction{Content: r.Content, Count: r.Reactors.TotalCount})
		}
	}
	return m
}

// gqlReview is the reviews fragment's node.
type gqlReview struct {
	gqlMessage
	State       app.ReviewState
	SubmittedAt *time.Time
}

// displayable reports whether the review is an entry, given the review
// threads it opened: submitted, and not an empty "commented" review that
// opened none, which only carries replies to other review threads
// (gh's DisplayableReviews, which shows no review threads, drops every
// empty one).
func (r gqlReview) displayable(reviewThreads []app.ReviewThread) bool {
	return r.State != app.ReviewPending && r.SubmittedAt != nil &&
		(r.State != app.ReviewCommented || strings.TrimSpace(r.Body) != "" || len(reviewThreads) > 0)
}

// toEntry is the review as an entry, written when it was submitted, with
// the review threads it opened.
func (r gqlReview) toEntry(reviewThreads []app.ReviewThread) app.Entry {
	m := r.toMessage()
	m.CreatedAt = *r.SubmittedAt
	return app.Entry{Message: m, Review: &app.Review{State: r.State, ReviewThreads: reviewThreads}}
}

// gqlReviewThread is the threads fragment's node.
type gqlReviewThread struct {
	ID                              string
	IsResolved, IsOutdated          bool
	Path                            string
	Line, StartLine                 *int
	OriginalLine, OriginalStartLine *int
	DiffSide                        string
	Comments                        gqlPage[gqlReviewThreadComment]
}

// gqlReviewThreadComment is the threadComments fragment's node.
type gqlReviewThreadComment struct {
	gqlMessage
	State             app.ReviewState // ReviewPending while its review is unsubmitted (PullRequestReviewCommentState spells it the same)
	DiffHunk          string
	PullRequestReview *struct{ ID string }
}

// toReviewThread is the review thread with comments, all of its comments;
// an outdated one points where the code was (its original lines). Its diff
// hunk is its first comment's.
func (t gqlReviewThread) toReviewThread(comments []gqlReviewThreadComment) app.ReviewThread {
	line, start := t.Line, t.StartLine
	if line == nil {
		line, start = t.OriginalLine, t.OriginalStartLine
	}
	out := app.ReviewThread{ID: t.ID, Path: t.Path, Side: t.DiffSide, Resolved: t.IsResolved, Outdated: t.IsOutdated}
	if line != nil {
		out.Line = *line
	}
	if start != nil {
		out.StartLine = *start
	}
	for _, c := range comments {
		if c.State != app.ReviewPending {
			out.Comments = append(out.Comments, c.toMessage())
		}
	}
	if len(comments) > 0 {
		out.DiffHunk = comments[0].DiffHunk
	}
	return out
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
				State    string
				IsDraft  bool
				Labels   struct{ Nodes []app.Label }
				pullChecks
				gqlMessage
				Comments      gqlPage[gqlMessage]
				Reviews       gqlPage[gqlReview]
				ReviewThreads gqlPage[gqlReviewThread]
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
	conv := app.Conversation{Kind: app.KindIssue, Title: it.Title, URL: it.URL, State: app.ItemState(strings.ToLower(it.State)),
		Description: it.toMessage()}
	if len(it.Labels.Nodes) > 0 {
		conv.Labels = it.Labels.Nodes
	}
	if it.Typename == "PullRequest" {
		conv.Kind = app.KindPullRequest
		conv.Draft = it.IsDraft
		conv.Checks, conv.Conflict = it.pullChecks.read(it.State)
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
		opened, err := reviewThreads(ctx, gql, it.ID, it.ReviewThreads)
		if err != nil {
			return app.Conversation{}, err
		}
		for _, r := range reviews {
			if r.displayable(opened[r.ID]) {
				conv.Entries = append(conv.Entries, r.toEntry(opened[r.ID]))
			}
		}
	}
	slices.SortStableFunc(conv.Entries, func(x, y app.Entry) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return conv, nil
}

// reviewThreads reads every page of pull request id's review threads, from
// first, and every page of each one's comments, and groups them
// by the review that opened them (their first comment's), each review's in
// the order they were opened. A review thread whose first comment is in a pending
// review is in no submitted review, so in no entry.
func reviewThreads(ctx context.Context, gql *graphQLClient, id string, first gqlPage[gqlReviewThread]) (map[string][]app.ReviewThread, error) {
	all, err := restOf(ctx, gql, conversationReviewThreadsQuery, id, "reviewThreads", first)
	if err != nil {
		return nil, err
	}
	opened := map[string][]app.ReviewThread{}
	for _, t := range all {
		comments, err := restOf(ctx, gql, conversationReviewThreadCommentsQuery, t.ID, "comments", t.Comments)
		if err != nil {
			return nil, err
		}
		if len(comments) == 0 || comments[0].PullRequestReview == nil || comments[0].State == app.ReviewPending {
			continue
		}
		review := comments[0].PullRequestReview.ID
		opened[review] = append(opened[review], t.toReviewThread(comments))
	}
	for _, ts := range opened {
		slices.SortStableFunc(ts, func(x, y app.ReviewThread) int { return x.Comments[0].CreatedAt.Compare(y.Comments[0].CreatedAt) })
	}
	return opened, nil
}

// restOf follows first, the first page of node id's connection field, to
// its last page with query (taking $id and $after, and selecting field on
// the node) and returns every node of every page.
func restOf[T any](ctx context.Context, gql *graphQLClient, query, id, field string, first gqlPage[T]) ([]T, error) {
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
