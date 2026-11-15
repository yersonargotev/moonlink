package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// platformBoard is acme/3 for alice-acme: someone else's issue and a pull
// request the user wrote.
func platformBoard() app.Board {
	return app.Board{
		Project: app.Project{ID: "PVT_3", Owner: "acme", Number: 3, Title: "Platform"},
		Items: []app.Item{
			{ID: "PVTI_31", Kind: app.KindIssue, Repo: "acme/infra", Number: 1, Title: "Upgrade cluster", State: app.StateOpen,
				Status: "Todo", Author: "bob", Assignees: []string{"bob"}},
			{ID: "PVTI_32", Kind: app.KindPullRequest, Repo: "acme/infra", Number: 2, Title: "Pin runner image", State: app.StateOpen,
				Author: "alice-acme"},
		},
	}
}

// acrossMachine is projectsMachine with a board behind each of its four
// open projects: alice-labs/1 (sideBoard) and alice/4 (empty) for the
// personal profile, acme/3 (platformBoard) and acme/12 (the roadmap with
// related pull requests) for the work profile.
func acrossMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	sys, gh := projectsMachine(t)
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	gh.SetBoard("github.com", "tok-alice", app.Board{Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"}})
	gh.SetBoard("github.com", "tok-acme", platformBoard())
	gh.SetBoard("github.com", "tok-acme", fake.RelatedPullsBoard("alice-acme"))
	return sys, gh
}

func acrossApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := acrossMachine(t)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// projectKeys renders items as "<project> <key>".
func projectKeys(items []listedItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Project+" "+it.Key)
	}
	return out
}

// Without --project, the list commands cover every project `project list`
// returns, in its order, each as its own profile's user, and like --project
// they list only open items unless --state says otherwise.
func TestListWithoutProjectCoversEveryReachableProject(t *testing.T) {
	a := acrossApp(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"issue", "list"}, []string{
			"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/12 acme/web#18"}},
		{[]string{"issue", "list", "--all"}, []string{
			"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/3 acme/infra#1",
			"acme/12 acme/web#18", "acme/12 acme/api#5", "acme/12 acme/web#30"}},
		{[]string{"issue", "list", "--state", "closed", "--all"}, []string{"acme/12 acme/api#2"}},
		{[]string{"issue", "list", "--state", "all"}, []string{
			"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/12 acme/web#18", "acme/12 acme/api#2"}},
		{[]string{"pr", "list"}, []string{
			"acme/3 acme/infra#2", "acme/12 acme/web#21", "acme/12 acme/web#22", "acme/12 acme/web#40"}},
		{[]string{"pr", "list", "--all"}, []string{
			"acme/3 acme/infra#2", "acme/12 acme/web#21", "acme/12 acme/web#22", "acme/12 acme/web#23", "acme/12 acme/web#40"}},
		{[]string{"pr", "list", "--state", "closed", "--all"}, []string{
			"acme/12 acme/api#19", "acme/12 acme/api#7", "acme/12 acme/api#41"}},
		{[]string{"pr", "list", "--state", "all", "--all"}, []string{
			"acme/3 acme/infra#2", "acme/12 acme/web#21", "acme/12 acme/web#22", "acme/12 acme/api#19",
			"acme/12 acme/api#7", "acme/12 acme/web#23", "acme/12 acme/web#40", "acme/12 acme/api#41"}},
	} {
		if got := projectKeys(itemsJSON(t, a, tc.args...)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v =\n%v\nwant\n%v", tc.args, got, tc.want)
		}
	}
}

// What the cross-project form prints for a project is what --project
// prints for it, whole items included, when no two projects share a
// related pull request.
func TestListWithoutProjectMatchesEachProjectsOwnList(t *testing.T) {
	a := acrossApp(t)
	for _, kind := range []string{"issue", "pr"} {
		for _, scope := range []string{"--all", "--all=false"} {
			for _, state := range []string{"--state=open", "--state=closed", "--state=all"} {
				across := itemsJSON(t, a, kind, "list", scope, state)
				for _, ref := range []string{"alice-labs/1", "alice/4", "acme/3", "acme/12"} {
					got := []listedItem{}
					for _, it := range across {
						if it.Project == ref {
							got = append(got, it)
						}
					}
					if want := itemsJSON(t, a, kind, "list", scope, state, "--project", ref); !reflect.DeepEqual(got, want) {
						t.Errorf("%s list %s %s: items of %s =\n%+v\nwant\n%+v", kind, scope, state, ref, got, want)
					}
				}
			}
		}
	}
}

func TestListWithoutProjectHonorsDefaultScope(t *testing.T) {
	sys, gh := acrossMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig+"default_scope: all\n")
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if all, mine := itemsJSON(t, a, "issue", "list"), itemsJSON(t, a, "issue", "list", "--all=false"); len(all) != 6 || len(mine) != 3 {
		t.Errorf("default listed %d open issues and --all=false %d, want 6 and 3", len(all), len(mine))
	}
}

func TestListWithoutProjectPrintsAnEmptyArrayWhenNothingMatches(t *testing.T) {
	sys, gh := healthyMachine(t)
	for _, o := range []struct{ token, owner string }{{"tok-alice", "alice-labs"}, {"tok-alice", "alice"}, {"tok-acme", "acme"}, {"tok-acme", "acme-oss"}, {"tok-acme", "alice-acme"}} {
		gh.SetProjects("github.com", o.token, o.owner)
	}
	code, out, errOut := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), "issue", "list", "--json")

	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0 and []", code, out, errOut)
	}
}

func TestListWithoutProjectTableHasAProjectColumn(t *testing.T) {
	a := acrossApp(t)

	code, out, errOut := runApp(t, a, "issue", "list")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "PROJECT       KEY               TITLE           STATUS\n" +
		"alice-labs/1  alice-labs/bot#3  Slash commands  Cooking\n" +
		"alice-labs/1  alice-labs/bot#4  Docs            Queued\n" +
		"acme/12       acme/web#18       Fix login       In Progress\n"
	if out != want {
		t.Errorf("issue list =\n%s\nwant\n%s", out, want)
	}

	code, out, errOut = runApp(t, a, "pr", "list", "--state", "all")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want = "PROJECT  KEY           TITLE                 STATE   REVIEW    STATUS\n" +
		"acme/3   acme/infra#2  Pin runner image      open    -         -\n" +
		"acme/12  acme/web#21   Fix login redirect    open    -         -\n" +
		"acme/12  acme/web#22   Dark mode toggle      draft   -         In Progress\n" +
		"acme/12  acme/api#19   Cache search results  merged  approved  Done\n" +
		"acme/12  acme/web#40   Fix login cookie      open    review    -\n"
	if out != want {
		t.Errorf("pr list =\n%s\nwant\n%s", out, want)
	}
}

// A project that fails to load is one warning; the others still print and
// the exit status is 1.
func TestListWithoutProjectWarnsAboutAProjectThatFailsToLoad(t *testing.T) {
	sys, gh := projectsMachine(t)
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	gh.SetBoard("github.com", "tok-acme", platformBoard())
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	for _, kind := range []string{"issue", "pr"} {
		code, out, errOut := runApp(t, a, kind, "list", "--json")

		if code != 1 {
			t.Errorf("%s list: exit code %d, want 1", kind, code)
		}
		if want := "Warning: load alice/4 (profile personal): fake: project alice/4 not found on github.com for this token\n"; errOut != want {
			t.Errorf("%s list: stderr =\n%s\nwant\n%s", kind, errOut, want)
		}
		got := map[string]bool{}
		for _, it := range decodeItems(t, out) {
			got[it.Project] = true
		}
		want := map[string]bool{"alice-labs/1": true, "acme/12": true} // before and after the failed alice/4
		if kind == "pr" {
			want = map[string]bool{"acme/3": true, "acme/12": true}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s list: stdout has the projects %v, want those around the failed one:\n%s", kind, got, out)
		}
	}
}

// An owner that cannot be listed is one warning; the other owners'
// projects still print and the exit status is 1.
func TestListWithoutProjectWarnsAboutAnOwnerThatCannotBeListed(t *testing.T) {
	sys, gh := acrossMachine(t)
	gh.FailProjects("github.com", "tok-acme", "acme", errors.New("Resource protected by organization SAML enforcement"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	for kind, want := range map[string][]string{
		"issue": {"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4"},
		"pr":    {},
	} {
		code, out, errOut := runApp(t, a, kind, "list", "--json")

		if code != 1 {
			t.Errorf("%s list: exit code %d, want 1", kind, code)
		}
		if want := "Warning: acme (profile work): Resource protected by organization SAML enforcement\n"; errOut != want {
			t.Errorf("%s list: stderr =\n%s\nwant\n%s", kind, errOut, want)
		}
		if got := projectKeys(decodeItems(t, out)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s list: items = %v, want %v", kind, got, want)
		}
	}
}

// A project two profiles reach is listed once per profile, as `project
// list` does, each time as that profile's user.
func TestListWithoutProjectLoadsEachProjectAsTheProfileThatFoundIt(t *testing.T) {
	sys, gh := acrossMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml",
		strings.Replace(twoProfilesConfig, "organizations: [alice-labs]", "organizations: [alice-labs, acme]", 1))
	roadmap := app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"}
	gh.SetProjects("github.com", "tok-alice", "acme", roadmap)
	gh.SetBoard("github.com", "tok-alice", app.Board{Project: roadmap, Items: []app.Item{
		{ID: "PVTI_50", Kind: app.KindIssue, Repo: "acme/web", Number: 50, Title: "Guest review", State: app.StateOpen, Assignees: []string{"alice"}},
		{ID: "PVTI_18", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: []string{"alice-acme"}},
	}})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	want := []string{"alice-labs/1 alice-labs/bot#3", "alice-labs/1 alice-labs/bot#4", "acme/12 acme/web#50", "acme/12 acme/web#18"}
	if got := projectKeys(itemsJSON(t, a, "issue", "list")); !reflect.DeepEqual(got, want) {
		t.Errorf("issues =\n%v\nwant\n%v", got, want)
	}
}

// An explicit empty --project is still an invalid project, not a request
// for every project.
func TestListWithAnEmptyProjectIsAnError(t *testing.T) {
	code, out, errOut := runApp(t, acrossApp(t), "issue", "list", "--project", "", "--json")

	if code == 0 || out != "" || !strings.Contains(errOut, "want <owner>/<number>") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want the invalid project error", code, out, errOut)
	}
}

// The commands that act on one project still require --project.
func TestProjectStaysRequiredOutsideTheListCommands(t *testing.T) {
	a := acrossApp(t)
	for _, args := range [][]string{
		{"issue", "status", "acme/web#18", "Done"},
		{"issue", "create", "--repo", "acme/web", "--title", "x"},
	} {
		if code, _, errOut := runApp(t, a, args...); code == 0 || !strings.Contains(errOut, `required flag(s) "project" not set`) {
			t.Errorf("%v: exit %d, stderr %q; want the required-flag error", args, code, errOut)
		}
	}
}

// sharedRepoMachine is acrossMachine with acme/3 also showing the
// repository acme/web: acme/web#40 is a related pull request of both acme/3
// and acme/12, and acme/web#21 is an item of both, with its own Status in
// each.
func sharedRepoMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	sys, gh := acrossMachine(t)
	shared := platformBoard()
	roadmap := fake.RelatedPullsBoard("alice-acme")
	pr21 := roadmap.Items[2]
	pr21.ID, pr21.Status = "PVTI_33", "Review"
	shared.Items = append(shared.Items, pr21)
	shared.Related = roadmap.Related[:1]
	gh.SetBoard("github.com", "tok-acme", shared)
	return sys, gh
}

// Without --project, a related pull request lists once, under the first
// project that selects it; one that is an item of two projects lists once
// for each, and --project lists every related pull request as before.
func TestListWithoutProjectListsARelatedPullRequestOnce(t *testing.T) {
	sys, gh := sharedRepoMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	want := []string{"acme/3 acme/infra#2", "acme/3 acme/web#21", "acme/3 acme/web#40",
		"acme/12 acme/web#21", "acme/12 acme/web#22", "acme/12 acme/web#23"}
	if got := projectKeys(itemsJSON(t, a, "pr", "list", "--all")); !reflect.DeepEqual(got, want) {
		t.Errorf("pr list --all =\n%v\nwant\n%v", got, want)
	}
	for ref, want := range map[string][]string{
		"acme/3":  {"acme/3 acme/infra#2", "acme/3 acme/web#21", "acme/3 acme/web#40"},
		"acme/12": {"acme/12 acme/web#21", "acme/12 acme/web#22", "acme/12 acme/web#23", "acme/12 acme/web#40"},
	} {
		if got := projectKeys(itemsJSON(t, a, "pr", "list", "--all", "--project", ref)); !reflect.DeepEqual(got, want) {
			t.Errorf("pr list --all --project %s =\n%v\nwant\n%v", ref, got, want)
		}
	}

	code, out, errOut := runApp(t, a, "pr", "list")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	wantTable := "PROJECT  KEY           TITLE               STATE  REVIEW  STATUS\n" +
		"acme/3   acme/infra#2  Pin runner image    open   -       -\n" +
		"acme/3   acme/web#21   Fix login redirect  open   -       Review\n" +
		"acme/3   acme/web#40   Fix login cookie    open   review  -\n" +
		"acme/12  acme/web#21   Fix login redirect  open   -       -\n" +
		"acme/12  acme/web#22   Dark mode toggle    draft  -       In Progress\n"
	if out != wantTable {
		t.Errorf("pr list =\n%s\nwant\n%s", out, wantTable)
	}
}
