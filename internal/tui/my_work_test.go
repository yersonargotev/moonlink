package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// myWorkProfiles are two profiles: work (alice, organization acme) and
// home (alicia, whose owners are only her own login).
const myWorkProfiles = `profiles:
  - name: work
    user: alice
    organizations: [acme]
  - name: home
    user: alicia
`

// myWorkPinned is myWorkProfiles with pinnedConfig's pinned projects.
var myWorkPinned = myWorkProfiles + pinnedConfig[strings.Index(pinnedConfig, "pinned:"):]

// myWorkSystem is a fake System with config and the gh tokens of alice
// (tok-alice) and alicia (tok-alicia).
func myWorkSystem(t *testing.T, config string) *fake.System {
	t.Helper()
	sys := pinnedSystem(t, config)
	sys.Respond("gh auth token -u alicia --hostname github.com", fake.Response{Stdout: []byte("tok-alicia\n")})
	return sys
}

// myWorkGitHub is boardsGitHub with the My work searches of both profiles:
// work finds acme/web#18 (also in the pinned project acme/12), acme/api#40,
// a closed issue, and oss/tool#7 (a review request); home finds
// oss/lib#9, alicia's pull request in a repository outside every profile,
// and oss/tool#7 again.
func myWorkGitHub() *fake.GitHub {
	gh := boardsGitHub()
	fixLogin := roadmapBoard().Items[0]
	fixLogin.ID, fixLogin.Status, fixLogin.StatusOptionID = "", "", ""
	review := app.Item{ContentID: "PR_77", Kind: app.KindPullRequest, Repo: "oss/tool", Number: 7, Title: "Speed up the lexer",
		URL: "https://github.com/oss/tool/pull/7", State: app.StateOpen, Author: "bob", ReviewRequests: []string{"alice", "alicia"},
		UpdatedAt: fake.Epoch.Add(-3 * time.Hour)}
	gh.SetMyWork("github.com", "tok-alice",
		fixLogin,
		app.Item{ContentID: "I_40", Kind: app.KindIssue, Repo: "acme/api", Number: 40, Title: "Retry webhooks",
			URL: "https://github.com/acme/api/issues/40", State: app.StateOpen, Author: "carol", Assignees: []string{"alice"},
			UpdatedAt: fake.Epoch.Add(-2 * time.Hour)},
		app.Item{ContentID: "I_39", Kind: app.KindIssue, Repo: "acme/api", Number: 39, Title: "Old crash",
			URL: "https://github.com/acme/api/issues/39", State: app.StateClosed, Assignees: []string{"alice"}, ClosedAt: fake.Epoch.Add(-time.Hour)},
		review)
	gh.SetMyWork("github.com", "tok-alicia",
		app.Item{ContentID: "PR_9", Kind: app.KindPullRequest, Repo: "oss/lib", Number: 9, Title: "Faster parser",
			URL: "https://github.com/oss/lib/pull/9", State: app.StateOpen, Author: "alicia", UpdatedAt: fake.Epoch.Add(-time.Hour)},
		review)
	return gh
}

// startMyWork starts the TUI on config over myWorkGitHub and waits for the
// first refresh.
func startMyWork(t *testing.T, config string) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	gh := myWorkGitHub()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(myWorkSystem(t, config)), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm, gh
}

// My work is the first sidebar entry, above the pinned projects, whose
// first one is still current at startup.
func TestMyWorkIsTheFirstSidebarEntry(t *testing.T) {
	tm, _ := startMyWork(t, myWorkPinned)
	quitAndGolden(t, tm)
}

// With no pinned project the TUI opens on My work: its open issues, of
// every profile, each with the profile it was read as.
func TestOpensOnMyWorkWithoutPinnedProjects(t *testing.T) {
	tm, _ := startMyWork(t, myWorkProfiles)
	quitAndGolden(t, tm)
}

// My work's PRs tab lists the open pull requests of every profile, one
// found by both profiles once.
func TestMyWorkListsThePullRequestsOfEveryProfileOnce(t *testing.T) {
	tm, _ := startMyWork(t, myWorkProfiles)
	press(tm, "2")
	waitText(t, tm, "Faster parser")
	quitAndGolden(t, tm)
}

// In My work m and n are not offered, in the footer or the full help, and
// do nothing; in a project they are offered as before.
func TestMAndNAreNotOfferedInMyWork(t *testing.T) {
	tm, _ := startMyWork(t, myWorkPinned)
	press(tm, "k")
	waitText(t, tm, "› My work")
	press(tm, "\rmn")
	view := finalView(t, tm)
	if !strings.Contains(view, "[mine 2/2]") || strings.Contains(view, "mine/all") || strings.Contains(view, "New issue") {
		t.Errorf("My work offers m, or m or n acted:\n%s", view)
	}

	tm, _ = startMyWork(t, myWorkPinned)
	press(tm, "k\r?")
	view = finalView(t, tm)
	for _, offered := range []string{"mine/all", "new issue", "link repos"} {
		if strings.Contains(view, offered) {
			t.Errorf("My work's help offers %q:\n%s", offered, view)
		}
	}

	tm, _ = startMyWork(t, myWorkPinned)
	press(tm, "l?")
	view = finalView(t, tm)
	for _, offered := range []string{"mine/all", "new issue"} {
		if !strings.Contains(view, offered) {
			t.Errorf("a project does not offer %q:\n%s", offered, view)
		}
	}
}

// A My work item in no pinned project says so in the detail, does not
// offer s, and s says why; one in a pinned project is that project's item,
// with its Status and s.
func TestMyWorkItemsOutsidePinnedProjectsHaveNoStatus(t *testing.T) {
	tm, _ := startMyWork(t, myWorkPinned)
	press(tm, "k\r2s")
	waitText(t, tm, "oss/tool#7 is not in a pinned project, so it has no Status")
	view := finalView(t, tm)
	if !strings.Contains(view, "not in project") || strings.Contains(view, "s status") {
		t.Errorf("want not in project and no s:\n%s", view)
	}

	tm, _ = startMyWork(t, myWorkPinned)
	press(tm, "k\r")
	waitText(t, tm, "s status")
	quitAndGolden(t, tm)
}

// a and c on an item of a repository outside every profile run as the
// profile whose My work found it, with its token.
func TestAssignAndCommentInMyWorkActAsTheProfileThatFoundTheItem(t *testing.T) {
	tm, gh := startMyWork(t, myWorkProfiles)
	press(tm, "2lja") // oss/lib#9, found by home only
	waitText(t, tm, "Assigned alicia to oss/lib#9")
	press(tm, "cThanks")
	ctrlS(tm)
	waitText(t, tm, "Commented on oss/lib#9")
	want := []string{"tok-alicia AddAssignee PR_9 alicia", `tok-alicia AddComment PR_9 "Thanks"`}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	quitAndGolden(t, tm)
}

// Today lists the pinned projects and My work together, an item in both
// once, as the project's item.
func TestTodayIncludesMyWorkOnce(t *testing.T) {
	tm, _ := startMyWork(t, myWorkPinned)
	press(tm, "3")
	waitText(t, tm, "Speed up the lexer")
	quitAndGolden(t, tm)
}

// On the next launch My work's items are on screen while the searches
// have not answered yet.
func TestStartsWithTheCachedMyWorkWhileRefreshing(t *testing.T) {
	sys := myWorkSystem(t, myWorkProfiles)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(myWorkGitHub())))
	waitText(t, tm, "Updated 09:00")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldMyWork())
	tm = newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Refreshing")
	quitAndGolden(t, tm)
}
