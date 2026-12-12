package cli_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestIssueUnassignRemovesTheOwningProfileUserWithItsToken(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "unassign", "acme/web#18") // assigned to Alice-acme and carol

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Unassigned alice-acme from acme/web#18\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got, want := gh.Mutations(), []string{"tok-acme RemoveAssignee I_1 alice-acme"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	if got := assigneesOf(t, gh, "acme/web", 18); !slices.Equal(got, []string{"carol"}) {
		t.Errorf("assignees = %q, want [carol]", got)
	}
}

func TestIssueUnassignJSONReportsTheRemainingAssignees(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "unassign", "acme/web#18", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	want := assignedJSON{Key: "acme/web#18", URL: "https://github.com/acme/web/issues/18", User: "alice-acme", Changed: true, Assignees: []string{"carol"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unassignment = %+v, want %+v", got, want)
	}
}

func TestIssueUnassignUserFlagRemovesSomeoneElse(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "unassign", "acme/web#18", "--user", "carol")

	if code != 0 || out != "Unassigned carol from acme/web#18\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := assigneesOf(t, gh, "acme/web", 18); !slices.Equal(got, []string{"Alice-acme"}) {
		t.Errorf("assignees = %q, want [Alice-acme]", got)
	}
}

// Unassigning a login that is not assigned changes nothing and succeeds,
// so running unassign twice is safe.
func TestUnassignWhenNotAssignedIsANoOp(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "unassign", "acme/api#5") // assigned to bob only
	if code != 0 || out != "acme/api#5 is not assigned to alice-acme\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}

	code, out, errOut = runApp(t, a, "pr", "unassign", "acme/api#7", "--user", "carol", "--json") // assigned to bob only
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	want := assignedJSON{Key: "acme/api#7", URL: "https://github.com/acme/api/pull/7", User: "carol", Changed: false, Assignees: []string{"bob"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unassignment = %+v, want %+v", got, want)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestPRUnassignJSONHasTheIssueUnassignShape(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "pr", "unassign", "acme/web#21", "--json") // assigned to alice-acme

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	want := assignedJSON{Key: "acme/web#21", URL: "https://github.com/acme/web/pull/21", User: "alice-acme", Changed: true, Assignees: []string{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unassignment = %+v, want %+v", got, want)
	}
	if got, want := gh.Mutations(), []string{"tok-acme RemoveAssignee PR_1 alice-acme"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}

	_, out, _ = runApp(t, a, "pr", "unassign", "acme/web#21", "--json")
	if got := decode[assignedJSON](t, out); got.Changed || len(got.Assignees) != 0 {
		t.Fatalf("second unassignment = %+v, want unchanged", got)
	}
}

// A related pull request is not an item of any project, but unassign still
// reaches it by reference.
func TestPRUnassignReachesARelatedPullRequest(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.RelatedPullsBoard("alice-acme"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	runOK(t, a, "pr", "assign", "acme/api#41")

	if out := runOK(t, a, "pr", "unassign", "acme/api#41"); out != "Unassigned alice-acme from acme/api#41\n" {
		t.Errorf("stdout = %q", out)
	}
	want := []string{"tok-acme AddAssignee PR_41 alice-acme", "tok-acme RemoveAssignee PR_41 alice-acme"}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

func TestUnassignRejectsAnItemOfTheOtherKindAndNamesTheRightCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pr", "unassign", "acme/web#18"}, "acme/web#18 is an issue, not a pull request: use `moonlink issue unassign`"},
		{[]string{"issue", "unassign", "acme/web#21"}, "acme/web#21 is a pull request, not an issue: use `moonlink pr unassign`"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			a, gh := roadmapApp(t)

			code, out, errOut := runApp(t, a, tc.args...)

			if code == 0 || out != "" || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %q, want failure mentioning %q", code, out, errOut, tc.want)
			}
			if got := gh.Mutations(); len(got) != 0 {
				t.Errorf("mutations = %q, want none", got)
			}
		})
	}
}

// For a repository no profile includes, unassign runs as the profile whose
// My work has the item, or as --profile.
func TestUnassignOutsideEveryProfileActsAsTheActingProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	mine, theirs := reviewMe, thirdParty
	mine.Assignees, theirs.Assignees = []string{"alice"}, []string{"alice-acme"}
	gh.SetMyWork("github.com", "tok-alice", mine)
	gh.SetIssue("github.com", "tok-acme", theirs)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if out := runOK(t, a, "pr", "unassign", "oss/tool#4"); out != "Unassigned alice from oss/tool#4\n" {
		t.Errorf("pr unassign stdout = %q", out)
	}
	code, _, errOut := runApp(t, a, "issue", "unassign", "oss/tool#5")
	if code == 0 || !strings.Contains(errOut, `no profile includes "oss" and none has oss/tool#5 in My work; pass --profile <name>`) {
		t.Errorf("without --profile: exit %d, stderr %q", code, errOut)
	}
	if out := runOK(t, a, "issue", "unassign", "oss/tool#5", "--profile", "work"); out != "Unassigned alice-acme from oss/tool#5\n" {
		t.Errorf("issue unassign --profile stdout = %q", out)
	}

	want := []string{"tok-alice RemoveAssignee PR_44 alice", "tok-acme RemoveAssignee I_45 alice-acme"}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

func TestUnassignProfileFlagErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"UnknownProfile", []string{"issue", "unassign", "oss/tool#5", "--profile", "nope"}, `no profile named "nope"`},
		{"OwnerHasAProfile", []string{"pr", "unassign", "acme/web#21", "--profile", "personal"},
			`the owner "acme" is in profile work, which acts on its repositories; drop --profile`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, gh := outsideApp(t)
			code, _, errOut := runApp(t, a, tc.args...)
			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stderr %q, want it to contain %q", code, errOut, tc.want)
			}
			if got := gh.Mutations(); len(got) != 0 {
				t.Errorf("mutations = %q, want none", got)
			}
		})
	}
}

func TestUnassignJSONPrintsNothingOnFailure(t *testing.T) {
	a, gh := roadmapApp(t)
	gh.FailMutation("RemoveAssignee", errors.New("HTTP 502"))

	code, out, errOut := runApp(t, a, "issue", "unassign", "acme/web#18", "--json")

	if code == 0 || out != "" || !strings.Contains(errOut, "unassign alice-acme from acme/web#18 (profile work): HTTP 502") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want a failure with empty stdout", code, out, errOut)
	}
}

func TestTheAgentGuideListsUnassignAmongTheWrites(t *testing.T) {
	_, out, _ := run(t, "skill", "show")

	_, writes, _ := strings.Cut(out, "## Writes")
	writes, _, _ = strings.Cut(writes, "\n## ")
	for _, want := range []string{"`moonlink issue unassign <owner>/<repo>#<number> --json`", "`moonlink pr unassign <owner>/<repo>#<number> --json`"} {
		if !strings.Contains(writes, want) {
			t.Errorf("the guide's Writes section does not list %s", want)
		}
	}
}
