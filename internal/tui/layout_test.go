package tui_test

import (
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// cappedBoards are acme/12 and alice/4 for alice, with repos and Status
// values past their column caps (Repo 20, Status 14), updated from minutes
// to over a year before fake.Epoch.
func cappedBoards() []app.Board {
	mine := []string{"alice"}
	ago := func(d time.Duration) time.Time { return fake.Epoch.Add(-d) }
	long := "Waiting on design review"
	return []app.Board{{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: long}}},
		Items: []app.Item{
			{ID: "PVTI_1", Kind: app.KindIssue, Repo: "acme/storefront-checkout-web", Number: 18,
				Title: "Fix login redirect after the session expires", State: app.StateOpen,
				Status: long, StatusOptionID: "o3", Assignees: mine, UpdatedAt: ago(5 * time.Minute)},
			{ID: "PVTI_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
				State: app.StateOpen, Status: "In Progress", StatusOptionID: "o2", Assignees: mine, UpdatedAt: ago(3 * time.Hour)},
			{ID: "PVTI_3", Kind: app.KindPullRequest, Repo: "acme/storefront-checkout-web", Number: 21,
				Title: "Fix login redirect loop on Safari", State: app.StateOpen, ReviewDecision: "CHANGES_REQUESTED",
				Status: long, StatusOptionID: "o3", Author: "alice", UpdatedAt: ago(50 * time.Hour)},
			{ID: "PVTI_4", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results",
				State: app.StateOpen, Draft: true, ReviewDecision: "APPROVED", Status: "In Progress", StatusOptionID: "o2",
				Author: "alice", UpdatedAt: ago(3 * 7 * 24 * time.Hour)},
		},
	}, {
		Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"},
		Status:  app.StatusField{ID: "PVTSSF_4", Options: []app.StatusOption{{ID: "c1", Name: "Cooking"}}},
		Items: []app.Item{
			{ID: "PVTI_41", Kind: app.KindIssue, Repo: "alice/notes", Number: 7, Title: "Read Designing Data-Intensive Applications",
				State: app.StateOpen, Status: "Cooking", StatusOptionID: "c1", Assignees: mine, UpdatedAt: ago(400 * 24 * time.Hour)},
		},
	}}
}

// startCapped starts the TUI on cappedBoards at 100x24, waits for the
// startup refresh, presses keys, then resizes the terminal to w x h.
func startCapped(t *testing.T, keys string, w, h int) *teatest.TestModel {
	t.Helper()
	sys := pinnedSystem(t, todayConfig)
	gh := fake.NewGitHub()
	for _, b := range cappedBoards() {
		gh.SetBoard("github.com", "tok-alice", b)
	}
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh), fake.WithClock(fake.NewClock(fake.Epoch))))
	waitText(t, tm, "Updated 09:00")
	press(tm, keys)
	tm.Send(tea.WindowSizeMsg{Width: w, Height: h})
	return tm
}

// Every tab at each size, with the list focused: at 100 columns the
// layout is as before; below, the sidebar hides and columns drop by
// priority; below 60x16 the screen says it is too small.
func TestLayoutAtEachSize(t *testing.T) {
	for _, size := range [][2]int{{100, 24}, {80, 24}, {60, 16}, {58, 15}} {
		for _, tab := range []struct{ name, key string }{{"Issues", "1"}, {"PRs", "2"}, {"Today", "3"}} {
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], tab.name), func(t *testing.T) {
				tm := startCapped(t, "\t"+tab.key, size[0], size[1])
				quitAndGolden(t, tm)
			})
		}
	}
}

// A terminal wide enough shows each item's age as the last column on the
// Issues and PRs tabs; Today rows do not get it.
func TestUpdatedColumnWhenWide(t *testing.T) {
	for _, tab := range []struct{ name, key string }{{"Issues", "1"}, {"PRs", "2"}, {"Today", "3"}} {
		t.Run(tab.name, func(t *testing.T) {
			tm := startCapped(t, "\t"+tab.key, 140, 24)
			quitAndGolden(t, tm)
		})
	}
}

// Below 60x16 keys and the mouse do nothing but quit, and growing the
// terminal again restores the UI as it was.
func TestTooSmallIgnoresInputAndResizingBackRestoresTheState(t *testing.T) {
	tm := startCapped(t, "\t2j", 59, 24)
	waitText(t, tm, "Terminal too small: 59x24 (need 60x16)")
	press(tm, "1k\tm/")
	click(tm, 30, 4)
	wheel(tm, 30, 4, tea.MouseWheelUp)
	tm.Send(tea.WindowSizeMsg{Width: 100, Height: 15})
	waitText(t, tm, "Terminal too small: 100x15 (need 60x16)")
	tm.Send(tea.WindowSizeMsg{Width: 100, Height: 24})
	quitAndGolden(t, tm) // PRs tab, list focused, second row highlighted
}

func TestCtrlCQuitsWhenTooSmall(t *testing.T) {
	tm := startCapped(t, "", 58, 15)
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// At 80 columns clicks map to the pane on screen: with the sidebar hidden,
// column 10 is the list; with it focused and shown, columns 0-27 are the
// sidebar and the list starts at 28.
func TestClicksBelow100ColumnsHitThePaneOnScreen(t *testing.T) {
	t.Run("SidebarHidden", func(t *testing.T) {
		tm := startCapped(t, "\t", 80, 24)
		click(tm, 10, 4) // second issue row
		quitAndGolden(t, tm)
	})
	t.Run("SidebarShownList", func(t *testing.T) {
		tm := startCapped(t, "", 80, 24)
		click(tm, 40, 4) // second issue row; focusing the list hides the sidebar
		quitAndGolden(t, tm)
	})
	t.Run("SidebarShownProject", func(t *testing.T) {
		tm := startCapped(t, "", 80, 24)
		click(tm, 6, 8) // "Reading list #4", under Roadmap's two project repositories
		quitAndGolden(t, tm)
	})
}
