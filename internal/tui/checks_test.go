package tui_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// startChecks starts the TUI with acme/12 as fake.ChecksBoard for alice
// and waits for the startup refresh, on the Issues tab.
func startChecks(t *testing.T, sys *fake.System) *teatest.TestModel {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.ChecksBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm
}

var checksWord = regexp.MustCompile(`\b(passing|pending|failing|conflict)\b`)

// checksCell is the checks word on the line of view that contains key, ""
// when that line has none.
func checksCell(t *testing.T, view, key string) string {
	t.Helper()
	line := lineWith(view, key)
	if line == "" {
		t.Fatalf("no line with %q:\n%s", key, view)
	}
	return checksWord.FindString(line)
}

// The PRs list shows each open pull request's worst signal, a Conflict
// before its Checks, drafts and related pull requests included; merged and
// closed pull requests show none.
func TestThePRsListShowsTheChecksCell(t *testing.T) {
	tm := startChecks(t, pinnedSystem(t, pinnedConfig))
	tm.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	press(tm, "\r2m")
	view := finalView(t, tm)
	for key, want := range map[string]string{
		"#21  Fix login redirect":   "failing",
		"#22  Dark mode toggle":     "conflict",
		"#23  Rewrite auth":         "passing",
		"#40  Fix login cookie":     "pending",
		"#19  Cache search results": "",
		"#7   Bump deps":            "",
		"#41  Audit log writer":     "",
	} {
		if got := checksCell(t, view, key); got != want {
			t.Errorf("%s: checks cell %q, want %q\n%s", key, got, want, view)
		}
	}
	requireLines(t, view, "#21  Fix login redirect", "acme/web  open              failing   In Progress",
		"acme/web  open    changes   passing")
}

// Each checks cell is drawn in its own color.
func TestChecksCellsHaveDistinctStyles(t *testing.T) {
	tm := startChecks(t, pinnedSystem(t, pinnedConfig))
	tm.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	press(tm, "\r2mjjj") // highlight the closed acme/api#7, so the others are styled
	tm.Type("q")
	view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content

	styleOf := map[string]string{}
	label := regexp.MustCompile(`(\x1b\[[0-9;:]*m)(passing|pending|failing|conflict)\b`)
	for _, line := range strings.Split(view, "\n") {
		if !strings.Contains(line, "acme/") {
			continue
		}
		for _, m := range label.FindAllStringSubmatch(line, -1) {
			styleOf[m[2]] = m[1]
		}
	}
	cells := []string{"passing", "pending", "failing", "conflict"}
	for i, a := range cells {
		if styleOf[a] == "" {
			t.Fatalf("%s is not styled; styled cells %q", a, styleOf)
		}
		for _, b := range cells[i+1:] {
			if styleOf[a] == styleOf[b] {
				t.Errorf("%s and %s share the style %q", a, b, styleOf[a])
			}
		}
	}
}

// Today's pull request rows show the checks cell.
func TestTodayPullRequestRowsShowTheChecksCell(t *testing.T) {
	tm := startChecks(t, pinnedSystem(t, pinnedConfig))
	press(tm, "3")
	waitText(t, tm, "Today · since")
	view := finalView(t, tm)
	if got := checksCell(t, view, "acme/web#21  Fix login redirect"); got != "failing" {
		t.Errorf("acme/web#21: checks cell %q, want failing\n%s", got, view)
	}
	if got := checksCell(t, view, "acme/web#22  Dark mode toggle"); got != "conflict" {
		t.Errorf("acme/web#22: checks cell %q, want conflict\n%s", got, view)
	}
	if got := checksCell(t, view, "acme/web#18  Fix login"); got != "" {
		t.Errorf("the issue acme/web#18 has a checks cell %q\n%s", got, view)
	}
}

// The detail of an open pull request, draft or not, shows its Checks and
// whether it has a Conflict as two fields, and the checks cell on the
// summary line; a merged pull request and an issue show neither field.
// The fields follow the Labels, so the assignees stay in sight.
func TestTheDetailShowsChecksAndConflictOfAnOpenPullRequest(t *testing.T) {
	for _, tc := range []struct {
		name, keys, summary string
		checks, conflict    string
	}{
		{"Open", "\r2m", "acme/web#21 · open · failing · In Progress", "failing", "no"},
		{"DraftWithAConflict", "\r2mj", "acme/web#22 · draft · conflict · In Progress", "passing", "yes"},
		{"Merged", "\r2mjj", "acme/api#19 · merged · approved · Done", "", ""},
		{"Issue", "l", "acme/web#18 · open · In Progress", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startChecks(t, pinnedSystem(t, pinnedConfig))
			press(tm, tc.keys)
			requireLines(t, finalView(t, tm), tc.summary)

			tm = startChecks(t, pinnedSystem(t, pinnedConfig))
			press(tm, tc.keys+"\rjjjj") // focus the detail and scroll to its end
			view := finalView(t, tm)
			lines := detailLines(view)
			if got := detailField(lines, "Checks"); got != tc.checks {
				t.Errorf("Checks = %q, want %q\n%s", got, tc.checks, view)
			}
			if got := detailField(lines, "Conflict"); got != tc.conflict {
				t.Errorf("Conflict = %q, want %q\n%s", got, tc.conflict, view)
			}
		})
	}
}

// An open pull request without Checks shows "—" for them.
func TestTheDetailShowsADashForNoChecks(t *testing.T) {
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.RoadmapBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	tm.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	press(tm, "\r2m\rjjjj")
	view := finalView(t, tm)
	lines := detailLines(view)
	if got := detailField(lines, "Checks"); got != "—" {
		t.Errorf("Checks = %q, want —\n%s", got, view)
	}
	if got := detailField(lines, "Conflict"); got != "no" {
		t.Errorf("Conflict = %q, want no\n%s", got, view)
	}
}

// A cache written before Checks and Conflicts were kept still loads, with
// an empty checks cell.
func TestACacheWithoutChecksStillLoads(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"version":1,"boards":[{
  "project":{"id":"PVT_12","owner":"acme","number":12,"title":"Roadmap","url":"","closed":false},
  "status":{"id":"","options":null},
  "items":[{"id":"PVTI_3","contentId":"PR_1","kind":"pull_request","repo":"acme/web","number":21,"title":"Fix login redirect",
    "url":"","state":"open","draft":false,"reviewDecision":"","status":"","statusOptionId":"","author":"alice","assignees":["alice"],
    "comments":0,"branches":null,"pullRequests":null,"closedAt":"0001-01-01T00:00:00Z","mergedAt":"0001-01-01T00:00:00Z",
    "updatedAt":"0001-01-01T00:00:00Z","subIssues":{"completed":0,"total":0}}],
  "profile":{"name":"work","host":"github.com","user":"alice","organizations":["acme"]}}]}`)
	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Roadmap")
	press(tm, "\r2")
	waitText(t, tm, "Fix login redirect")
	view := finalView(t, tm)
	if got := checksCell(t, view, "#21  Fix login redirect"); got != "" {
		t.Errorf("checks cell %q, want none\n%s", got, view)
	}
}

// The cached snapshot carries Checks and Conflicts, so the next launch
// shows them before GitHub answers.
func TestTheCachedSnapshotKeepsChecksAndConflicts(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	first := startChecks(t, sys) // its startup refresh writes the cache
	first.Type("q")
	first.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	tm.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	press(tm, "2m")
	view := finalView(t, tm)
	if got := checksCell(t, view, "#21  Fix login redirect"); got != "failing" {
		t.Errorf("acme/web#21: checks cell %q, want failing\n%s", got, view)
	}
	if got := checksCell(t, view, "#22  Dark mode toggle"); got != "conflict" {
		t.Errorf("acme/web#22: checks cell %q, want conflict\n%s", got, view)
	}
}
