package cli_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// workListed is what a My work test reads of a listed item.
type workListed struct {
	Key       string `json:"key"`
	Project   string `json:"project"`
	Status    string `json:"status"`
	Profile   string `json:"profile"`
	InProject bool   `json:"inProject"`
}

// listMyWorkApp is acrossMachine with the My work of both profiles
// scripted as search returns it.
func listMyWorkApp(t *testing.T, personal, work []app.Item) *app.App {
	t.Helper()
	sys, gh := acrossMachine(t)
	gh.SetMyWork("github.com", "tok-alice", personal...)
	gh.SetMyWork("github.com", "tok-acme", work...)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// Without --project, issue list adds the My work items of every profile
// that no listed project has, after the project items, each read as the
// profile whose search found it, with no project and no Status.
func TestIssueListWithoutProjectAddsMyWork(t *testing.T) {
	personal := []app.Item{
		{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen, Assignees: []string{"alice"}},
	}
	work := []app.Item{
		// acme/web#18 is also an item of acme/12: listed once, as the project's.
		{Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 60, Title: "No project", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		// A pull request is not an issue.
		{Kind: app.KindPullRequest, Repo: "acme/api", Number: 61, Title: "Mine", State: app.StateOpen, Author: "alice-acme"},
	}

	got := itemsJSONAs[workListed](t, listMyWorkApp(t, personal, work), "issue", "list")

	want := []workListed{
		{Key: "alice-labs/bot#3", Project: "alice-labs/1", Status: "Cooking", Profile: "personal", InProject: true},
		{Key: "alice-labs/bot#4", Project: "alice-labs/1", Status: "Queued", Profile: "personal", InProject: true},
		{Key: "acme/web#18", Project: "acme/12", Status: "In Progress", Profile: "work", InProject: true},
		{Key: "oss/tool#3", Profile: "personal"},
		{Key: "acme/api#60", Profile: "work"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issue list =\n%+v\nwant\n%+v", got, want)
	}
}

// Without --project, pr list adds My work pull requests too, once: one a
// project lists as a related pull request stays under that project. The
// table prints "-" for the project of an item in no project.
func TestPRListWithoutProjectAddsMyWorkOnce(t *testing.T) {
	work := []app.Item{
		// acme/web#40 is a related pull request of acme/12.
		{Kind: app.KindPullRequest, Repo: "acme/web", Number: 40, Title: "Fix login cookie", State: app.StateOpen, Author: "alice-acme"},
		{Kind: app.KindPullRequest, Repo: "lib/core", Number: 7, Title: "Review me", State: app.StateOpen, Author: "bob",
			ReviewRequests: []string{"alice-acme"}},
	}
	// The personal profile finds lib/core#7 too, by another role.
	personal := []app.Item{
		{Kind: app.KindPullRequest, Repo: "lib/core", Number: 7, Title: "Review me", State: app.StateOpen, Author: "bob",
			Assignees: []string{"alice"}, ReviewRequests: []string{"alice-acme"}},
	}
	a := listMyWorkApp(t, personal, work)

	want := []workListed{
		{Key: "acme/infra#2", Project: "acme/3", Profile: "work", InProject: true},
		{Key: "acme/web#21", Project: "acme/12", Profile: "work", InProject: true},
		{Key: "acme/web#22", Project: "acme/12", Status: "In Progress", Profile: "work", InProject: true},
		{Key: "acme/web#40", Project: "acme/12", Profile: "work"},
		{Key: "lib/core#7", Profile: "personal"},
	}
	if got := itemsJSONAs[workListed](t, a, "pr", "list"); !reflect.DeepEqual(got, want) {
		t.Errorf("pr list =\n%+v\nwant\n%+v", got, want)
	}

	code, out, errOut := runApp(t, a, "pr", "list")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	wantTable := "PROJECT  KEY           TITLE               STATE  REVIEW  STATUS\n" +
		"acme/3   acme/infra#2  Pin runner image    open   -       -\n" +
		"acme/12  acme/web#21   Fix login redirect  open   -       -\n" +
		"acme/12  acme/web#22   Dark mode toggle    draft  -       In Progress\n" +
		"acme/12  acme/web#40   Fix login cookie    open   review  -\n" +
		"-        lib/core#7    Review me           open   -       -\n"
	if out != wantTable {
		t.Errorf("pr list =\n%s\nwant\n%s", out, wantTable)
	}
}

// --state closed and --state all search My work in that state too, and
// list its closed items; open is the default.
func TestListWithoutProjectSearchesMyWorkInTheListedState(t *testing.T) {
	work := []app.Item{
		{Kind: app.KindIssue, Repo: "acme/api", Number: 60, Title: "Open", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 61, Title: "Closed", State: app.StateClosed, Assignees: []string{"alice-acme"}},
		{Kind: app.KindPullRequest, Repo: "acme/api", Number: 62, Title: "Merged", State: app.StateMerged, Author: "alice-acme"},
		{Kind: app.KindPullRequest, Repo: "acme/api", Number: 63, Title: "Abandoned", State: app.StateClosed, Author: "alice-acme"},
	}
	for _, tc := range []struct {
		args   []string
		search app.StateFilter
		want   []string
	}{
		{[]string{"issue", "list"}, app.OpenItems, []string{"acme/api#60"}},
		{[]string{"issue", "list", "--state", "closed"}, app.ClosedItems, []string{"acme/api#61"}},
		{[]string{"issue", "list", "--state", "all"}, app.AllItems, []string{"acme/api#60", "acme/api#61"}},
		{[]string{"pr", "list", "--state", "closed"}, app.ClosedItems, []string{"acme/api#62", "acme/api#63"}},
	} {
		sys, gh := acrossMachine(t)
		gh.SetMyWork("github.com", "tok-acme", work...)
		a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

		var got []string
		for _, it := range itemsJSONAs[workListed](t, a, tc.args...) {
			if it.Project == "" {
				got = append(got, it.Key)
			}
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v: My work items = %v, want %v", tc.args, got, tc.want)
		}
		if calls, want := gh.MyWorkCalls(), []app.StateFilter{tc.search, tc.search}; !reflect.DeepEqual(calls, want) {
			t.Errorf("%v: My work searches = %v, want %v (one per profile)", tc.args, calls, want)
		}
	}
}

// --all widens the projects to everyone's items; My work stays the user's
// own, and an item both list is listed once, as the project's.
func TestListAllWithoutProjectListsMyWorkOnce(t *testing.T) {
	work := []app.Item{
		// acme/api#5 is someone else's item of acme/12 that alice-acme is now assigned.
		{Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 60, Title: "No project", State: app.StateOpen, Assignees: []string{"alice-acme"}},
	}

	got := projectKeys(itemsJSON(t, listMyWorkApp(t, nil, work), "issue", "list", "--all"))

	want := []string{"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/3 acme/infra#1",
		"acme/12 acme/web#18", "acme/12 acme/api#5", "acme/12 acme/web#30", " acme/api#60"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issue list --all =\n%v\nwant\n%v", got, want)
	}
}

// With --project the lists show that project only: My work is not searched.
func TestListWithProjectLeavesMyWorkOut(t *testing.T) {
	sys, gh := acrossMachine(t)
	gh.SetMyWork("github.com", "tok-acme",
		app.Item{Kind: app.KindIssue, Repo: "acme/api", Number: 60, Title: "No project", State: app.StateOpen, Assignees: []string{"alice-acme"}})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	want := []string{"acme/12 acme/web#18"}
	if got := projectKeys(itemsJSON(t, a, "issue", "list", "--project", "acme/12")); !reflect.DeepEqual(got, want) {
		t.Errorf("issue list --project acme/12 = %v, want %v", got, want)
	}
	if calls := gh.MyWorkCalls(); len(calls) != 0 {
		t.Errorf("My work searches = %v, want none", calls)
	}
}

// A profile whose My work search fails is a warning; everything else still
// prints and the exit status is 1.
func TestListWithoutProjectWarnsAboutAFailedMyWorkSearch(t *testing.T) {
	sys, gh := acrossMachine(t)
	gh.SetMyWork("github.com", "tok-alice",
		app.Item{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen, Assignees: []string{"alice"}})
	gh.FailMyWork("github.com", "tok-acme", errors.New("API rate limit exceeded"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "issue", "list", "--json")

	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if want := "Warning: search my work (profile work): API rate limit exceeded\n"; errOut != want {
		t.Errorf("stderr =\n%s\nwant\n%s", errOut, want)
	}
	want := []string{"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/12 acme/web#18", " oss/tool#3"}
	if got := projectKeys(decodeItems(t, out)); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}
}

// An item of a listed project that the project's scope leaves out, such as
// one assigned to the user of another profile, is still listed from My
// work: an item is skipped only when a project row lists it, so no item of
// My work goes missing.
func TestListWithoutProjectListsAMyWorkItemItsProjectLeftOut(t *testing.T) {
	personal := []app.Item{
		// acme/web#30 is an item of acme/12, read as alice-acme, but assigned to alice.
		{Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Polish", State: app.StateOpen, Assignees: []string{"alice"}},
	}

	got := projectKeys(itemsJSON(t, listMyWorkApp(t, personal, nil), "issue", "list"))

	want := []string{"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/12 acme/web#18", " acme/web#30"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issue list =\n%v\nwant\n%v", got, want)
	}
}
