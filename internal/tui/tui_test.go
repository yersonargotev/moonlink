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

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/cli"
	"github.com/yersonargotev/moonlink/internal/fake"
	"github.com/yersonargotev/moonlink/internal/tui"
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

// roadmapBoard is fake.RoadmapBoard for alice, pinnedConfig's user.
func roadmapBoard() app.Board { return fake.RoadmapBoard("alice") }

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

// tab and shift+tab ("\x03" here) cycle the tabs, wrapping around; the
// focus stays where it is, except that the detail hands it to the list.
func TestTabCyclesTabs(t *testing.T) {
	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	for _, tc := range []struct {
		name  string
		keys  string
		back  int
		title string
	}{
		{"Next", "\t", 0, "PRs · acme/12 Roadmap"},
		{"NextTwice", "\t\t", 0, "Today"},
		{"NextWraps", "\t\t\t", 0, "Issues · acme/12 Roadmap"},
		{"PreviousWraps", "", 1, "Today"},
		{"PreviousUndoesNext", "\t", 1, "Issues · acme/12 Roadmap"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startPinned(t)
			press(tm, tc.keys)
			for range tc.back {
				tm.Send(shiftTab)
			}
			if view := finalView(t, tm); !strings.Contains(view, "┃ "+tc.title) && !strings.Contains(view, "│ "+tc.title) {
				t.Errorf("want the %q tab:\n%s", tc.title, view)
			}
		})
	}
	t.Run("FromTheDetailFocusesTheList", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "l\r\t")
		if view := finalView(t, tm); !strings.Contains(view, "┃ PRs · acme/12 Roadmap") {
			t.Errorf("the PRs list should have the focus:\n%s", view)
		}
	})
	t.Run("FromTheSidebarKeepsTheFocus", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "\t")
		if view := finalView(t, tm); !strings.Contains(view, "│ PRs · acme/12 Roadmap") {
			t.Errorf("the sidebar should keep the focus:\n%s", view)
		}
	})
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
		{"DownStopsAtLastAndUpMovesBack", "jjjjjjk\r"}, // through Roadmap's two project repositories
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
	if !strings.Contains(view, "Issues · acme/12 Roadmap") || !strings.Contains(view, " ▾ Roadmap #12") {
		t.Errorf("acme/12 should be the current project:\n%s", view)
	}
}

// l/→ crosses inwards (sidebar, list, detail) and h/← back out, when there
// is nothing to fold under the cursor.
func TestRightAndLeftMoveFocusBetweenPanes(t *testing.T) {
	t.Run("ListFocused", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "l")
		quitAndGolden(t, tm)
	})
	t.Run("SidebarKeysIgnoredWhileListFocused", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "lj\rhhj\r")
		quitAndGolden(t, tm)
	})
	t.Run("CrossingKeepsTheHighlightAndTheSelection", func(t *testing.T) {
		tm := startPinned(t)
		press(tm, "ljhl")
		quitAndGolden(t, tm)
	})
}

// enter in the list focuses the highlighted item's detail (j/k then scroll
// the detail, not the highlight); esc or h/← gives focus back (enter opens
// the conversation; see conversation_test.go).
func TestEnterInTheListFocusesTheDetail(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Focused", "l\r"},
		{"JKKeepTheHighlight", "l\rj"},
		{"EscReturnsToTheList", "l\r\x1b"},
		{"LeftReturnsToTheList", "l\rh"},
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
			press(tm, "\r")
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
			press(tm, "\r")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestOOpensTheHighlightedItemThroughTheSystemPort(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "\r")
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
			press(tm, tc.keys+"h") // back to the sidebar, so the list has the thin border parsed below
			tm.Type("q")
			view := ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)

			gh := fake.NewGitHub()
			gh.SetBoard("github.com", "tok-alice", roadmapBoard())
			var out, errOut bytes.Buffer
			code := cli.Run(context.Background(), fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)),
				append([]string{tc.args[0], "list", "--project", "acme/12", "--state", "all", "--json"}, tc.args[1:]...), strings.NewReader(""), &out, &errOut)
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
