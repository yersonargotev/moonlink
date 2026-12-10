package board_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
)

// The copy menus offer at most MaxLinkedPRs linked pull requests, keyed
// 1 to 9, and leave out targets without a value.
func TestCopyTargetsCapLinkedPRsAndSkipEmptyValues(t *testing.T) {
	it := app.Item{Repo: "acme/web", Number: 1, URL: "not a url"}
	for i := range 11 {
		it.PullRequests = append(it.PullRequests, app.PullRef{Repo: "acme/web", Number: 100 + i, URL: fmt.Sprintf("https://github.com/acme/web/pull/%d", 100+i)})
	}
	var keys []string
	for _, t := range (board.Board{}).CopyTargets(it) {
		keys = append(keys, t.Key)
	}
	// no repo (unparseable URL) and no project URL
	if got, want := strings.Join(keys, ""), "y#123456789"; got != want {
		t.Errorf("keys %q, want %q", got, want)
	}
}
