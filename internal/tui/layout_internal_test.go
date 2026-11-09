package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// As the list narrows, Status shrinks to 8 cells before each drop, and
// columns are hidden Repo, then Review, then State, keeping a 20-cell title.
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
		if got := ansi.Strip(itemRows(rows, -1, tc.width)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

func TestItemRowsHideRepoWhenEveryRowSharesIt(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindIssue, Number: 18, Title: "Fix login", Repo: "acme/web", Status: "Todo"},
		{Kind: app.KindIssue, Number: 30, Title: "Dark mode", Repo: "acme/web", Status: "Done"},
	}
	if got, want := ansi.Strip(itemRows(rows, -1, 100)[0]), "  #18  Fix login"+spaces(78)+"  Todo"; got != want {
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
