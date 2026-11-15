package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// requireLines fails unless view contains every one of lines.
func requireLines(t *testing.T, view string, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains(view, l) {
			t.Errorf("view lacks %q:\n%s", l, view)
		}
	}
}

// Sub-issues indent two columns per level under their parent, which shows
// its fold marker and sub-issue progress; acme/web#30's parent is outside
// the project, so it is a root with a hint.
func TestTheIssuesTabNestsSubIssuesUnderTheirParent(t *testing.T) {
	tm := startSubIssues(t, pinnedSystem(t, pinnedConfig))
	press(tm, "l")
	view := finalView(t, tm)
	requireLines(t, view,
		"› #18  ▾ Login revamp 1/3",
		"  #5   ├── Rate limit login",
		"  #19  └─▾ Login form 1/1",
		"  #20    └── Validate the login form",
		"  #30    ↳ #1 Dark mode",
	)
}

// startIssueTree starts the TUI on pinnedConfig with acme/12 replaced by
// fake.SubIssueTreeBoard for alice, and waits for the startup refresh.
func startIssueTree(t *testing.T) *teatest.TestModel {
	t.Helper()
	tm, _ := startIssueTreeGH(t)
	return tm
}

// startIssueTreeGH is startIssueTree that also returns the fake GitHub.
func startIssueTreeGH(t *testing.T) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.SubIssueTreeBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm, gh
}

// An issue whose parent the mine scope hides is a root with the hint; the
// whole project nests it again.
func TestASubIssueWhoseParentIsNotMineIsARootWithAHint(t *testing.T) {
	tm := startIssueTree(t)
	press(tm, "l")
	requireLines(t, finalView(t, tm), "  #51    ↳ #50 Warn before the session")

	tm = startIssueTree(t)
	press(tm, "lm")
	requireLines(t, finalView(t, tm),
		"  #50  ▾ Session timeout 0/1",
		"  #51  └── Warn before the session times out")
}

// Narrowed to acme/api, acme/api#5's parent acme/web#18 is narrowed out,
// so #5 is a root with the hint.
func TestASubIssueWhoseParentIsNarrowedOutIsARootWithAHint(t *testing.T) {
	tm := startIssueTree(t)
	press(tm, "j\r") // the sidebar's acme/api
	requireLines(t, finalView(t, tm), "#5     ↳ #18 Rate limit login")
}

// h/← collapses the highlighted parent and l/→ expands it again; on an
// issue under a parent, h/← collapses the parent and highlights it. What
// is collapsed outlives switching tabs and a refresh.
func TestFoldKeysCollapseAndExpandParentsInTheIssuesList(t *testing.T) {
	left, right := tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyRight}
	collapsed18 := []string{"[mine 14/15]", "› #18  ▸ Login revamp 1/3", "  #30    ↳ #1 Dark mode"}
	for _, tc := range []struct {
		name      string
		keys      func(t *testing.T, tm *teatest.TestModel, gh *fake.GitHub)
		want, not []string
	}{
		{"H", func(_ *testing.T, tm *teatest.TestModel, _ *fake.GitHub) { press(tm, "lh") },
			collapsed18, []string{"Rate limit login", "#19", "#20"}},
		{"Left", func(_ *testing.T, tm *teatest.TestModel, _ *fake.GitHub) { press(tm, "l"); tm.Send(left) },
			collapsed18, []string{"#19"}},
		{"L", func(_ *testing.T, tm *teatest.TestModel, _ *fake.GitHub) { press(tm, "lhl") },
			[]string{"› #18  ▾ Login revamp 1/3", "  #20    └── Validate"}, nil},
		{"Right", func(_ *testing.T, tm *teatest.TestModel, _ *fake.GitHub) { press(tm, "lh"); tm.Send(right) },
			[]string{"› #18  ▾ Login revamp 1/3", "  #19"}, nil},
		{"HOnASubIssueCollapsesItsParent", func(_ *testing.T, tm *teatest.TestModel, _ *fake.GitHub) { press(tm, "ljjjh") },
			[]string{"  #18  ▾ Login revamp 1/3", "› #19  └─▸ Login form 1/1"}, []string{"#20"}},
		{"KeptAcrossTabsAndRefresh", func(t *testing.T, tm *teatest.TestModel, gh *fake.GitHub) {
			press(tm, "lh23")
			release := gh.HoldBoards()
			t.Cleanup(release)
			press(tm, "r")
			waitText(t, tm, "Refreshing")
			release()
			waitText(t, tm, "Updated 09:00")
			press(tm, "1")
		}, collapsed18, []string{"#19"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, gh := startIssueTreeGH(t)
			tc.keys(t, tm, gh)
			view := finalView(t, tm)
			requireLines(t, view, tc.want...)
			for _, s := range tc.not {
				if strings.Contains(view, s) {
					t.Errorf("view shows %q:\n%s", s, view)
				}
			}
		})
	}
}

// Today stays flat but hints at each sub-issue's parent; the PRs tab stays
// flat and undecorated.
func TestTodayHintsAtParentsAndPullRequestsStayFlat(t *testing.T) {
	tm := startIssueTree(t)
	press(tm, "3l")
	view := finalView(t, tm)
	requireLines(t, view, "acme/web#51  ↳ #50 Warn before the session times out", "acme/api#60  Level 1 of a")

	tm = startIssueTree(t)
	press(tm, "2l")
	requireLines(t, finalView(t, tm), "› #21  Login form")
}

// The footer names what l/→ and h/← do on the highlighted issue.
func TestTheIssuesFooterListsTheFoldKeyThatActs(t *testing.T) {
	for _, tc := range []struct{ name, keys, want, not string }{
		{"ExpandedParent", "l", "→ detail • ← collapse", "→ expand"},
		{"CollapsedParent", "lh", "→ expand • ← sidebar", "← collapse"},
		{"SubIssue", "lj", "→ detail • ← to parent", "→ expand"},
		{"Root", "ljjjj", "→ detail • ← sidebar", "collapse"},
		{"PullRequests", "2l", "→ detail • ← sidebar", "collapse"},
		{"Detail", "l\r", "← list", "→"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startIssueTree(t)
			press(tm, tc.keys)
			view := finalView(t, tm)
			footer := view[strings.LastIndex(view, "\n")+1:]
			if !strings.Contains(footer, tc.want) || strings.Contains(footer, tc.not) {
				t.Errorf("footer %q: want %q, not %q", footer, tc.want, tc.not)
			}
		})
	}
}

// The deepest sub-issue GitHub allows indents two columns per level; in a
// terminal narrower than 100 columns the indent stops at three levels, and
// no line outgrows the terminal down to the smallest layout.
func TestDeepNestingIndentsEveryLevelAndCapsItWhenNarrow(t *testing.T) {
	down := "l" + strings.Repeat("j", 13) // to acme/api#67, eight levels down
	for _, tc := range []struct {
		name          string
		width, height int
		want          []string
	}{
		{"Wide", 100, 24, []string{
			"  #63      └─▾ Level 4 of a",
			"  #64        └─▾ Level 5 of a",
			"› #67              └── Level 8 of a",
		}},
		{"Narrow", 80, 24, []string{
			"  #63      └─▾ Level 4 of a",
			"  #64      └─▾ Level 5 of a",
			"› #67      └── Level 8 of a",
		}},
		{"Smallest", 60, 16, []string{"› #67      └── Level 8 of"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startIssueTree(t)
			tm.Send(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			press(tm, down)
			view := finalView(t, tm)
			requireLines(t, view, tc.want...)
			for i, line := range strings.Split(view, "\n") {
				if w := ansi.StringWidth(line); w > tc.width {
					t.Errorf("line %d is %d cells wide:\n%s", i, w, view)
				}
			}
		})
	}
}
