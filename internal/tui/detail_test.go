package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// longTitle is wider than the detail pane at the 100-column test size
// (68 inner cells), so it needs three lines.
const longTitle = "Migrate the search indexer to the new event pipeline without dropping " +
	"documents that arrive while the old consumer drains its backlog"

// longBoard is acme/12 with two of alice's issues whose details overflow
// the pane: #40 has a long title and long field values, #41 a short title
// and long assignees.
func longBoard() app.Board {
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"},
		Items: []app.Item{longItem(),
			{ID: "PVTI_41", Kind: app.KindIssue, Repo: "acme/search", Number: 41, Title: "Short one",
				URL: "https://github.com/acme/search/issues/41", State: app.StateOpen,
				Assignees: []string{"alice", "bartholomew-longname", "cassandra-longname", "dimitri-longname",
					"evangeline-longname", "fitzgerald-longname", "gwendolyn-longname", "hieronymus-longname"}},
		},
	}
}

// longItem is acme/search#40, with a long title and long field values.
func longItem() app.Item {
	return app.Item{ID: "PVTI_40", Kind: app.KindIssue, Repo: "acme/search", Number: 40, Title: longTitle,
		URL: "https://github.com/acme/search/issues/40", State: app.StateOpen, Status: "In Progress",
		Assignees: []string{"alice", "bartholomew-longname", "cassandra-longname", "dimitri-longname",
			"evangeline-longname", "fitzgerald-longname"},
		Branches:     []string{"40-migrate-the-search-indexer-to-the-new-event-pipeline", "40-drain-backlog"},
		PullRequests: []app.PullRef{{Repo: "acme/search", Number: 41}, {Repo: "acme/search", Number: 42}}}
}

// startLong starts the TUI with pinnedConfig, longBoard as acme/12, and
// acme/3 holding the same acme/search#40, and waits for the startup
// refresh. It returns the fake GitHub.
func startLong(t *testing.T) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", longBoard())
	gh.SetBoard("github.com", "tok-alice", app.Board{
		Project: app.Project{ID: "PVT_3", Owner: "acme", Number: 3, Title: "Platform"}, Items: []app.Item{longItem()}})
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm, gh
}

// detailLines are the inner lines of the detail pane (the second pane right
// of the sidebar) in an ANSI-stripped screen.
func detailLines(view string) []string {
	var out []string
	tops := 0
	for _, line := range strings.Split(view, "\n") {
		r := []rune(line)
		if len(r) <= 28 {
			continue
		}
		right := string(r[28:])
		switch {
		case strings.HasPrefix(right, "╭") || strings.HasPrefix(right, "┏"):
			tops++
		case tops == 2 && (strings.HasPrefix(right, "╰") || strings.HasPrefix(right, "┗")):
			return out
		case tops == 2:
			out = append(out, strings.TrimSpace(strings.Trim(right, "│┃")))
		}
	}
	return out
}

// finalView quits and returns the last screen, ANSI stripped.
func finalView(t *testing.T, tm *teatest.TestModel) string {
	t.Helper()
	tm.Type("q")
	return ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)
}

func TestTheDetailWrapsLongLinesAndSaysWhatIsHiddenBelow(t *testing.T) {
	tm, _ := startLong(t)
	press(tm, "\t")
	quitAndGolden(t, tm)
}

func TestTheDetailWrapsWithoutTruncating(t *testing.T) {
	tm, _ := startLong(t)
	press(tm, "\t\r")
	view := finalView(t, tm)
	lines := detailLines(view)
	if len(lines) == 0 {
		t.Fatalf("no detail pane found:\n%s", view)
	}
	for _, l := range lines {
		if strings.HasSuffix(l, "…") {
			t.Errorf("detail line truncated: %q\n%s", l, view)
		}
	}
	if got := strings.Join(lines[:3], " "); got != longTitle {
		t.Errorf("title lines = %q, want the whole title", got)
	}
	if !strings.HasPrefix(lines[len(lines)-1], "↓ ") || !strings.HasSuffix(lines[len(lines)-1], " more") {
		t.Errorf("last line = %q, want the ↓ N more indicator", lines[len(lines)-1])
	}
}

func TestTheFocusedDetailScrollsWithKeys(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"DownOneLine", "\t\rj"},
		{"ArrowDown", "\t\r\x00"},
		{"ToTheBottom", "\t\rjjjjjjjjjj"},
		{"BackUp", "\t\rjjjk"},
		{"PageDown", "\t\r\x01"},
		{"PageDownThenUp", "\t\r\x01\x02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startLong(t)
			pressScroll(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

// pressScroll is press that also sends "\x00" as ↓, "\x01" as pgdown, and
// "\x02" as pgup.
func pressScroll(tm *teatest.TestModel, keys string) {
	for _, r := range keys {
		switch r {
		case '\x00':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyDown})
		case '\x01':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyPgDown})
		case '\x02':
			tm.Send(tea.KeyPressMsg{Code: tea.KeyPgUp})
		default:
			press(tm, string(r))
		}
	}
}

func TestTheWheelOverTheDetailScrollsItWithoutFocusingIt(t *testing.T) {
	tm, _ := startLong(t)
	press(tm, "\t")
	wheel(tm, 40, 16, tea.MouseWheelDown)
	wheel(tm, 40, 16, tea.MouseWheelDown)
	quitAndGolden(t, tm)
}

func TestTheDetailScrollResets(t *testing.T) {
	t.Run("OnAnotherItem", func(t *testing.T) {
		tm, _ := startLong(t)
		press(tm, "\t\rjj\x1bj") // scroll #40, back to the list, down to #41
		quitAndGolden(t, tm)
	})
	t.Run("OnAnotherProject", func(t *testing.T) {
		tm, _ := startLong(t)
		press(tm, "\t\rjj\tj\r\t") // scroll #40 in Roadmap, then Platform's #40
		quitAndGolden(t, tm)
	})
	t.Run("NotOnARefreshOfTheSameItem", func(t *testing.T) {
		tm, gh := startLong(t)
		press(tm, "\t\rjj")
		release := gh.HoldBoards()
		press(tm, "r")
		waitText(t, tm, "Refreshing…")
		release()
		waitText(t, tm, "Updated 09:00")
		quitAndGolden(t, tm)
	})
}

// When the pane is too narrow for the label column, a field's value goes
// on the lines under its label instead of being cut.
func TestANarrowDetailStacksFieldValuesUnderTheirLabels(t *testing.T) {
	tm, _ := startLong(t)
	tm.Send(tea.WindowSizeMsg{Width: 44, Height: 24}) // 12 inner cells
	pressScroll(tm, "\tj\r\x01")                      // #41's detail, one page down
	view := finalView(t, tm)
	lines := detailLines(view)
	if i := slices.Index(lines, "Repo"); i < 0 || i+1 >= len(lines) || lines[i+1] != "acme/search" {
		t.Errorf("want Repo over its value acme/search, got %q\n%s", lines, view)
	}
}
