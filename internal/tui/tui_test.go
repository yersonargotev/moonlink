package tui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/cli"
	"github.com/moonlink-cli/moonlink/internal/fake"
	"github.com/moonlink-cli/moonlink/internal/tui"
)

func start(t *testing.T) *teatest.TestModel {
	t.Helper()
	return startApp(t, fake.NewApp(t))
}

// pinnedConfig pins two acme projects and one user-owned project, with the
// owners interleaved so grouping is observable.
const pinnedConfig = `profiles:
  - name: work
    user: alice
    organizations: [acme]
pinned:
  - owner: acme
    number: 12
    title: Roadmap
  - owner: alice
    number: 4
    title: Reading list
  - owner: acme
    number: 3
    title: Platform with a title too long for the sidebar
`

func startPinned(t *testing.T) *teatest.TestModel {
	t.Helper()
	tm, _ := startBoards(t)
	return tm
}

// startBoards starts the TUI with pinnedConfig, alice's gh token, and
// boards for acme/12 (roadmapBoard) and acme/3 (no items). It returns the
// fake System so tests can assert on the browser opener.
// It waits for the startup refresh to finish.
func startBoards(t *testing.T) (*teatest.TestModel, *fake.System) {
	t.Helper()
	tm, sys, _ := startBoardsGH(t)
	return tm, sys
}

// startBoardsGH is startBoards that also returns the fake GitHub, to assert
// on mutations.
func startBoardsGH(t *testing.T) (*teatest.TestModel, *fake.System, *fake.GitHub) {
	t.Helper()
	sys := pinnedSystem(t, pinnedConfig)
	gh := boardsGitHub()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm, sys, gh
}

// pinnedSystem is a fake System with config and alice's gh token.
func pinnedSystem(t *testing.T, config string) *fake.System {
	t.Helper()
	sys := fake.NewSystem(t.TempDir())
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", config)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	return sys
}

// boardsGitHub serves every project in pinnedConfig to alice: acme/12
// (roadmapBoard), and acme/3 and alice/4 with no items.
func boardsGitHub() *fake.GitHub {
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-alice", roadmapBoard())
	gh.SetBoard("github.com", "tok-alice", app.Board{Project: app.Project{ID: "PVT_3", Owner: "acme", Number: 3, Title: "Platform"}})
	gh.SetBoard("github.com", "tok-alice", app.Board{Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"}})
	return gh
}

// waitText waits until text appears in the output.
func waitText(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(text)) },
		teatest.WithDuration(2*time.Second))
}

// roadmapBoard is acme/12 for user alice: two issues assigned to her (one
// closed), two that are not, and pull requests the Issues tab leaves out:
// three of hers (open and assigned, a draft she authored, merged and
// assigned) and two that are not (closed, open with changes requested).
func roadmapBoard() app.Board {
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}},
		Items: []app.Item{
			{ID: "PVTI_1", ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
				URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Status: "In Progress",
				Author: "bob", Assignees: []string{"Alice", "carol"}, Branches: []string{"18-fix-login"},
				PullRequests: []app.PullRef{{Repo: "acme/web", Number: 21, URL: "https://github.com/acme/web/pull/21"}}},
			{ID: "PVTI_2", ContentID: "I_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
				URL: "https://github.com/acme/api/issues/5", State: app.StateOpen, Status: "Todo", Author: "alice", Assignees: []string{"bob"}},
			{ID: "PVTI_3", ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix login redirect",
				URL: "https://github.com/acme/web/pull/21", State: app.StateOpen, Author: "alice", Assignees: []string{"alice"}},
			{ID: "PVTI_4", ContentID: "I_3", Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Dark mode",
				URL: "https://github.com/acme/web/issues/30", State: app.StateOpen, Author: "carol"},
			{ID: "PVTI_5", ContentID: "I_4", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Login audit log",
				URL: "https://github.com/acme/api/issues/2", State: app.StateClosed, Status: "Done", Author: "bob", Assignees: []string{"alice"}},
			{ID: "PVTI_6", Kind: app.KindPullRequest, Repo: "acme/web", Number: 22, Title: "Dark mode toggle",
				URL: "https://github.com/acme/web/pull/22", State: app.StateOpen, Draft: true, Status: "In Progress",
				Author: "Alice", Branches: []string{"30-dark-mode"}},
			{ID: "PVTI_7", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results",
				URL: "https://github.com/acme/api/pull/19", State: app.StateMerged, ReviewDecision: "APPROVED", Status: "Done",
				Author: "bob", Assignees: []string{"alice"}, Branches: []string{"19-cache"}},
			{ID: "PVTI_8", Kind: app.KindPullRequest, Repo: "acme/api", Number: 7, Title: "Bump deps",
				URL: "https://github.com/acme/api/pull/7", State: app.StateClosed, Author: "carol", Assignees: []string{"bob"}},
			{ID: "PVTI_9", Kind: app.KindPullRequest, Repo: "acme/web", Number: 23, Title: "Rewrite auth",
				URL: "https://github.com/acme/web/pull/23", State: app.StateOpen, ReviewDecision: "CHANGES_REQUESTED", Author: "bob"},
		},
	}
}

// ctrlCAndGolden is quitAndGolden for states where q would be typed into
// the filter.
func ctrlCAndGolden(t *testing.T, tm *teatest.TestModel) {
	t.Helper()
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
	teatest.RequireEqualOutput(t, []byte(ansi.Strip(fm.View().Content)))
}

// newModel starts the TUI on a without waiting for anything.
func newModel(t *testing.T, a *app.App) *teatest.TestModel {
	t.Helper()
	return teatest.NewTestModel(t, tui.New(a), teatest.WithInitialTermSize(100, 24))
}

// startApp starts the TUI on a and waits for its first frame.
func startApp(t *testing.T, a *app.App) *teatest.TestModel {
	t.Helper()
	tm := newModel(t, a)
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte("Issues")) },
		teatest.WithDuration(2*time.Second))
	return tm
}

// quitAndGolden presses q, waits for the program to exit, and compares the
// last rendered screen (ANSI stripped) with testdata/<test name>.golden.
func quitAndGolden(t *testing.T, tm *teatest.TestModel) {
	t.Helper()
	tm.Type("q")
	fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
	teatest.RequireEqualOutput(t, []byte(ansi.Strip(fm.View().Content)))
}

func TestStartsOnIssuesTabWithEmptySidebarAndList(t *testing.T) {
	quitAndGolden(t, start(t))
}

func TestNumberKeysSwitchTabs(t *testing.T) {
	for _, tc := range []struct{ name, key string }{
		{"PRs", "2"},
		{"Today", "3"},
		{"BackToIssues", "21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := start(t)
			tm.Type(tc.key)
			quitAndGolden(t, tm)
		})
	}
}

func TestQuestionMarkTogglesFullHelp(t *testing.T) {
	t.Run("Shown", func(t *testing.T) {
		tm := start(t)
		tm.Type("?")
		quitAndGolden(t, tm)
	})
	t.Run("HiddenAgain", func(t *testing.T) {
		tm := start(t)
		tm.Type("??")
		quitAndGolden(t, tm)
	})
}

// press types keys, sending "\r" as enter, "\t" as tab, and "\x1b" as esc.
func press(tm *teatest.TestModel, keys string) {
	for _, r := range keys {
		switch r {
		case '\r':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case '\t':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
		case '\x1b':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
		default:
			tm.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func TestSidebarGroupsPinnedProjectsByOwner(t *testing.T) {
	quitAndGolden(t, startPinned(t))
}

func TestJKAndEnterSelectTheCurrentProject(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"FirstOnEnter", "\r"},
		{"DownStopsAtLastAndUpMovesBack", "jjjk\r"},
		{"UpStopsAtFirst", "kk\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startPinned(t)
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

// On start the first pinned project in sidebar order is selected, so its
// work shows without a key press.
func TestStartSelectsTheFirstPinnedProject(t *testing.T) {
	tm := startPinned(t)
	tm.Type("q")
	view := ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)
	if !strings.Contains(view, "Issues · acme/12 Roadmap") || !strings.Contains(view, "● Roadmap #12") {
		t.Errorf("acme/12 should be the current project:\n%s", view)
	}
}

func TestTabMovesFocusBetweenSidebarAndList(t *testing.T) {
	t.Run("ListFocused", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "\t")
		quitAndGolden(t, tm)
	})
	t.Run("SidebarKeysIgnoredWhileListFocused", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "\tj\r\tj\r")
		quitAndGolden(t, tm)
	})
}

// enter in the list focuses the highlighted item's detail (j/k still move
// the highlight); enter, esc, or tab gives focus back.
func TestEnterInTheListFocusesTheDetail(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Focused", "\t\r"},
		{"FollowsTheHighlight", "\t\rj"},
		{"EnterReturnsToTheList", "\t\r\r"},
		{"EscReturnsToTheList", "\t\r\x1b"},
		{"TabGoesToTheSidebar", "\t\r\t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startPinned(t)
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestSelectingAProjectListsIssuesAssignedToMeWithDetail(t *testing.T) {
	tm, _ := startBoards(t)
	press(tm, "\r")
	quitAndGolden(t, tm)
}

func TestMTogglesBetweenMineAndWholeProject(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"All", "m"},
		{"MineAgain", "mm"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startBoards(t)
			press(tm, "\r")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestSlashFiltersLiveAndEscClears(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Typing", "m/LOGIN"},             // live, case-insensitive; q would be typed, so quit with ctrl+c
		{"Accepted", "m/login\rj"},        // enter keeps the filter and returns keys to the list
		{"EscWhileTyping", "m/login\x1b"}, // esc clears and leaves the filter
		{"EscAfterAccepting", "m/login\r\x1b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startBoards(t)
			press(tm, "\r\t")
			press(tm, tc.keys)
			ctrlCAndGolden(t, tm)
		})
	}
}

func TestJKMoveTheHighlightAndTheDetailFollows(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Down", "mj"},
		{"DownStopsAtLast", "mjjjjj"},
		{"UpStopsAtFirst", "mjkk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startBoards(t)
			press(tm, "\r\t")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestOOpensTheHighlightedItemThroughTheSystemPort(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "\r\t")
	press(tm, "mjo")
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte("Opened")) },
		teatest.WithDuration(2*time.Second))

	if got, want := sys.Opened(), []string{"https://github.com/acme/api/issues/5"}; !slices.Equal(got, want) {
		t.Errorf("opened %v, want %v", got, want)
	}
	quitAndGolden(t, tm)
}

func TestBoardLoadFailureIsShownInTheList(t *testing.T) {
	sys := fake.NewSystem(t.TempDir())
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedConfig)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys)))
	waitText(t, tm, "Error: load") // in the list; the status line says "Refresh failed"
	quitAndGolden(t, tm)
}

// The CLI and the TUI select items through the same domain call, so for the
// same fake data `issue list --json` and `pr list --json` list exactly the
// items the Issues and PRs tabs show, in the same order.
func TestItemListJSONMatchesTheItemTabs(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		keys string
	}{
		{"IssuesMine", []string{"issue"}, ""},
		{"IssuesAll", []string{"issue", "--all"}, "m"},
		{"PRsMine", []string{"pr"}, "2"},
		{"PRsAll", []string{"pr", "--all"}, "2m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, sys := startBoards(t)
			press(tm, "\r")
			press(tm, tc.keys)
			tm.Type("q")
			view := ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)

			gh := fake.NewGitHub()
			gh.SetBoard("github.com", "tok-alice", roadmapBoard())
			var out, errOut bytes.Buffer
			code := cli.Run(context.Background(), fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)),
				append([]string{tc.args[0], "list", "--project", "acme/12", "--json"}, tc.args[1:]...), strings.NewReader(""), &out, &errOut)
			if code != 0 {
				t.Fatalf("%s list: exit %d, %s", tc.args[0], code, errOut.String())
			}
			var listed []struct {
				Number int    `json:"number"`
				Title  string `json:"title"`
				Status string `json:"status"`
			}
			if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
				t.Fatal(err)
			}

			var rows []string
			for _, line := range strings.Split(view, "\n") {
				panes := strings.Split(line, "│") // sidebar ┃ … ┃ │ list │
				if len(panes) < 3 {
					continue
				}
				if f := strings.Fields(strings.TrimLeft(panes[1], " ›")); len(f) > 0 && strings.HasPrefix(f[0], "#") {
					rows = append(rows, strings.Join(f, " "))
				}
			}
			if len(rows) != len(listed) {
				t.Fatalf("TUI rows %q, CLI items %+v", rows, listed)
			}
			for i, it := range listed {
				if !strings.HasPrefix(rows[i], fmt.Sprintf("#%d %s", it.Number, it.Title)) || !strings.HasSuffix(rows[i], it.Status) {
					t.Errorf("row %d = %q, CLI item %+v", i, rows[i], it)
				}
			}
		})
	}
}

func TestCtrlCQuits(t *testing.T) {
	tm := start(t)
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// default_scope: all starts the lists on the whole project; m still toggles.
func TestDefaultScopeAllStartsTheListsOnTheWholeProject(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig+"default_scope: all\n")
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(boardsGitHub())))
	waitText(t, tm, "[all 4/4]")
	press(tm, "m")
	tm.Type("q")
	if view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content; !strings.Contains(view, "[mine 2/4]") {
		t.Errorf("m should toggle to mine:\n%s", view)
	}
}
