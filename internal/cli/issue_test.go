package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// roadmapBoard is acme/12 as seen by the work profile (user alice-acme):
// issues assigned to alice-acme, to someone else, and to nobody, plus a pull
// request assigned to alice-acme that the Issues view leaves out. The pull
// requests cover each state: open (assigned), draft (authored), merged
// (assigned, approved), and two that are not alice-acme's (closed, and open
// with changes requested).
func roadmapBoard() app.Board {
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}},
		Items: []app.Item{
			{ID: "PVTI_1", ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
				URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Status: "In Progress", StatusOptionID: "o2",
				Author: "bob", Assignees: []string{"Alice-Acme", "carol"}, Branches: []string{"18-fix-login"},
				PullRequests: []app.PullRef{{Repo: "acme/web", Number: 21, URL: "https://github.com/acme/web/pull/21"}}},
			{ID: "PVTI_2", ContentID: "I_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
				URL: "https://github.com/acme/api/issues/5", State: app.StateOpen, Status: "Todo", StatusOptionID: "o1",
				Author: "alice-acme", Assignees: []string{"bob"}},
			{ID: "PVTI_3", ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix login redirect",
				URL: "https://github.com/acme/web/pull/21", State: app.StateOpen, Author: "alice-acme", Assignees: []string{"alice-acme"}},
			{ID: "PVTI_4", ContentID: "I_3", Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Dark mode",
				URL: "https://github.com/acme/web/issues/30", State: app.StateOpen, Author: "carol"},
			{ID: "PVTI_5", ContentID: "I_4", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Login audit log",
				URL: "https://github.com/acme/api/issues/2", State: app.StateClosed, Status: "Done", StatusOptionID: "o3",
				Author: "bob", Assignees: []string{"alice-acme"}},
			{ID: "PVTI_6", ContentID: "PR_2", Kind: app.KindPullRequest, Repo: "acme/web", Number: 22, Title: "Dark mode toggle",
				URL: "https://github.com/acme/web/pull/22", State: app.StateOpen, Draft: true, Status: "In Progress", StatusOptionID: "o2",
				Author: "Alice-Acme", Branches: []string{"30-dark-mode"}},
			{ID: "PVTI_7", ContentID: "PR_3", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results",
				URL: "https://github.com/acme/api/pull/19", State: app.StateMerged, ReviewDecision: "APPROVED", Status: "Done", StatusOptionID: "o3",
				Author: "bob", Assignees: []string{"alice-acme"}, Branches: []string{"19-cache"}},
			{ID: "PVTI_8", ContentID: "PR_4", Kind: app.KindPullRequest, Repo: "acme/api", Number: 7, Title: "Bump deps",
				URL: "https://github.com/acme/api/pull/7", State: app.StateClosed, Author: "carol", Assignees: []string{"bob"}},
			{ID: "PVTI_9", ContentID: "PR_5", Kind: app.KindPullRequest, Repo: "acme/web", Number: 23, Title: "Rewrite auth",
				URL: "https://github.com/acme/web/pull/23", State: app.StateOpen, ReviewDecision: "CHANGES_REQUESTED", Author: "bob"},
		},
	}
}

type listedItem struct {
	Key            string   `json:"key"`
	Kind           string   `json:"kind"`
	Repo           string   `json:"repo"`
	Number         int      `json:"number"`
	Title          string   `json:"title"`
	State          string   `json:"state"`
	Status         string   `json:"status"`
	Project        string   `json:"project"`
	Author         string   `json:"author"`
	Assignees      []string `json:"assignees"`
	Branches       []string `json:"branches"`
	PullRequests   []string `json:"pullRequests"`
	Draft          bool     `json:"draft"`
	ReviewDecision string   `json:"reviewDecision"`
	URL            string   `json:"url"`
}

func issueListJSON(t *testing.T, args ...string) []listedItem {
	t.Helper()
	return itemListJSON(t, append([]string{"issue", "list"}, args...)...)
}

// itemListJSON runs args plus --json against roadmapBoard and decodes the
// listed items.
func itemListJSON(t *testing.T, args ...string) []listedItem {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, append(args, "--json")...)

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got []listedItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, out)
	}
	return got
}

func TestIssueListJSONShowsIssuesAssignedToTheProfileUserByDefault(t *testing.T) {
	got := issueListJSON(t, "--project", "acme/12")

	want := []listedItem{
		{Key: "acme/web#18", Kind: "issue", Repo: "acme/web", Number: 18, Title: "Fix login", State: "open",
			Status: "In Progress", Project: "acme/12", Author: "bob", Assignees: []string{"Alice-Acme", "carol"},
			Branches: []string{"18-fix-login"}, PullRequests: []string{"acme/web#21"}, URL: "https://github.com/acme/web/issues/18"},
		{Key: "acme/api#2", Kind: "issue", Repo: "acme/api", Number: 2, Title: "Login audit log", State: "closed",
			Status: "Done", Project: "acme/12", Author: "bob", Assignees: []string{"alice-acme"},
			Branches: []string{}, PullRequests: []string{}, URL: "https://github.com/acme/api/issues/2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("issues =\n%+v\nwant\n%+v", got, want)
	}
}

func TestIssueListAllShowsEveryIssueInProjectOrder(t *testing.T) {
	got := issueListJSON(t, "--project", "acme/12", "--all")

	var keys []string
	for _, it := range got {
		keys = append(keys, it.Key)
	}
	if want := []string{"acme/web#18", "acme/api#5", "acme/web#30", "acme/api#2"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if got[2].Assignees == nil || got[2].Status != "" {
		t.Errorf("unassigned, status-less issue = %+v, want empty assignees array and empty status", got[2])
	}
}

// default_scope: all makes the list commands and today show the whole
// project; an explicit --all=false still narrows them to the user's items.
func TestDefaultScopeAllIsHonoredAndAllFlagOverridesIt(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig("default_scope: all\n"))
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	count := func(args ...string) int {
		t.Helper()
		code, out, errOut := runApp(t, a, append(args, "--json")...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, errOut)
		}
		var items []listedItem
		if err := json.Unmarshal([]byte(out), &items); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return len(items)
	}

	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"issue", "list", "--project", "acme/12"}, 4},
		{[]string{"issue", "list", "--project", "acme/12", "--all=false"}, 2},
		{[]string{"pr", "list", "--project", "acme/12"}, 5},
		{[]string{"pr", "list", "--project", "acme/12", "--all=false"}, 3},
	} {
		if got := count(tc.args...); got != tc.want {
			t.Errorf("%v listed %d items, want %d", tc.args, got, tc.want)
		}
	}
	all, mine := runToday(t, a), runToday(t, a, "--all=false")
	if all.Groups[1].Count != 1 || mine.Groups[1].Count != 0 {
		t.Errorf("today up next: default %d items, --all=false %d; want 1 and 0", all.Groups[1].Count, mine.Groups[1].Count)
	}
}

func TestInvalidDefaultScopeIsAConfigError(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig+"default_scope: everyone\n")
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "today")

	if code == 0 || !strings.Contains(errOut, "default_scope") || !strings.Contains(errOut, "mine, all") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
}

func TestIssueListTableShowsKeyTitleRepoStatus(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "issue", "list", "--project", "acme/12")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "KEY          TITLE            STATUS\n" +
		"acme/web#18  Fix login        In Progress\n" +
		"acme/api#2   Login audit log  Done\n"
	if out != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", out, want)
	}
}

func TestIssueListErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing project", []string{"issue", "list"}, `required flag(s) "project" not set`},
		{"bad ref", []string{"issue", "list", "--project", "acme"}, "want <owner>/<number>"},
		{"no profile", []string{"issue", "list", "--project", "globex/1"}, `no profile includes "globex"`},
		{"not on GitHub", []string{"issue", "list", "--project", "acme/99"}, "acme/99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			gh.SetBoard("github.com", "tok-acme", roadmapBoard())
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, _, errOut := runApp(t, a, tc.args...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
		})
	}
}
