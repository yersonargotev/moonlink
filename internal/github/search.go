package github

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/yersonargotev/moonlink/internal/app"
)

// myWorkSearches are the GitHub searches My work is made of, per state.
// Each finds the most recently updated 100 of its kind. A review request
// is searched with user-review-requested, which leaves out requests to the
// user's teams (review-requested would match them).
var myWorkSearches = map[app.StateFilter][]string{
	app.OpenItems: {
		"is:open archived:false assignee:@me sort:updated-desc",
		"is:open is:pr archived:false author:@me sort:updated-desc",
		"is:open is:pr archived:false user-review-requested:@me sort:updated-desc",
	},
	app.ClosedItems: {
		"is:closed is:issue archived:false assignee:@me sort:updated-desc",
		"is:closed is:pr archived:false author:@me sort:updated-desc",
		"is:closed is:pr archived:false assignee:@me sort:updated-desc",
	},
}

// issueFragment is the issue fields an Item carries, as My work and a
// pinned repository read them.
const issueFragment = `
fragment issue on Issue {
  __typename id number title url state closedAt updatedAt
  repository { nameWithOwner }
  author { login }
  assignees(first: 20) { nodes { login } }
  comments { totalCount }
  linkedBranches(first: 5) { nodes { ref { name } } }
  closedByPullRequestsReferences(first: 5) { nodes { ...pull } }
  parent { number repository { nameWithOwner } }
  subIssuesSummary { total completed }
}`

// myWorkQuery is one My work search.
const myWorkQuery = `query($q: String!) {
  search(query: $q, type: ISSUE, first: 100) { issueCount nodes { ...issue ...pull } }
}` + issueFragment + pullFragment

// MyWork runs the searches of state (both states' for app.AllItems) as
// auth's user (@me), each as its own request, all at once: GitHub answers
// one search of 100 items in seconds, and in one request runs them one
// after another. Each item is kept once, most recently updated first.
// Closed issues and closed pull requests are capped at app.MyWorkClosedCap
// each. The result is cut when a search found more than it returned or the
// cap dropped some.
func (c *Client) MyWork(ctx context.Context, auth app.Auth, state app.StateFilter) (app.MyWork, error) {
	gql, err := c.graphQL(auth)
	if err != nil {
		return app.MyWork{}, err
	}
	var searches []string
	switch state {
	case app.OpenItems, app.ClosedItems:
		searches = myWorkSearches[state]
	case app.AllItems:
		searches = append(slices.Clone(myWorkSearches[app.OpenItems]), myWorkSearches[app.ClosedItems]...)
	default:
		return app.MyWork{}, fmt.Errorf("unknown state %q", state)
	}
	type result struct {
		IssueCount int
		Nodes      []boardContent
	}
	results := make([]result, len(searches))
	errs := make([]error, len(searches))
	var wg sync.WaitGroup
	for i, q := range searches {
		wg.Go(func() {
			var resp struct{ Search result }
			errs[i] = gql.DoWithContext(ctx, myWorkQuery, map[string]any{"q": q}, &resp)
			results[i] = resp.Search
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return app.MyWork{}, err
		}
	}
	var w app.MyWork
	seen := map[string]bool{}
	for _, r := range results {
		w.Cut = w.Cut || r.IssueCount > len(r.Nodes)
		for j := range r.Nodes {
			it, ok := toItem(&r.Nodes[j])
			if ok && !seen[it.ContentID] {
				seen[it.ContentID] = true
				w.Items = append(w.Items, it)
			}
		}
	}
	slices.SortStableFunc(w.Items, func(x, y app.Item) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
	closed := map[app.ItemKind]int{}
	w.Items = slices.DeleteFunc(w.Items, func(it app.Item) bool {
		if it.State == app.StateOpen {
			return false
		}
		closed[it.Kind]++
		return closed[it.Kind] > app.MyWorkClosedCap
	})
	w.Cut = w.Cut || closed[app.KindIssue] > app.MyWorkClosedCap || closed[app.KindPullRequest] > app.MyWorkClosedCap
	return w, nil
}
