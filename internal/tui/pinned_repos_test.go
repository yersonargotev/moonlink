package tui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// reposConfig is pinnedConfig with two pinned repositories: acme/api, read
// as work (whose organizations include acme), and bob/tools, which no
// profile covers, read as the profile saved with it.
const reposConfig = pinnedConfig + `pinned_repos:
  - owner: bob
    name: tools
    profile: work
  - owner: acme
    name: api
`

// apiItems are acme/api's issues and pull requests as alice reads them:
// #5 is also an item of the pinned project acme/12 (Roadmap, Status Todo
// there), #40 is assigned to alice outside every project, #41 is nobody's,
// #42 is alice's pull request, and #3 is closed.
func apiItems() []app.Item {
	return []app.Item{
		{ContentID: "I_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
			URL: "https://github.com/acme/api/issues/5", State: app.StateOpen, Author: "alice", Assignees: []string{"bob"},
			UpdatedAt: fake.Epoch.Add(-3 * 24 * time.Hour)},
		{ContentID: "I_40", Kind: app.KindIssue, Repo: "acme/api", Number: 40, Title: "Retry webhooks",
			URL: "https://github.com/acme/api/issues/40", State: app.StateOpen, Author: "carol", Assignees: []string{"alice"},
			UpdatedAt: fake.Epoch.Add(-2 * time.Hour)},
		{ContentID: "I_41", Kind: app.KindIssue, Repo: "acme/api", Number: 41, Title: "Document the API",
			URL: "https://github.com/acme/api/issues/41", State: app.StateOpen, Author: "carol",
			UpdatedAt: fake.Epoch.Add(-24 * time.Hour)},
		{ContentID: "PR_42", Kind: app.KindPullRequest, Repo: "acme/api", Number: 42, Title: "Paginate search",
			URL: "https://github.com/acme/api/pull/42", State: app.StateOpen, Author: "alice",
			UpdatedAt: fake.Epoch.Add(-time.Hour)},
		{ContentID: "I_3", Kind: app.KindIssue, Repo: "acme/api", Number: 3, Title: "Old crash",
			URL: "https://github.com/acme/api/issues/3", State: app.StateClosed, Assignees: []string{"alice"}},
	}
}

// reposGitHub is boardsGitHub serving acme/api and bob/tools to alice.
func reposGitHub() *fake.GitHub {
	gh := boardsGitHub()
	gh.SetRepoItems("github.com", "tok-alice", "acme/api", apiItems()...)
	gh.SetRepoItems("github.com", "tok-alice", "bob/tools", app.Item{ContentID: "I_9", Kind: app.KindIssue, Repo: "bob/tools",
		Number: 9, Title: "Lint config", URL: "https://github.com/bob/tools/issues/9", State: app.StateOpen, Assignees: []string{"alice"}})
	return gh
}

// startRepos starts the TUI on reposConfig over gh and waits for the first
// refresh.
func startRepos(t *testing.T, gh *fake.GitHub) *teatest.TestModel {
	t.Helper()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, reposConfig)), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	return tm
}

// selectAPI moves the sidebar cursor past the projects (Roadmap with its
// two project repositories, Platform, Reading list) to acme/api, the first
// pinned repository, and selects it.
const selectAPI = "jjjjj\r"

// The Repositories section follows the pinned projects, its repositories
// grouped by owner and named without it.
func TestPinnedRepositoriesFollowThePinnedProjectsInTheSidebar(t *testing.T) {
	quitAndGolden(t, startRepos(t, reposGitHub()))
}

// Selecting a pinned repository lists its open issues, here in the mine
// scope: the closed one and those not alice's are left out.
func TestSelectingAPinnedRepositoryListsItsOpenItems(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI)
	waitText(t, tm, "Retry webhooks")
	quitAndGolden(t, tm)
}

// m shows the whole repository: #5, also an item of the pinned project
// acme/12, with its Status there, and those that are nobody's.
func TestMSwitchesMineAndAllInAPinnedRepository(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI+"m")
	waitText(t, tm, "Document the API")
	quitAndGolden(t, tm)
}

// An item of a pinned project keeps its Status, Project, and s; the
// others say they are not in a project and do not offer s.
func TestAPinnedRepositoryItemInAPinnedProjectKeepsItsStatus(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI+"mjj")
	waitText(t, tm, "s status")
	quitAndGolden(t, tm)
}

func TestAPinnedRepositoryListsItsOpenPullRequests(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI+"2")
	waitText(t, tm, "Paginate search")
	quitAndGolden(t, tm)
}

// A repository with more open issues than its board holds says how many
// the list shows of how many.
func TestPinnedRepositoryHeadingSaysWhenTheListWasCut(t *testing.T) {
	gh := reposGitHub()
	items := apiItems()
	for i := range 1234 {
		items = append(items, app.Item{ContentID: fmt.Sprintf("I_%d", 1000+i), Kind: app.KindIssue, Repo: "acme/api", Number: 1000 + i,
			Title: fmt.Sprintf("Issue %d", 1000+i), State: app.StateOpen, UpdatedAt: fake.Epoch.Add(-time.Duration(i) * time.Minute)})
	}
	gh.SetRepoItems("github.com", "tok-alice", "acme/api", items...)
	tm := startRepos(t, gh)
	press(tm, selectAPI+"m")
	waitText(t, tm, "Issues · acme/api · 100 of 1.2k")
	press(tm, "2") // its one open pull request is all there is
	view := finalView(t, tm)
	if !strings.Contains(view, "PRs · acme/api ") || strings.Contains(view, " of ") {
		t.Errorf("the PRs heading says it was cut:\n%s", view)
	}
}

// An issue created in a cut repository shows in the list, but the heading
// still counts what GitHub returned, out of the repository's open issues.
func TestCreatingAnIssueInACutRepositoryKeepsTheHeadingsCount(t *testing.T) {
	gh := reposGitHub()
	items := apiItems()
	for i := range 1234 {
		items = append(items, app.Item{ContentID: fmt.Sprintf("I_%d", 1000+i), Kind: app.KindIssue, Repo: "acme/api", Number: 1000 + i,
			Title: fmt.Sprintf("Issue %d", 1000+i), State: app.StateOpen, UpdatedAt: fake.Epoch.Add(-time.Duration(i) * time.Minute)})
	}
	gh.SetRepoItems("github.com", "tok-alice", "acme/api", items...)
	tm := startRepos(t, gh)
	press(tm, selectAPI+"m")
	waitText(t, tm, "Issues · acme/api · 100 of 1.2k")
	press(tm, "n\tRotate keys")
	ctrlS(tm)
	waitText(t, tm, "Created acme/api#")
	if view := finalView(t, tm); !strings.Contains(view, "Issues · acme/api · 100 of 1.2k") {
		t.Errorf("the heading should count what GitHub returned:\n%s", view)
	}
}

// On the next launch the pinned repository's items are on screen while
// GitHub has not answered yet.
func TestStartsWithTheCachedPinnedRepositoriesWhileRefreshing(t *testing.T) {
	sys := pinnedSystem(t, reposConfig)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(reposGitHub())))
	waitText(t, tm, "Updated 09:00")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm = newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Refreshing")
	press(tm, selectAPI)
	waitText(t, tm, "Retry webhooks")
}

// Pinning a repository leaves Today as it was: alice's #40 there, in no
// project, is not part of it.
func TestTodayIsUnchangedByPinningARepository(t *testing.T) {
	today := func(config string) string {
		tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, config)), fake.WithGitHub(reposGitHub())))
		waitText(t, tm, "Updated 09:00")
		press(tm, "3")
		waitText(t, tm, "Today · since")
		return listPane(finalView(t, tm))
	}
	if with, without := today(reposConfig), today(pinnedConfig); with != without {
		t.Errorf("Today with pinned repositories:\n%s\nwithout:\n%s", with, without)
	}
}

// listPane is the part of each line of view right of the sidebar, which
// is 28 cells wide.
func listPane(view string) string {
	var out []string
	for _, l := range strings.Split(view, "\n") {
		if r := []rune(l); len(r) > 28 {
			l = string(r[28:])
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// On a pinned repository the sidebar offers to select it and copy its
// link; y copies its URL.
func TestTheSidebarCopiesAPinnedRepositorysLink(t *testing.T) {
	sys := pinnedSystem(t, reposConfig)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(reposGitHub())))
	waitText(t, tm, "Updated 09:00")
	press(tm, "jjjjj")
	waitText(t, tm, "y copy repo link")
	press(tm, "y")
	waitText(t, tm, "Copied https://github.com/acme/api")
	quitAndGolden(t, tm)
}

// L links repositories to a project, which a pinned repository is not.
func TestLinkReposNeedsAProject(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI+"L")
	waitText(t, tm, "Select a project first")
}

// n in a pinned repository opens the form for an issue in that
// repository: no other repository to choose and no Status, which only a
// project item has.
func TestNInAPinnedRepositoryOpensTheNewIssueFormForIt(t *testing.T) {
	tm := startRepos(t, reposGitHub())
	press(tm, selectAPI+"n")
	waitText(t, tm, "New issue · acme/api")
	ctrlCAndGolden(t, tm)
}

// The issue is created in the repository as the profile that reads it,
// assigned to its user, and is listed and highlighted at once.
func TestSubmittingTheFormInAPinnedRepositoryCreatesTheIssueThere(t *testing.T) {
	gh := reposGitHub()
	tm := startRepos(t, gh)
	press(tm, selectAPI+"n\tRotate keys\tEvery 90 days.")
	ctrlS(tm)
	waitText(t, tm, "Created acme/api#100")

	if got, want := gh.Mutations(), []string{"tok-alice CreateIssue acme/api"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	if body := gh.IssueBody("acme/api", 100); body != "Every 90 days." {
		t.Errorf("issue body = %q", body)
	}
	quitAndGolden(t, tm)
}
