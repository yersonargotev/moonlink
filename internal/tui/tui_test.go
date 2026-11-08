package tui_test

import (
	"bytes"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/fake"
	"github.com/moonlink-cli/moonlink/internal/tui"
)

func start(t *testing.T) *teatest.TestModel {
	t.Helper()
	tm := teatest.NewTestModel(t, tui.New(fake.NewApp(t)), teatest.WithInitialTermSize(100, 24))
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

func TestCtrlCQuits(t *testing.T) {
	tm := start(t)
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}
