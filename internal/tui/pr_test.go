package tui_test

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"
)

func TestPRsTabListsPullRequestsAuthoredByOrAssignedToMeWithDetail(t *testing.T) {
	tm, _ := startBoards(t)
	press(tm, "\r")
	waitLoaded(t, tm)
	press(tm, "2")
	quitAndGolden(t, tm)
}

// The PRs tab has the Issues tab's keymap: m toggles the scope, / filters,
// j/k move the highlight, and the detail pane follows it.
func TestPRsTabKeymapMatchesIssues(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"All", "m"},
		{"FilterAccepted", "m/auth\r"},
		{"FilterEsc", "m/auth\x1b"},
		{"DownToMerged", "jj"},
		{"DownStopsAtLast", "mjjjjjj"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startBoards(t)
			press(tm, "\r\t")
			waitLoaded(t, tm)
			press(tm, "2"+tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestOOpensTheHighlightedPullRequest(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "2jo")
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte("Opened")) },
		teatest.WithDuration(2*time.Second))

	if got, want := sys.Opened(), []string{"https://github.com/acme/web/pull/22"}; !slices.Equal(got, want) {
		t.Errorf("opened %v, want %v", got, want)
	}
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// Each pull request state is rendered with its own style, so merged, open,
// draft, and closed rows are told apart at a glance.
func TestPRStatesHaveDistinctStyles(t *testing.T) {
	tm, _ := startBoards(t)
	press(tm, "\r")
	waitLoaded(t, tm)
	press(tm, "2m") // the highlighted first row is open; #23 below it is open too
	tm.Type("q")
	view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content

	styleOf := map[string]string{}
	label := regexp.MustCompile(`(\x1b\[[0-9;:]*m)(open|draft|merged|closed)\b`)
	for _, line := range strings.Split(view, "\n") {
		if !strings.Contains(line, "acme/") { // list rows, not the help bar
			continue
		}
		for _, m := range label.FindAllStringSubmatch(line, -1) {
			styleOf[m[2]] = m[1]
		}
	}
	states := []string{"open", "draft", "merged", "closed"}
	for i, a := range states {
		if styleOf[a] == "" {
			t.Fatalf("%s is not styled; styled labels %q", a, styleOf)
		}
		for _, b := range states[i+1:] {
			if styleOf[a] == styleOf[b] {
				t.Errorf("%s and %s share the style %q", a, b, styleOf[a])
			}
		}
	}
}
