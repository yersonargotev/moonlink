package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/fake"
)

// subIssuesGitHub is boardsGitHub with acme/12 replaced by
// fake.SubIssuesBoard for alice.
func subIssuesGitHub() *fake.GitHub {
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.SubIssuesBoard("alice"))
	return gh
}

// startSubIssues starts the TUI with pinnedConfig on sys and
// subIssuesGitHub, and waits for the startup refresh.
func startSubIssues(t *testing.T, sys *fake.System) *teatest.TestModel {
	t.Helper()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(subIssuesGitHub())))
	waitText(t, tm, "Updated 09:00")
	return tm
}

// detailField is the value of the detail line labeled name, or "" when the
// detail has no such line.
func detailField(lines []string, name string) string {
	for _, l := range lines {
		if v, ok := strings.CutPrefix(l, name+" "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func TestTheDetailNamesTheParentIssueAndSubIssueProgress(t *testing.T) {
	for _, tc := range []struct {
		name, keys        string
		parent, subIssues string
	}{
		{"ParentWithProgressOutsideTheProject", "\t", "", "1/3"},
		{"CrossRepositoryParent", "\tj", "acme/web#18 Login revamp", ""},
		{"ParentAndSubIssues", "\tjj", "acme/web#18 Login revamp", "1/1"},
		{"ParentOutsideTheProject", "\tjjjj", "acme/design#1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startSubIssues(t, pinnedSystem(t, pinnedConfig))
			press(tm, tc.keys)
			view := finalView(t, tm)
			lines := detailLines(view)

			if got := detailField(lines, "Parent"); got != tc.parent {
				t.Errorf("Parent = %q, want %q\n%s", got, tc.parent, view)
			}
			if got := detailField(lines, "Sub-issues"); got != tc.subIssues {
				t.Errorf("Sub-issues = %q, want %q\n%s", got, tc.subIssues, view)
			}
		})
	}
}

// The cached snapshot carries parents and sub-issue progress, so the next
// launch shows them before GitHub answers.
func TestTheCachedSnapshotKeepsParentAndSubIssueProgress(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	first := startSubIssues(t, sys) // its startup refresh writes the cache
	first.Type("q")
	first.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Login revamp")
	press(tm, "\tjj")
	view := finalView(t, tm)
	lines := detailLines(view)

	if got := detailField(lines, "Parent"); got != "acme/web#18 Login revamp" {
		t.Errorf("Parent = %q from the cache\n%s", got, view)
	}
	if got := detailField(lines, "Sub-issues"); got != "1/1" {
		t.Errorf("Sub-issues = %q from the cache\n%s", got, view)
	}
}

// A cache written before items carried parents and sub-issue progress still
// loads: its items show, without either.
func TestACacheWithoutSubIssueFieldsLoads(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"version":1,"boards":[{
  "project":{"id":"PVT_12","owner":"acme","number":12,"title":"Roadmap","url":"","closed":false},
  "status":{"id":"","options":null},
  "items":[{"id":"PVTI_1","contentId":"I_1","kind":"issue","repo":"acme/web","number":18,"title":"Cached before sub-issues",
    "url":"","state":"open","draft":false,"reviewDecision":"","status":"","statusOptionId":"","author":"bob",
    "assignees":["alice"],"comments":0,"branches":null,"pullRequests":null,
    "closedAt":"0001-01-01T00:00:00Z","mergedAt":"0001-01-01T00:00:00Z","updatedAt":"0001-01-01T00:00:00Z"}],
  "profile":{"name":"work","host":"github.com","user":"alice","organizations":["acme"]}}]}`)
	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Cached before sub-issues")
	press(tm, "\t")
	lines := detailLines(finalView(t, tm))

	if detailField(lines, "Parent") != "" || detailField(lines, "Sub-issues") != "" {
		t.Errorf("an old cache's item shows a parent or sub-issues: %q", lines)
	}
}

func TestAPullRequestDetailHasNoParentOrSubIssues(t *testing.T) {
	tm := startSubIssues(t, pinnedSystem(t, pinnedConfig))
	press(tm, "2\t")
	view := finalView(t, tm)
	lines := detailLines(view)

	if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "acme/web#21") }) {
		t.Fatalf("the pull request is not in the detail:\n%s", view)
	}
	if detailField(lines, "Parent") != "" || detailField(lines, "Sub-issues") != "" {
		t.Errorf("a pull request shows a parent or sub-issues:\n%s", view)
	}
}
