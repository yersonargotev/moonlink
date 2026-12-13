package tui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/theme"
	"github.com/yersonargotev/moonlink/internal/today"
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
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, time.Time{}, board.Board{}.ReviewLabel, nil, nil)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

// The checks column is hidden after Repo and before Review; a merged pull
// request's Conflict shows no cell.
func TestItemRowsHideChecksAfterRepoAndBeforeReview(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindPullRequest, Number: 101, Title: "Rate limit the search endpoint", Repo: "acme/payments-gateway",
			State: app.StateOpen, ReviewDecision: "APPROVED", Status: "Waiting on design", Checks: app.ChecksFailing},
		{Kind: app.KindPullRequest, Number: 7, Title: "Bump deps", Repo: "acme/api", State: app.StateMerged, Status: "Done", Conflict: true},
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{87, "  #101  Rate limit the sear…  acme/payments-gatew…  open    approved  failing  Waiting…"},
		{86, "  #101  Rate limit the search endpoint       open    approved  failing  Waiting on de…"},
		{65, "  #101  Rate limit the sear…  open    approved  failing  Waiting…"},
		{64, "  #101  Rate limit the search…  open    approved  Waiting on de…"},
		{56, "  #101  Rate limit the sear…  open    approved  Waiting…"},
		{55, "  #101  Rate limit the search …  open    Waiting on de…"},
		{45, "  #101  Rate limit the searc…  Waiting on de…"},
	} {
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, time.Time{}, board.Board{}.ReviewLabel, nil, nil)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

// Labels have a column after the title, as wide as the widest row's
// Labels. It gives up its room last: the other columns drop first, then
// it keeps whole Labels and a "+N", then only their dots.
func TestItemRowsGiveLabelsTheirOwnColumn(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindPullRequest, Number: 101, Title: "Rate limit", Repo: "acme/payments-gateway",
			State: app.StateOpen, ReviewDecision: "APPROVED", Status: "Waiting on design",
			Labels: []app.Label{{Name: "bug", Color: "d73a4a"}, {Name: "good first issue", Color: "7057ff"}}},
		{Kind: app.KindPullRequest, Number: 7, Title: "Bump deps", Repo: "acme/api", State: app.StateMerged, Status: "Done"},
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{120, "  #101  Rate limit                      ● bug ● good first issue  acme/payments-gatew…  open    approved  Waiting on de…"},
		{100, "  #101  Rate limit                        ● bug ● good first issue  open    approved  Waiting on de…"},
		{84, "  #101  Rate limit            ● bug ● good first issue  open    approved  Waiting o…"},
		{77, "  #101  Rate limit            ● bug ● good first issue  open    Waiting on d…"},
		{64, "  #101  Rate limit            ● bug ● good first issue  Waiting…"},
		{55, "  #101  Rate limit            ● bug +1         Waiting…"},
		{45, "  #101  Rate limit            ●●     Waiting…"},
		{30, "  #101  Rate li…  ●●  Waiting…"},
	} {
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, time.Time{}, board.Board{}.ReviewLabel, nil, nil)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

// A Label's dot is drawn in its GitHub color, or muted when the color is
// not a 6-digit hex; its name is muted. The highlighted row is plain.
func TestItemRowsColorLabelDotsAndMuteTheirNames(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindIssue, Number: 1, Title: "A", Repo: "acme/api",
			Labels: []app.Label{{Name: "bug", Color: "d73a4a"}, {Name: "odd", Color: "nope"}}},
		{Kind: app.KindIssue, Number: 2, Title: "B", Repo: "acme/api", Labels: []app.Label{{Name: "bug", Color: "d73a4a"}}},
	}
	got := itemRows(rows, nil, 1, 80, time.Time{}, board.Board{}.ReviewLabel, nil, nil)
	for _, want := range []string{
		lipgloss.NewStyle().Foreground(lipgloss.Color("#d73a4a")).Render("●"),
		muted.Render("bug"),
		muted.Render("●"),
		muted.Render("odd"),
	} {
		if !strings.Contains(got[0], want) {
			t.Errorf("row 0 lacks %q: %q", want, got[0])
		}
	}
	if got[1] != ansi.Strip(got[1]) {
		t.Errorf("the highlighted row is styled: %q", got[1])
	}
}

// A Labels cell keeps whole Labels: those that do not fit are counted in
// a "+N", and when not even the first name fits each Label is a dot.
func TestLabelsCellKeepsWholeLabels(t *testing.T) {
	labels := []app.Label{{Name: "bug", Color: "d73a4a"}, {Name: "good first issue", Color: "7057ff"}, {Name: "docs", Color: "0075ca"}}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{32, "● bug ● good first issue ● docs "},
		{30, "● bug ● good first issue +1   "},
		{12, "● bug +2    "},
		{6, "●●●   "},
		{3, "●●●"},
	} {
		if got := ansi.Strip(labelsCell(labels, tc.width, true)); got != tc.want {
			t.Errorf("width %d: got %q, want %q", tc.width, got, tc.want)
		}
	}
}

func TestItemRowsHideRepoWhenEveryRowSharesIt(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindIssue, Number: 18, Title: "Fix login", Repo: "acme/web", Status: "Todo"},
		{Kind: app.KindIssue, Number: 30, Title: "Dark mode", Repo: "acme/web", Status: "Done"},
	}
	if got, want := ansi.Strip(itemRows(rows, nil, -1, 100, time.Time{}, board.Board{}.ReviewLabel, nil, nil)[0]), "  #18  Fix login"+spaces(78)+"  Todo"; got != want {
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
		if got := ansi.Strip(todayRows(rows, make([]app.StatusGroup, len(rows)), -1, tc.width)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

// Today hides the project, then the checks cell, then the marker.
func TestTodayRowsHideChecksAfterTheProjectAndBeforeTheMarker(t *testing.T) {
	pr := todayRow("acme", 12, "acme/web", 18, "Rate limit the search endpoint", "In Progress")
	pr.Item.Kind, pr.Item.State, pr.Item.Checks = app.KindPullRequest, app.StateOpen, app.ChecksPending
	rows := []today.Row{pr, todayRow("alice", 4, "alice/notes", 7, "Read DDIA", "Cooking")}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{68, "  acme/web#18    Rate limit the sear…  acme/12  pending  In Progress"},
		{67, "  acme/web#18    Rate limit the search endpo…  pending  In Progress"},
		{58, "  acme/web#18    Rate limit the search endpo…  In Progress"},
		{49, "  acme/web#18    Rate limit the search endpoint"},
	} {
		if got := ansi.Strip(todayRows(rows, make([]app.StatusGroup, len(rows)), -1, tc.width)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

func TestTodayRowsHideTheProjectWhenEveryRowSharesIt(t *testing.T) {
	rows := []today.Row{
		todayRow("acme", 12, "acme/web", 18, "Fix login", "In Progress"),
		todayRow("acme", 12, "acme/api", 5, "Rate limit", "Todo"),
	}
	if got, want := ansi.Strip(todayRows(rows, make([]app.StatusGroup, len(rows)), -1, 60)[1]), "  acme/api#5   Rate limit"+spaces(22)+"  Todo"; got != want {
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
		if got := ansi.Strip(itemRows(rows, nil, -1, tc.width, now, board.Board{}.ReviewLabel, nil, nil)[0]); got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
	if got := ansi.Strip(itemRows(rows, nil, -1, 89, now, board.Board{}.ReviewLabel, nil, nil)[1]); !strings.HasSuffix(got, "  45m") {
		t.Errorf("second row %q does not end with its age", got)
	}
	rows[1].UpdatedAt = now.Add(-5 * time.Hour)
	if got := ansi.Strip(itemRows(rows, nil, -1, 89, now, board.Board{}.ReviewLabel, nil, nil)[0]); !strings.HasSuffix(got, "Waiting on de…   3d") {
		t.Errorf("with every age 2 cells, Updated is not 3 cells wide: %q", got)
	}
	old := []app.Item{{Number: 1, Title: "Old", Status: "Todo", UpdatedAt: now.AddDate(-120, 0, 0)}}
	if got := ansi.Strip(itemRows(old, nil, -1, 40, now, board.Board{}.ReviewLabel, nil, nil)[0]); !strings.HasSuffix(got, "  Todo  12…") {
		t.Errorf("an age over 3 cells is not cut to the column: %q", got)
	}

	shown := itemRows(rows, nil, 1, 89, now, board.Board{}.ReviewLabel, nil, nil)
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
	if got, want := ansi.Strip(itemRows(rows, nil, -1, 40, time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC), board.Board{}.ReviewLabel, nil, nil)[0]), "  #18  Fix login"+spaces(18)+"  Todo"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// State, Review, and Status cells carry their theme colors; the
// highlighted row leaves them to the row's own style.
func TestItemRowsColorStateReviewAndStatus(t *testing.T) {
	rows := []app.Item{
		{Kind: app.KindPullRequest, Number: 1, Title: "A", Repo: "acme/api", State: app.StateOpen, ReviewDecision: "CHANGES_REQUESTED", Status: "In Progress"},
		{Kind: app.KindPullRequest, Number: 2, Title: "B", Repo: "acme/api", State: app.StateMerged, ReviewDecision: "APPROVED", Status: "Done"},
	}
	group := func(status string) app.StatusGroup {
		return map[string]app.StatusGroup{"In Progress": app.GroupInProgress, "Done": app.GroupDone}[status]
	}
	got := itemRows(rows, nil, 1, 80, time.Time{}, board.Board{}.ReviewLabel, nil, group)
	for _, cell := range []struct{ style, text string }{
		{theme.State("open").Render("open"), "open"},
		{theme.Review("changes").Render("changes"), "changes"},
		{theme.Status(app.GroupInProgress).Render("In Progress"), "In Progress"},
	} {
		if !strings.Contains(got[0], cell.style) {
			t.Errorf("row 0 lacks the styled %q: %q", cell.text, got[0])
		}
	}
	if got[1] != ansi.Strip(got[1]) {
		t.Errorf("the highlighted row is styled: %q", got[1])
	}
}

// A parent's title is bold, its progress green when complete, and the tree
// guides muted; the highlighted row leaves them plain.
func TestDecorateStylesParentsAndGuides(t *testing.T) {
	parent := decorate("Login", titleDeco{prefix: "▾ ", parent: true, progress: "2/2", complete: true}, 20, true)
	if !strings.Contains(parent, heading.Render("Login")) || !strings.Contains(parent, theme.State("open").Render("2/2")) {
		t.Errorf("parent %q lacks a bold title or green progress", parent)
	}
	child := decorate("Fix", titleDeco{prefix: "├── "}, 20, true)
	if !strings.HasPrefix(child, muted.Render("├──")+" Fix") {
		t.Errorf("child %q lacks muted guides", child)
	}
	if got := decorate("Fix", titleDeco{prefix: "├── "}, 20, false); got != ansi.Strip(got) {
		t.Errorf("highlighted child is styled: %q", got)
	}
}
