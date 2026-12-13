package desktop_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// project, repo, and myWork are the Sources the sidebar selects.
func project(ref string) desktop.Source { return desktop.Source{Kind: desktop.SourceProject, Ref: ref} }
func repo(ref string) desktop.Source    { return desktop.Source{Kind: desktop.SourceRepo, Ref: ref} }

var myWork = desktop.Source{Kind: desktop.SourceMyWork}

// sourcesConfig pins the project acme/12 and two repositories: bob/tools,
// which no profile covers, read as the profile saved with it, and acme/api,
// read as work, whose organizations include acme.
const sourcesConfig = `profiles:
  - name: personal
    user: alice
    organizations: [alice-labs]
  - name: work
    user: alice-acme
    organizations: [acme]
pinned:
  - owner: acme
    number: 12
pinned_repos:
  - owner: bob
    name: tools
    profile: work
  - owner: acme
    name: api
`

// apiItems are acme/api's open items as work reads them, most recently
// updated first: #5 is also an item of the pinned project acme/12 (Todo
// there), #40 is alice-acme's outside every project, #41 is nobody's, #42
// is alice-acme's pull request; #3 is closed.
func apiItems() []app.Item {
	at := func(h int) time.Time { return fake.Epoch.Add(-time.Duration(h) * time.Hour) }
	return []app.Item{
		{ContentID: "I_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
			URL: "https://github.com/acme/api/issues/5", State: app.StateOpen, Author: "alice-acme", Assignees: []string{"bob"}, UpdatedAt: at(1)},
		{ContentID: "I_40", Kind: app.KindIssue, Repo: "acme/api", Number: 40, Title: "Retry webhooks",
			URL: "https://github.com/acme/api/issues/40", State: app.StateOpen, Author: "carol", Assignees: []string{"alice-acme"}, UpdatedAt: at(2)},
		{ContentID: "I_41", Kind: app.KindIssue, Repo: "acme/api", Number: 41, Title: "Document the API",
			URL: "https://github.com/acme/api/issues/41", State: app.StateOpen, Author: "carol", UpdatedAt: at(3)},
		{ContentID: "PR_42", Kind: app.KindPullRequest, Repo: "acme/api", Number: 42, Title: "Paginate search",
			URL: "https://github.com/acme/api/pull/42", State: app.StateOpen, Author: "alice-acme", UpdatedAt: at(4)},
		{ContentID: "I_33", Kind: app.KindIssue, Repo: "acme/api", Number: 3, Title: "Old crash",
			URL: "https://github.com/acme/api/issues/3", State: app.StateClosed, Assignees: []string{"alice-acme"}},
	}
}

// toolsIssue is bob/tools#9, alice-acme's: work's My work finds it too.
var toolsIssue = app.Item{ContentID: "I_9", Kind: app.KindIssue, Repo: "bob/tools", Number: 9, Title: "Lint config",
	URL: "https://github.com/bob/tools/issues/9", State: app.StateOpen, Assignees: []string{"alice-acme"}}

// upstreamPR and upstreamIssue are alice's, in oss/tool, which no profile
// covers: only personal's My work finds them.
var (
	upstreamPR = app.Item{ContentID: "PR_8", Kind: app.KindPullRequest, Repo: "oss/tool", Number: 8, Title: "Upstream fix",
		URL: "https://github.com/oss/tool/pull/8", State: app.StateOpen, Author: "alice"}
	upstreamIssue = app.Item{ContentID: "I_88", Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Flaky test",
		URL: "https://github.com/oss/tool/issues/3", State: app.StateOpen, Author: "dave", Assignees: []string{"alice"}}
)

// sourcesGitHub serves acme/12 and the pinned repositories to work, and
// the My work of both profiles: personal finds oss/tool's two items, work
// finds acme/web#18 (an item of acme/12) and bob/tools#9.
func sourcesGitHub() *fake.GitHub {
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-acme", fake.RoadmapBoard("alice-acme"))
	gh.SetRepoItems("github.com", "tok-acme", "acme/api", apiItems()...)
	gh.SetRepoItems("github.com", "tok-acme", "bob/tools", toolsIssue)
	gh.SetMyWork("github.com", "tok-alice", upstreamPR, upstreamIssue)
	login := app.Item{ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
		URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Assignees: []string{"alice-acme"}}
	gh.SetMyWork("github.com", "tok-acme", login, toolsIssue)
	return gh
}

// sourcesService is a refreshed service on sourcesConfig over gh.
func sourcesService(t *testing.T, gh *fake.GitHub) (*desktop.Service, *fake.System) {
	t.Helper()
	_, sys, _ := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", sourcesConfig)
	s := desktop.New(fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, sys
}

func TestSidebarListsThePinnedRepositoriesByOwnerWithTheProfileThatReadsThem(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())

	got, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []desktop.PinnedRepository{
		{Repo: "acme/api", Owner: "acme", Name: "api", Profile: "work"},
		{Repo: "bob/tools", Owner: "bob", Name: "tools", Profile: "work"},
	}
	if !reflect.DeepEqual(got.Repos, want) {
		t.Errorf("Repos = %+v, want %+v", got.Repos, want)
	}
	if len(got.MyWorkProblems) != 0 {
		t.Errorf("MyWorkProblems = %+v, want none", got.MyWorkProblems)
	}
}

// With nothing pinned, the sidebar still has My work and the lists read it.
func TestWithNothingPinnedMyWorkIsStillListed(t *testing.T) {
	_, sys, _ := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", strings.Split(sourcesConfig, "pinned:")[0])
	s := desktop.New(fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(sourcesGitHub())))

	side, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(side.Projects) != 0 || len(side.Repos) != 0 {
		t.Fatalf("Sidebar = %+v, want no pins", side)
	}
	list, err := s.Issues(context.Background(), myWork, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"oss/tool#3", "acme/web#18", "bob/tools#9"}; !reflect.DeepEqual(keys(list.Rows), want) {
		t.Errorf("My work issues = %v, want %v", keys(list.Rows), want)
	}
}

// A pinned repository that fails to load keeps the items it had, and the
// sidebar says why, as a pinned project does.
func TestAPinnedRepositoryThatFailsKeepsItsCachedItemsAndItsError(t *testing.T) {
	_, sys := sourcesService(t, sourcesGitHub()) // caches acme/api
	gh2 := fake.NewGitHub()                      // acme/api is no longer visible to work

	gh2.SetBoard("github.com", "tok-acme", fake.RoadmapBoard("alice-acme"))
	gh2.SetRepoItems("github.com", "tok-acme", "bob/tools", toolsIssue)
	s := desktop.New(fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh2)))

	side, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r := side.Repos[0]; r.Repo != "acme/api" || !strings.Contains(r.Error, "acme/api") || r.Problem == nil {
		t.Errorf("Repos[0] = %+v, want acme/api with its error and problem", r)
	}
	list, err := s.Issues(context.Background(), repo("acme/api"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme/api#5", "acme/api#40", "acme/api#41"}; !reflect.DeepEqual(keys(list.Rows), want) {
		t.Errorf("cached issues = %v, want %v", keys(list.Rows), want)
	}
}

// A pinned repository lists its open issues in the scope; an item that is
// also in a pinned project shows its Status there, the others none.
func TestIssuesOfAPinnedRepository(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())

	mine, err := s.Issues(context.Background(), repo("acme/api"), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme/api#40"}; !reflect.DeepEqual(keys(mine.Rows), want) || mine.Shown != 1 || mine.Total != 3 {
		t.Errorf("mine = %v %d/%d, want %v 1/3", keys(mine.Rows), mine.Shown, mine.Total, want)
	}

	all, err := s.Issues(context.Background(), repo("acme/api"), "acme/web", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme/api#5", "acme/api#40", "acme/api#41"}; !reflect.DeepEqual(keys(all.Rows), want) {
		t.Fatalf("all = %v, want %v", keys(all.Rows), want)
	}
	if all.Source != repo("acme/api") || all.Repo != "" || all.Cut != "" {
		t.Errorf("list = source %+v repo %q cut %q, want acme/api, no narrowing, no cut", all.Source, all.Repo, all.Cut)
	}
	if r := all.Rows[0]; r.Project != "acme/12" || r.Status != "Todo" || r.StatusGroup != "up_next" {
		t.Errorf("acme/api#5 = %+v, want its Status in acme/12", r)
	}
	if r := all.Rows[2]; r.Project != "" || r.Status != "" || r.Profile != "" {
		t.Errorf("acme/api#41 = %+v, want no project", r)
	}
	if got := all.StatusFields["acme/12"].Options; !reflect.DeepEqual(got, []string{"Todo", "In Progress", "Done"}) {
		t.Errorf("StatusFields[acme/12] = %v, want the project's options", got)
	}
	if !reflect.DeepEqual(all.Repositories, []string{"acme/api"}) {
		t.Errorf("Repositories = %v, want only acme/api", all.Repositories)
	}
}

func TestPullRequestsOfAPinnedRepository(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())

	got, err := s.PullRequests(context.Background(), repo("acme/api"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Rows) != 1 || got.Rows[0].Ref != "acme/api#42" || got.Rows[0].InProject || got.Rows[0].Project != "" {
		t.Errorf("rows = %+v, want acme/api#42 outside every project", got.Rows)
	}
	if got.Shown != 1 || got.Total != 1 {
		t.Errorf("shown %d/%d, want 1/1", got.Shown, got.Total)
	}
}

// A repository with more open issues than its board holds says how many it
// lists of how many, as the TUI's heading does.
func TestAPinnedRepositorySaysWhenItsListWasCut(t *testing.T) {
	gh := sourcesGitHub()
	items := apiItems()
	for i := range 1234 {
		items = append(items, app.Item{ContentID: fmt.Sprintf("I_%d", 1000+i), Kind: app.KindIssue, Repo: "acme/api", Number: 1000 + i,
			Title: fmt.Sprintf("Issue %d", 1000+i), State: app.StateOpen, UpdatedAt: fake.Epoch.Add(-time.Duration(i) * time.Minute)})
	}
	gh.SetRepoItems("github.com", "tok-acme", "acme/api", items...)
	s, _ := sourcesService(t, gh)

	issues, err := s.Issues(context.Background(), repo("acme/api"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	pulls, err := s.PullRequests(context.Background(), repo("acme/api"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if issues.Cut != "100 of 1.2k" || pulls.Cut != "" {
		t.Errorf("cuts = %q, %q; want \"100 of 1.2k\" and none", issues.Cut, pulls.Cut)
	}
}

// My work lists every profile's open items once, flat, always in the mine
// scope, each with the profile it is read as; an item of a pinned project
// shows its Status there.
func TestMyWorkListsEveryProfilesOpenItemsWithTheirProfile(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())

	issues, err := s.Issues(context.Background(), myWork, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"oss/tool#3", "acme/web#18", "bob/tools#9"}; !reflect.DeepEqual(keys(issues.Rows), want) {
		t.Fatalf("issues = %v, want %v", keys(issues.Rows), want)
	}
	if issues.All || issues.Shown != 3 || issues.Total != 3 || issues.Source != myWork {
		t.Errorf("list = all %v %d/%d source %+v, want mine 3/3 of My work", issues.All, issues.Shown, issues.Total, issues.Source)
	}
	want := desktop.IssueRow{Ref: "oss/tool#3", Repo: "oss/tool", Number: 3, Title: "Flaky test", URL: "https://github.com/oss/tool/issues/3",
		State: "open", Profile: "personal", Assignees: []string{"alice"}, Labels: []desktop.Label{}, Up: -1}
	if !reflect.DeepEqual(issues.Rows[0], want) {
		t.Errorf("row = %+v\nwant  %+v", issues.Rows[0], want)
	}
	if r := issues.Rows[1]; r.Project != "acme/12" || r.Status != "In Progress" || r.Profile != "work" {
		t.Errorf("acme/web#18 = %+v, want its Status in acme/12, read as work", r)
	}
	if len(issues.Repositories) != 0 {
		t.Errorf("Repositories = %v, want none: My work creates nothing", issues.Repositories)
	}

	pulls, err := s.PullRequests(context.Background(), myWork, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(pulls.Rows) != 1 || pulls.Rows[0].Ref != "oss/tool#8" || pulls.Rows[0].Profile != "personal" || pulls.All {
		t.Errorf("pulls = %+v, want oss/tool#8 read as personal, mine", pulls)
	}
}

func TestDetailOfItemsOutsideAPinnedProject(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())
	ctx := context.Background()

	outside, err := s.Detail(ctx, repo("acme/api"), "acme/api#41")
	if err != nil {
		t.Fatal(err)
	}
	if outside.InProject || outside.Project != "" || outside.ProjectTitle != "" || outside.Profile != "" || outside.Title != "Document the API" {
		t.Errorf("acme/api#41 = %+v, want not in project", outside)
	}

	inside, err := s.Detail(ctx, repo("acme/api"), "acme/api#5")
	if err != nil {
		t.Fatal(err)
	}
	if !inside.InProject || inside.Project != "acme/12" || inside.ProjectTitle != "Roadmap" || inside.Status != "Todo" {
		t.Errorf("acme/api#5 = %+v, want its Status in acme/12", inside)
	}

	found, err := s.Detail(ctx, myWork, "oss/tool#8")
	if err != nil {
		t.Fatal(err)
	}
	if found.InProject || found.Project != "" || found.Profile != "personal" || found.Kind != "pull_request" {
		t.Errorf("oss/tool#8 = %+v, want not in project, read as personal", found)
	}
}

// Writes on an item whose owner no profile covers act as the acting
// profile: the pinned repository's saved profile, or the profile whose My
// work found it, never the active gh account (alice).
func TestWritesOutsideAPinnedProjectActAsTheActingProfile(t *testing.T) {
	gh := sourcesGitHub()
	gh.SetConversation("github.com", "tok-alice", "oss/tool", 8, app.Conversation{Kind: app.KindPullRequest, Title: "Upstream fix"})
	s, _ := sourcesService(t, gh)
	ctx := context.Background()

	if _, err := s.Comment(ctx, repo("bob/tools"), "bob/tools#9", "On it"); err != nil {
		t.Fatal(err)
	}
	if out, err := s.Assign(ctx, myWork, "oss/tool#3"); err != nil || !strings.Contains(out, "already assigned to alice") {
		t.Errorf("Assign = %q, %v; want alice, the user of personal, already assigned", out, err)
	}
	if _, err := s.Comment(ctx, myWork, "oss/tool#8", "Rebased"); err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(ctx, myWork, "oss/tool#8")
	if err != nil || conv.Title != "Upstream fix" {
		t.Errorf("Conversation = %+v, %v; want it read as personal", conv, err)
	}

	want := []string{"tok-acme AddComment I_9 \"On it\"", "tok-alice AddComment PR_8 \"Rebased\""}
	if got := gh.Mutations(); !reflect.DeepEqual(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	list, err := s.Issues(ctx, repo("bob/tools"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Detail(ctx, repo("bob/tools"), "bob/tools#9"); d.Comments != 1 || len(list.Rows) != 1 {
		t.Errorf("after commenting, bob/tools#9 has %d comments, want 1 at once", d.Comments)
	}
	if copies, err := s.CopyTargets(ctx, repo("acme/api"), "acme/api#41"); err != nil || len(copies) != 3 {
		t.Errorf("CopyTargets = %+v, %v; want URL, Reference, Repo, and no Project", copies, err)
	}
}

// An item of a pinned repository that is also in a pinned project changes
// its Status there, and the repository's list shows it at once.
func TestAStatusSetInAPinnedProjectShowsInThePinnedRepository(t *testing.T) {
	s, _ := sourcesService(t, sourcesGitHub())
	ctx := context.Background()

	if _, err := s.SetStatus(ctx, "acme/12", "acme/api#5", "Done"); err != nil {
		t.Fatal(err)
	}

	list, err := s.Issues(ctx, repo("acme/api"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if r := list.Rows[0]; r.Ref != "acme/api#5" || r.Status != "Done" {
		t.Errorf("row = %+v, want acme/api#5 Done", r)
	}
}

// New issue in a pinned repository: the repository is fixed, there is no
// Status, it is created as the profile that reads the repository, assigned
// to its user, and listed at once outside every project.
func TestCreateIssueInAPinnedRepository(t *testing.T) {
	gh := sourcesGitHub()
	s, _ := sourcesService(t, gh)
	ctx := context.Background()

	if _, err := s.CreateIssue(ctx, repo("bob/tools"), desktop.NewIssue{Title: "Pin the linter", Status: "Todo"}); err == nil {
		t.Fatal("CreateIssue with a Status in a pinned repository succeeded, want it refused")
	}
	got, err := s.CreateIssue(ctx, repo("bob/tools"), desktop.NewIssue{Repo: "acme/web", Title: "Pin the linter", Body: "v2"})
	if err != nil {
		t.Fatal(err)
	}

	if got.Ref != "bob/tools#100" || !got.Mine || got.Problem != "" || got.Message != "Created bob/tools#100 https://github.com/bob/tools/issues/100" {
		t.Errorf("Created = %+v", got)
	}
	if m := gh.Mutations(); !reflect.DeepEqual(m, []string{"tok-acme CreateIssue bob/tools"}) {
		t.Errorf("mutations = %q, want one CreateIssue as work", m)
	}
	list, err := s.Issues(ctx, repo("bob/tools"), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bob/tools#9", "bob/tools#100"}; !reflect.DeepEqual(keys(list.Rows), want) || list.Rows[1].Project != "" {
		t.Errorf("issues = %+v, want the new one listed outside every project", list.Rows)
	}
}

func TestCreateIssueInMyWorkAsksForAProject(t *testing.T) {
	gh := sourcesGitHub()
	s, _ := sourcesService(t, gh)

	_, err := s.CreateIssue(context.Background(), myWork, desktop.NewIssue{Repo: "oss/tool", Title: "Nope"})

	if err == nil || !strings.Contains(err.Error(), "select a project first") {
		t.Errorf("err = %v, want select a project first", err)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

// A failed My work search keeps what My work last found, and the sidebar
// says why; before any search lands, My work's lists say so.
func TestAFailedMyWorkSearchIsInTheSidebarAndTheLists(t *testing.T) {
	gh := sourcesGitHub()
	gh.FailMyWork("github.com", "tok-alice", errors.New("search is down"))
	gh.FailMyWork("github.com", "tok-acme", errors.New("search is down"))
	s, _ := sourcesService(t, gh)

	side, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(side.MyWorkProblems) != 2 || !strings.Contains(side.MyWorkProblems[0].Message, "My work of profile personal") {
		t.Errorf("MyWorkProblems = %+v, want one per profile, personal first", side.MyWorkProblems)
	}
	if _, err := s.Issues(context.Background(), myWork, "", false); err == nil || !strings.Contains(err.Error(), "search is down") {
		t.Errorf("Issues of My work = %v, want it not read yet, with the search's error", err)
	}
}
