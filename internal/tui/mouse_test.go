package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
	"github.com/yersonargotev/moonlink/internal/tui"
)

// Screen coordinates at the 100x24 test size: the tab bar is row 0, panes
// start at row 1 with their border, and the sidebar is columns 0-27.

func click(tm *teatest.TestModel, x, y int) {
	tm.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func wheel(tm *teatest.TestModel, x, y int, b tea.MouseButton) {
	tm.Send(tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

func TestTheViewCapturesTheMouse(t *testing.T) {
	if got := tui.New(fake.NewApp(t)).View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("MouseMode = %v, want cell motion", got)
	}
}

func TestClickingATabOpensIt(t *testing.T) {
	tm := startPinned(t)
	click(tm, 13, 0) // "PRs"
	waitText(t, tm, "PRs · acme/12")
	quitAndGolden(t, tm)
}

func TestClickingASidebarProjectSelectsAndFocusesIt(t *testing.T) {
	tm := startPinned(t)
	press(tm, "l")   // focus the list first, so the click must move it back
	click(tm, 6, 11) // "Reading list #4", under Roadmap's two project repositories
	quitAndGolden(t, tm)
}

func TestClickingAListRowSelectsAndFocusesIt(t *testing.T) {
	tm := startPinned(t)
	click(tm, 40, 4) // second issue row
	quitAndGolden(t, tm)
}

func TestClickingATodayRowSelectsItAndGroupHeadingsAreInert(t *testing.T) {
	tm, _, _ := startToday(t, todayBoards(), "Updated 09:00")
	click(tm, 40, 6) // "Up next (1)" heading: nothing changes
	click(tm, 40, 7) // acme/api#5
	quitAndGolden(t, tm)
}

func TestTheWheelScrollsThePaneUnderThePointer(t *testing.T) {
	t.Run("List", func(t *testing.T) {
		tm := startPinned(t)
		wheel(tm, 40, 10, tea.MouseWheelDown)
		quitAndGolden(t, tm)
	})
	t.Run("Sidebar", func(t *testing.T) {
		tm := startPinned(t)
		wheel(tm, 6, 10, tea.MouseWheelDown)
		wheel(tm, 6, 10, tea.MouseWheelDown)
		wheel(tm, 6, 10, tea.MouseWheelUp)
		quitAndGolden(t, tm)
	})
}
