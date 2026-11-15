package tui_test

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestPRsTabListsPullRequestsAuthoredByOrAssignedToMeWithDetail(t *testing.T) {
	tm, _ := startBoards(t)
	press(tm, "\r")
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
			press(tm, "\r")
			press(tm, "2"+tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestOOpensTheHighlightedPullRequest(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "\r")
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

// startRelated starts the TUI on fake.RelatedPullsBoard, on the PRs tab
// with the list focused.
func startRelated(t *testing.T, sys *fake.System) *teatest.TestModel {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.RelatedPullsBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	press(tm, "\r2")
	return tm
}

// The PRs tab lists the related pull requests after the project's own:
// they count in the heading, follow the mine scope, and their detail says
// they are not in the project. Today and the Issues tab leave them out.
func TestThePRsTabListsRelatedPullRequests(t *testing.T) {
	t.Run("Mine", func(t *testing.T) {
		tm := startRelated(t, pinnedSystem(t, pinnedConfig))
		press(tm, "jjj") // acme/web#40, alice's, after the three project pull requests of hers
		view := finalView(t, tm)
		requireLines(t, view, "[mine 4/7]", "› #40  Fix login cookie", "acme/web#40 · open · review · not in project · 0 comments")
		if strings.Contains(view, "Audit log writer") {
			t.Errorf("bob's related pull request shows in the mine scope:\n%s", view)
		}
	})
	t.Run("All", func(t *testing.T) {
		tm := startRelated(t, pinnedSystem(t, pinnedConfig))
		press(tm, "m")
		requireLines(t, finalView(t, tm), "[all 7/7]", "#40  Fix login cookie", "#41  Audit log writer")
	})
	t.Run("NotInTodayOrIssues", func(t *testing.T) {
		tm := startRelated(t, pinnedSystem(t, pinnedConfig))
		press(tm, "m3")
		today := finalView(t, tm)
		tm = startRelated(t, pinnedSystem(t, pinnedConfig))
		press(tm, "m1")
		for _, view := range []string{today, finalView(t, tm)} {
			if strings.Contains(view, "Fix login cookie") || strings.Contains(view, "Audit log writer") {
				t.Errorf("a related pull request shows outside the PRs tab:\n%s", view)
			}
		}
	})
}

// A related pull request has no project Status: s says so instead of
// opening the picker, and the footer does not offer it. a still assigns.
func TestARelatedPullRequestHasNoStatusButCanBeAssigned(t *testing.T) {
	tm := startRelated(t, pinnedSystem(t, pinnedConfig))
	press(tm, "jjjs")
	waitText(t, tm, "acme/web#40 is not in project acme/12")
	press(tm, "a")
	waitText(t, tm, "Assigned alice to acme/web#40")
	view := finalView(t, tm)
	if strings.Contains(view, "Set status") || strings.Contains(view, "s status") {
		t.Errorf("a related pull request offers a Status:\n%s", view)
	}
	requireLines(t, view, "Assignees  alice")
}

// The cached snapshot carries the related pull requests, so the next launch
// shows them before GitHub answers.
func TestTheCachedSnapshotKeepsRelatedPullRequests(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	first := startRelated(t, sys) // its startup refresh writes the cache
	first.Type("q")
	first.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	press(tm, "2")
	requireLines(t, finalView(t, tm), "[mine 4/7]", "#40  Fix login cookie")
}
