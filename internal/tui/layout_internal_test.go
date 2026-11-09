package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// As the list narrows, Status shrinks to 8 cells before each drop, and
// columns are hidden Repo, then Review, then State, keeping a 20-cell title.
// These rows have no update times, so there is no Updated column.
func TestItemRowsDropColumnsByPriority(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindPullRequest, Number: 101, Title: "Rate limit the search endpoint", Repo: "acme/payments-gateway",
			State: app.StateOpen, ReviewDecision: "APPROVED", Status: "Waiting on design"},
		{Kind: app.KindPullRequest, Number: 7, Title: "Bump deps", Repo: "acme/api", State: app.StateMerged, Status: "Done"},
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{84, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting on de…"},
		{83, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting on d…"},
		{78, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting…"},
		{77, "  #101  Rate limit the search endpoint       open    approved  Waiting on de…"},
		{56, "  #101  Rate limit the sear…  open    approved  Waiting…"},
		{55, "  #101  Rate limit the search …  open    Waiting on de…"},
		{46, "  #101  Rate limit the sear…  open    Waiting…"},
		{45, "  #101  Rate limit the searc…  Waiting on de…"},
		{38, "  #101  Rate limit the sear…  Waiting…"},
		{30, "  #101  Rate limit …  Waiting…"},
	} {
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, time.Time{})[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

func TestItemRowsHideRepoWhenEveryRowSharesIt(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindIssue, Number: 18, Title: "Fix login", Repo: "acme/web", Status: "Todo"},
		{Kind: app.KindIssue, Number: 30, Title: "Dark mode", Repo: "acme/web", Status: "Done"},
	}
	if got, want := ansi.Strip(itemRows(rows, nil, -1, 100, time.Time{})[0]), "  #18  Fix login"+spaces(78)+"  Todo"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func todayRow(owner string, number int, repo string, n int, title, marker string) today.Row {
	b := board.Board{Board: app.Board{Project: app.Project{Owner: owner, Number: number}}}
	return today.Row{Board: b, Item: app.Item{Repo: repo, Number: n, Title: title}, Marker: marker}
}

// Today hides the project column, then the marker, keeping a 20-cell title.
func TestTodayRowsDropColumnsByPriority(t *testing.T) {
	rows := []today.Row{
		todayRow("acme", 12, "acme/web", 18, "Rate limit the search endpoint", "In Progress"),
		todayRow("alice", 4, "alice/notes", 7, "Read DDIA", "Cooking"),
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{59, "  acme/web#18    Rate limit the sear…  acme/12  In Progress"},
		{58, "  acme/web#18    Rate limit the search endpo…  In Progress"},
		{50, "  acme/web#18    Rate limit the sear…  In Progress"},
		{49, "  acme/web#18    Rate limit the search endpoint"},
	} {
		if got := ansi.Strip(todayRows(rows, -1, tc.width)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

func TestTodayRowsHideTheProjectWhenEveryRowSharesIt(t *testing.T) {
	rows := []today.Row{
		todayRow("acme", 12, "acme/web", 18, "Fix login", "In Progress"),
		todayRow("acme", 12, "acme/api", 5, "Rate limit", "Todo"),
	}
	if got, want := ansi.Strip(todayRows(rows, -1, 60)[1]), "  acme/api#5   Rate limit"+spaces(22)+"  Todo"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func spaces(n int) string { return strings.Repeat(" ", n) }

// Updated is the last column, 3 cells and right-aligned, and the first one
// hidden when the row does not fit a 20-cell title; Repo, Review, and State
// follow.
func TestItemRowsShowUpdatedLastAndHideItFirst(t *testing.T) {
	now := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	rows := []app.Item{
		{Kind: app.KindPullRequest, Number: 101, Title: "Rate limit the search endpoint", Repo: "acme/payments-gateway",
			State: app.StateOpen, ReviewDecision: "APPROVED", Status: "Waiting on design", UpdatedAt: now.Add(-75 * time.Hour)},
		{Kind: app.KindPullRequest, Number: 7, Title: "Bump deps", Repo: "acme/api", State: app.StateMerged, Status: "Done",
			UpdatedAt: now.Add(-45 * time.Minute)},
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{89, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting on de…   3d"},
		{83, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting…   3d"},
		{82, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  Waiting on …"},
		{77, "  #101  Rate limit the search endpoint       open    approved  Waiting on de…"},
		{56, "  #101  Rate limit the sear…  open    approved  Waiting…"},
		{55, "  #101  Rate limit the search …  open    Waiting on de…"},
		{45, "  #101  Rate limit the searc…  Waiting on de…"},
	} {
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, now)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
	if got := ansi.Strip(itemRows(rows, nil, -1, 89, now)[1]); !strings.HasSuffix(got, "  45m") {
		t.Errorf("second row %q does not end with its age", got)
	}
	rows[1].UpdatedAt = now.Add(-5 * time.Hour)
	if got := ansi.Strip(itemRows(rows, nil, -1, 89, now)[0]); !strings.HasSuffix(got, "Waiting on de…   3d") {
		t.Errorf("with every age 2 cells, Updated is not 3 cells wide: %q", got)
	}
	old := []app.Item{{Number: 1, Title: "Old", Status: "Todo", UpdatedAt: now.AddDate(-120, 0, 0)}}
	if got := ansi.Strip(itemRows(old, nil, -1, 40, now)[0]); !strings.HasSuffix(got, "  Todo  12…") {
		t.Errorf("an age over 3 cells is not cut to the column: %q", got)
	}

	shown := itemRows(rows, nil, 1, 89, now)
	if !strings.Contains(shown[0], muted.Render("3d")) {
		t.Errorf("an unselected row's age is not muted: %q", shown[0])
	}
	if strings.Contains(shown[1], muted.Render("45m")) {
		t.Errorf("the selected row's age is muted: %q", shown[1])
	}
}

// A blank Updated on every row (no update times) hides the column.
func TestItemRowsHideUpdatedWithoutUpdateTimes(t *testing.T) {
	rows := []app.Item{{Kind: app.KindIssue, Number: 18, Title: "Fix login", Repo: "acme/web", Status: "Todo"}}
	if got, want := ansi.Strip(itemRows(rows, nil, -1, 40, time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC))[0]), "  #18  Fix login"+spaces(18)+"  Todo"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
