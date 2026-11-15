package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/today"
)

// The copy menu offers at most maxLinkedPRs linked pull requests, keyed
// 1 to 9, and leaves out options without a value.
func TestCopyOptionsCapLinkedPRsAndSkipEmptyValues(t *testing.T) {
	var r today.Row
	r.Item = app.Item{Repo: "acme/web", Number: 1, URL: "not a url"}
	for i := range 11 {
		r.Item.PullRequests = append(r.Item.PullRequests, app.PullRef{Repo: "acme/web", Number: 100 + i, URL: fmt.Sprintf("https://github.com/acme/web/pull/%d", 100+i)})
	}
	var keys []string
	for _, o := range copyOptions(r) {
		keys = append(keys, o.key)
	}
	// no repo (unparseable URL) and no project URL
	if got, want := strings.Join(keys, ""), "y#123456789"; got != want {
		t.Errorf("keys %q, want %q", got, want)
	}
}
