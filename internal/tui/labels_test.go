package tui_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// startLabels starts the TUI with acme/12 as fake.LabelsBoard for alice
// and waits for the startup refresh, on the Issues tab.
func startLabels(t *testing.T, sys *fake.System) *teatest.TestModel {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.LabelsBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm
}

// lineWith is the line of view that contains s, or "" when none does.
func lineWith(view, s string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}

// requireRow requires the row of view that contains start to show labels
// after it.
func requireRow(t *testing.T, view, start, labels string) {
	t.Helper()
	row := lineWith(view, start)
	if i := strings.Index(row, start); i < 0 || !strings.Contains(row[i+len(start):], labels) {
		t.Errorf("row %q lacks %q after it:\n%s", start, labels, view)
	}
}

// The Issues and PRs lists show each item's Labels in a column of their
// own after the title, lined up from row to row, related pull requests
// included.
func TestTheListsShowLabelsInTheirOwnColumn(t *testing.T) {
	t.Run("Issues", func(t *testing.T) {
		tm := startLabels(t, pinnedSystem(t, pinnedConfig))
		view := finalView(t, tm)
		requireRow(t, view, "#18  Fix login", "  ● bug ● good first issue")
		if row := lineWith(view, "#2   Login audit log"); strings.Contains(row, "●") {
			t.Errorf("#2 has no Labels but shows %q", row)
		}
	})
	t.Run("PRs", func(t *testing.T) {
		tm := startLabels(t, pinnedSystem(t, pinnedConfig))
		tm.Send(tea.WindowSizeMsg{Width: 140, Height: 24})
		press(tm, "\r2m")
		view := finalView(t, tm)
		requireRow(t, view, "#21  Fix login redirect", "  ● bug")
		requireRow(t, view, "#40  Fix login cookie", "  ● security")
		at := func(row string) int { return ansi.StringWidth(row[:strings.Index(row, "●")]) }
		if a, b := at(lineWith(view, "#21 ")), at(lineWith(view, "#40 ")); a != b {
			t.Errorf("the Labels start at column %d on #21 and %d on #40:\n%s", a, b, view)
		}
	})
}

// The detail lists every Label, or "—" when the item has none.
func TestTheDetailShowsLabels(t *testing.T) {
	for _, tc := range []struct{ name, keys, want string }{
		{"Labelled", "l", "● bug, ● good first issue"},
		{"None", "lj", "—"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startLabels(t, pinnedSystem(t, pinnedConfig))
			press(tm, tc.keys)
			view := finalView(t, tm)
			if got := detailField(detailLines(view), "Labels"); got != tc.want {
				t.Errorf("Labels = %q, want %q\n%s", got, tc.want, view)
			}
		})
	}
}

// Typing a Label name in the filter keeps the items with that Label, in
// any case.
func TestTheFilterMatchesLabelNames(t *testing.T) {
	tm := startLabels(t, pinnedSystem(t, pinnedConfig))
	press(tm, "l/FIRST\r")
	view := finalView(t, tm)
	requireRow(t, view, "#18  Fix login", "● bug ● good first issue")
	requireAbsent(t, view, "Rate limit search")
}

// Today's rows show no Labels.
func TestTodayRowsShowNoLabels(t *testing.T) {
	tm := startLabels(t, pinnedSystem(t, pinnedConfig))
	press(tm, "3")
	waitText(t, tm, "Today · since")
	view := finalView(t, tm)
	if row := lineWith(view, "acme/web#18  Fix login"); row == "" || strings.Contains(row, "●") {
		t.Errorf("Today's row for acme/web#18 = %q, want one without Labels:\n%s", row, view)
	}
}

// My work and pinned repository items carry their Labels.
func TestMyWorkAndPinnedRepositoryItemsShowLabels(t *testing.T) {
	docs := []app.Label{{Name: "docs", Color: "0075ca"}}
	t.Run("MyWork", func(t *testing.T) {
		gh := myWorkGitHub()
		gh.SetMyWork("github.com", "tok-alicia", app.Item{ContentID: "I_8", Kind: app.KindIssue, Repo: "oss/lib", Number: 8,
			Title: "Write a guide", URL: "https://github.com/oss/lib/issues/8", State: app.StateOpen, Assignees: []string{"alicia"},
			Labels: docs, UpdatedAt: fake.Epoch.Add(-time.Hour)})
		tm := newModel(t, fake.NewApp(t, fake.WithSystem(myWorkSystem(t, myWorkProfiles)), fake.WithGitHub(gh)))
		waitText(t, tm, "Updated 09:00")
		requireRow(t, finalView(t, tm), "#8   Write a guide", "● docs")
	})
	t.Run("PinnedRepository", func(t *testing.T) {
		gh := reposGitHub()
		items := apiItems()
		items[1].Labels = docs // #40, alice's
		gh.SetRepoItems("github.com", "tok-alice", "acme/api", items...)
		tm := startRepos(t, gh)
		press(tm, selectAPI)
		waitText(t, tm, "Retry webhooks")
		requireRow(t, finalView(t, tm), "#40  Retry webhooks", "● docs")
	})
}

// A cache written before Labels were kept still loads, with none.
func TestACacheWithoutLabelsStillLoads(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"version":1,"boards":[{
  "project":{"id":"PVT_12","owner":"acme","number":12,"title":"Roadmap","url":"","closed":false},
  "status":{"id":"","options":null},
  "items":[{"id":"PVTI_1","contentId":"I_1","kind":"issue","repo":"acme/web","number":18,"title":"Fix login",
    "url":"","state":"open","draft":false,"reviewDecision":"","status":"","statusOptionId":"","author":"bob","assignees":["alice"],
    "comments":0,"branches":null,"pullRequests":null,"closedAt":"0001-01-01T00:00:00Z","mergedAt":"0001-01-01T00:00:00Z",
    "updatedAt":"0001-01-01T00:00:00Z","subIssues":{"completed":0,"total":0}}],
  "profile":{"name":"work","host":"github.com","user":"alice","organizations":["acme"]}}]}`)
	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	press(tm, "l")
	view := finalView(t, tm)
	if got := detailField(detailLines(view), "Labels"); got != "—" {
		t.Errorf("Labels = %q, want —\n%s", got, view)
	}
	requireAbsent(t, view, "●")
}

// The cached snapshot carries Labels, so the next launch shows them before
// GitHub answers.
func TestTheCachedSnapshotKeepsLabels(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	first := startLabels(t, sys) // its startup refresh writes the cache
	first.Type("q")
	first.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	requireRow(t, finalView(t, tm), "#18  Fix login", "● bug ● good first issue")
}
