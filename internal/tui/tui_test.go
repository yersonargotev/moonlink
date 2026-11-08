package tui_test

import (
	"bytes"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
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
	sys := fake.NewSystem(t.TempDir())
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedConfig)
	return startApp(t, fake.NewApp(t, fake.WithSystem(sys)))
}

func startApp(t *testing.T, a *app.App) *teatest.TestModel {
	t.Helper()
	tm := teatest.NewTestModel(t, tui.New(a), teatest.WithInitialTermSize(100, 24))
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

// press types keys, sending "\r" as enter and "\t" as tab.
func press(tm *teatest.TestModel, keys string) {
	for _, r := range keys {
		switch r {
		case '\r':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case '\t':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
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

func TestTabMovesFocusBetweenSidebarAndList(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"ListFocused", "\t"},
		{"SidebarKeysIgnoredWhileListFocused", "\tj\r\tj\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startPinned(t)
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

func TestCtrlCQuits(t *testing.T) {
	tm := start(t)
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}
