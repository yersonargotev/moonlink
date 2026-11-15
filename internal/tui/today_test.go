package tui_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// todayConfig pins acme/12 and alice/4 for alice, mapping alice/4's custom
// "Cooking" Status to in progress.
const todayConfig = `profiles:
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
status_mapping:
  alice/4:
    Cooking: in_progress
`

func jan(day, hour int) time.Time { return time.Date(2026, time.January, day, hour, 0, 0, 0, time.UTC) }

// todayBoards are acme/12 and alice/4 for alice. With the fake clock at
// Monday 2026-01-05 09:00, the cut is Friday 2026-01-02 00:00.
func todayBoards() []app.Board {
	mine := []string{"alice"}
	opts := []app.StatusOption{{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}
	return []app.Board{{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"},
		Status:  app.StatusField{ID: "PVTSSF_1", Options: opts},
		Items: []app.Item{
			{ID: "PVTI_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen,
				Status: "In Progress", StatusOptionID: "o2", Assignees: mine, URL: "https://github.com/acme/web/issues/18"},
			{ID: "PVTI_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search", State: app.StateOpen,
				Status: "Todo", StatusOptionID: "o1", Assignees: mine, URL: "https://github.com/acme/api/issues/5"},
			{ID: "PVTI_3", Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Dark mode", State: app.StateOpen,
				Status: "Todo", Assignees: []string{"bob"}},
			{ID: "PVTI_5", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Login audit log", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: jan(4, 15), URL: "https://github.com/acme/api/issues/2"},
			{ID: "PVTI_6", Kind: app.KindIssue, Repo: "acme/api", Number: 1, Title: "Closed last week", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: jan(1, 10)},
			{ID: "PVTI_7", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results", State: app.StateMerged,
				Status: "Done", Author: "alice", MergedAt: jan(5, 8), URL: "https://github.com/acme/api/pull/19"},
		},
	}, {
		Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"},
		Status:  app.StatusField{ID: "PVTSSF_4", Options: []app.StatusOption{{ID: "c1", Name: "Cooking"}, {ID: "c2", Name: "Read"}}},
		Items: []app.Item{
			{ID: "PVTI_41", Kind: app.KindIssue, Repo: "alice/notes", Number: 7, Title: "Read DDIA", State: app.StateOpen,
				Status: "Cooking", StatusOptionID: "c1", Assignees: mine, URL: "https://github.com/alice/notes/issues/7"},
		},
	}}
}

// startToday starts the TUI with todayConfig and boards, waits for the
// startup refresh to show refreshed (the status line's "Updated" or
// "Refresh failed"), and opens the Today tab.
func startToday(t *testing.T, boards []app.Board, refreshed string) (*teatest.TestModel, *fake.System, *fake.GitHub) {
	t.Helper()
	sys := pinnedSystem(t, todayConfig)
	gh := fake.NewGitHub()
	for _, b := range boards {
		gh.SetBoard("github.com", "tok-alice", b)
	}
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, refreshed)
	press(tm, "3")
	waitText(t, tm, "Today · since")
	return tm, sys, gh
}

func TestTodayTabGroupsMyItemsAcrossPinnedProjects(t *testing.T) {
	tm, _, _ := startToday(t, todayBoards(), "Updated 09:00")
	quitAndGolden(t, tm)
}

func TestTodayTabMTogglesTheWholeProjects(t *testing.T) {
	tm, _, _ := startToday(t, todayBoards(), "Updated 09:00")
	press(tm, "m")
	quitAndGolden(t, tm)
}

func TestTodayJKMoveAcrossGroupsAndODetailFollow(t *testing.T) {
	tm, sys, _ := startToday(t, todayBoards(), "Updated 09:00")
	press(tm, "ljjjo")
	waitFor(t, tm, "Opened")

	if got, want := sys.Opened(), []string{"https://github.com/acme/api/issues/2"}; !slices.Equal(got, want) {
		t.Errorf("opened %v, want %v", got, want)
	}
	quitAndGolden(t, tm)
}

func TestChangingStatusInTodayMovesTheItemToItsNewGroup(t *testing.T) {
	tm, _, gh := startToday(t, todayBoards(), "Updated 09:00")
	press(tm, "lsk\r") // acme/web#18: In Progress → Todo
	waitFor(t, tm, "Set acme/web#18 to Todo")

	want := []fake.StatusChange{{
		Auth:         app.Auth{Host: "github.com", Token: "tok-alice"},
		StatusChange: app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_1", FieldID: "PVTSSF_1", OptionID: "o1"},
	}}
	if got := gh.StatusChanges(); !reflect.DeepEqual(got, want) {
		t.Fatalf("status changes = %+v, want %+v", got, want)
	}
	quitAndGolden(t, tm)
}

// todayBoardsWithContent are todayBoards whose items carry content IDs, so
// assign and comment reach them on the fake GitHub.
func todayBoardsWithContent() []app.Board {
	boards := todayBoards()
	for _, b := range boards {
		for i := range b.Items {
			b.Items[i].ContentID = "C_" + b.Items[i].ID
		}
	}
	return boards
}

// a and c act on the highlighted Today row, whatever its project.
func TestTodayAAssignsAndCCommentsOnTheHighlightedRow(t *testing.T) {
	tm, _, gh := startToday(t, todayBoardsWithContent(), "Updated 09:00")
	press(tm, "lmjjja") // whole projects: #18, #7, #5, then bob's acme/web#30
	waitFor(t, tm, "alice to acme/web#30")
	press(tm, "kkcNice") // alice/notes#7, on another project
	ctrlS(tm)
	waitFor(t, tm, "issuecomment-1")

	want := []string{"tok-alice AddAssignee C_PVTI_3 alice", `tok-alice AddComment C_PVTI_41 "Nice"`}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	tm.Type("q")
	view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content
	if !strings.Contains(view, "1 comment") {
		t.Errorf("the detail should count the new comment on alice/notes#7:\n%s", view)
	}
}

func TestTodayShowsAProjectThatFailedToLoadAndTheRest(t *testing.T) {
	tm, _, _ := startToday(t, todayBoards()[:1], "Refresh failed")
	quitAndGolden(t, tm)
}

// todayBoardsWithUnmapped are todayBoards plus, on acme/12, an open item of
// alice's with an unmapped Status and one with no Status.
func todayBoardsWithUnmapped() []app.Board {
	boards := todayBoards()
	boards[0].Items = append(boards[0].Items,
		app.Item{ID: "PVTI_8", Kind: app.KindIssue, Repo: "acme/web", Number: 40, Title: "Someday", State: app.StateOpen,
			Status: "Backlog", Assignees: []string{"alice"}},
		app.Item{ID: "PVTI_9", Kind: app.KindIssue, Repo: "acme/web", Number: 41, Title: "Untriaged", State: app.StateOpen,
			Assignees: []string{"alice"}},
	)
	return boards
}

func TestTodayTabNoticesItemsHiddenForAnUnmappedStatus(t *testing.T) {
	tm, _, _ := startToday(t, todayBoardsWithUnmapped(), "Updated 09:00")
	quitAndGolden(t, tm)
}

func TestTodayTabShowsTheNoticeWhenEveryGroupIsEmpty(t *testing.T) {
	boards := todayBoardsWithUnmapped()
	boards[0].Items = boards[0].Items[len(boards[0].Items)-2:]
	boards[1].Items = nil
	tm, _, _ := startToday(t, boards, "Updated 09:00")
	quitAndGolden(t, tm)
}
