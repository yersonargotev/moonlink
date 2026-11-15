package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// treeGitHub is boardsGitHub with acme/3 spanning two project repositories
// (one with a name too long for the sidebar, one in another owner, shown
// with it) and alice/4 spanning one, so the sidebar tree has a collapsed
// project and a project without children next to the expanded current one
// (acme/12: api with 4 items and web with 5, shown without their owner).
func treeGitHub() *fake.GitHub {
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", app.Board{
		Project: app.Project{ID: "PVT_3", Owner: "acme", Number: 3, Title: "Platform"},
		Items: []app.Item{
			{ID: "PVTI_31", Kind: app.KindIssue, Repo: "acme/platform-infrastructure-terraform-modules", Number: 1, Title: "Pin providers",
				State: app.StateOpen, Assignees: []string{"alice"}},
			{ID: "PVTI_32", Kind: app.KindIssue, Repo: "bob/tools", Number: 2, Title: "Lint config", State: app.StateOpen},
		},
	})
	gh.SetBoard("github.com", "tok-alice", app.Board{
		Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"},
		Items: []app.Item{
			{ID: "PVTI_41", Kind: app.KindIssue, Repo: "alice/notes", Number: 1, Title: "Read SICP", State: app.StateOpen},
		},
	})
	return gh
}

// startTree starts the TUI on pinnedConfig over treeGitHub and waits for the
// first refresh.
func startTree(t *testing.T) *teatest.TestModel {
	t.Helper()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(treeGitHub())))
	waitText(t, tm, "Updated 09:00")
	return tm
}

// Only the current project starts expanded; acme/3 has two project
// repositories and shows the collapsed marker; alice/4 has one and shows
// neither marker nor children.
func TestSidebarTreeShowsTheCurrentProjectsRepositoriesWithCounts(t *testing.T) {
	quitAndGolden(t, startTree(t))
}

func TestSidebarArrowKeysFoldTheTree(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"HCollapsesTheCurrentProject", "h"},
		{"LExpandsTheHighlightedProject", "jjjl"},  // acme/api, acme/web, Platform
		{"HOnARepositoryClimbsToItsProject", "jh"}, // acme/api, back to Roadmap
		{"LOnAProjectWithoutChildrenSelectsItAndFocusesTheList", "jjjjl"},
		{"LOnARepositoryNarrowsAndFocusesTheList", "jl"},
		{"LTwiceOnACollapsedProjectExpandsThenSelectsIt", "jjjll"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startTree(t)
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestSidebarArrowKeysAreTheSameAsHL(t *testing.T) {
	tm := startTree(t)
	press(tm, "jjj")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // expand Platform
	press(tm, "kkk")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyLeft}) // collapse Roadmap
	view := finalView(t, tm)
	for _, want := range []string{"› ▸ Roadmap #12", "  ▾ Platform with a tit…", "  ├── platform-infras… 1", "  └── bob/tools        1"} {
		if !strings.Contains(view, want) {
			t.Errorf("sidebar lacks %q:\n%s", want, view)
		}
	}
}

func TestEnterOnAProjectRepositoryNarrowsTheLists(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Issues", "jj\rm"},        // acme/web, whole project
		{"PRs", "jj\r2m"},          // acme/web pull requests
		{"Today", "jj\r3m"},        // acme/web items of the whole project
		{"Filter", "jj\rm/dark\r"}, // stacks with the text filter
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startTree(t)
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestEnterOnAnotherProjectsRepositorySelectsThatProjectNarrowed(t *testing.T) {
	tm := startTree(t)
	press(tm, "jjjlj\rm") // Platform › acme/platform-infrastructure-…
	view := finalView(t, tm)
	// the project's title is truncated so the narrowing stays whole
	if !strings.Contains(view, "Issues ·… › acme/platform-infrastructure-terraform-modules [all 1/1]") {
		t.Errorf("header should name acme/3 narrowed:\n%s", view)
	}
	if !strings.Contains(view, "Pin providers") || strings.Contains(view, "Lint config") {
		t.Errorf("list should hold only the narrowed repository's items:\n%s", view)
	}
}

func TestEnterOnTheProjectClearsTheNarrowing(t *testing.T) {
	tm := startTree(t)
	press(tm, "jj\r2hkk\r1m") // narrow, back to the sidebar, the project
	view := finalView(t, tm)
	if !strings.Contains(view, "Issues · acme/12 Roadmap ") || strings.Contains(view, "Roadmap ›") {
		t.Errorf("header should name the whole project:\n%s", view)
	}
	if !strings.Contains(view, "[all 4/4]") {
		t.Errorf("list should hold every issue again:\n%s", view)
	}
}

func TestEnterOnACollapsedProjectExpandsIt(t *testing.T) {
	tm := startTree(t)
	press(tm, "jjj\r")
	view := finalView(t, tm)
	if !strings.Contains(view, "› ▾ Platform") || !strings.Contains(view, "bob/tools") {
		t.Errorf("Platform should be current and expanded:\n%s", view)
	}
}

// Screen rows at 100x24: sidebar content line n is row n+2 (Projects,
// acme, Roadmap, acme/api, acme/web, ...).
func TestClickingAProjectRepositoryNarrowsLikeEnter(t *testing.T) {
	tm := startTree(t)
	press(tm, "l")  // focus the list first, so the click must move it back
	click(tm, 6, 6) // acme/web
	press(tm, "m")
	quitAndGolden(t, tm)
}

func TestSidebarFooterListsTheFoldKeys(t *testing.T) {
	for _, tc := range []struct{ name, keys, want, not string }{
		{"ExpandedProject", "", "→ list • ← collapse", "→ expand"},
		{"CollapsedProject", "jjj", "→ expand", "←"},
		{"Repository", "j", "→ list • ← up", "→ expand"},
		{"ProjectWithoutChildren", "jjjj", "→ list", "←"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startTree(t)
			press(tm, tc.keys)
			view := finalView(t, tm)
			footer := view[strings.LastIndex(view, "\n")+1:]
			if !strings.Contains(footer, tc.want) || strings.Contains(footer, tc.not) {
				t.Errorf("footer %q: want %q, not %q", footer, tc.want, tc.not)
			}
		})
	}
}

// The sidebar keeps its width with long project and repository names, in
// a terminal so narrow the sidebar shows only while focused.
func TestSidebarTreeFitsAtTheSmallestWidth(t *testing.T) {
	tm := startTree(t)
	tm.Send(tea.WindowSizeMsg{Width: 60, Height: 16})
	press(tm, "jjjl")
	view := finalView(t, tm)
	if !strings.Contains(view, "platform-infras… 1") {
		t.Errorf("sidebar lacks the long repository:\n%s", view)
	}
	for i, line := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(line); w > 60 {
			t.Errorf("line %d is %d cells wide:\n%s", i, w, view)
		}
	}
}

// In a narrow list the narrowing outlives the project's title: a long
// repository is truncated, never dropped from the heading.
func TestTheNarrowingStaysInANarrowHeading(t *testing.T) {
	tm := startTree(t)
	press(tm, "jjjlj\rm") // acme/3 › acme/platform-infrastructure-…, list focused
	tm.Send(tea.WindowSizeMsg{Width: 60, Height: 16})
	view := finalView(t, tm)
	if !strings.Contains(view, "┃ › acme/platform-infrastructure-terraform-modu… [all 1/1] ┃") {
		t.Errorf("heading should keep the narrowing:\n%s", view)
	}
}
