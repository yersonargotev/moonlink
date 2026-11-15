package cli_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
)

func TestIssueParentAttachesAnIssueAndPrintsItWithItsParent(t *testing.T) {
	a, gh := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got struct {
		listedItem
		Profile   string  `json:"profile"`
		InProject bool    `json:"inProject"`
		Parent    *string `json:"parent"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	want := listedItem{Key: "acme/web#30", Kind: "issue", Repo: "acme/web", Number: 30, Title: "Dark mode",
		State: "open", Author: "carol", Assignees: []string{}, Branches: []string{}, PullRequests: []string{},
		URL: "https://github.com/acme/web/issues/30"}
	if !reflect.DeepEqual(got.listedItem, want) || got.Profile != "work" || got.InProject {
		t.Fatalf("printed =\n%+v (profile %q, inProject %v)\nwant\n%+v (profile work, inProject false)", got.listedItem, got.Profile, got.InProject, want)
	}
	if got.Parent == nil || *got.Parent != "acme/web#18" {
		t.Fatalf("parent = %v, want acme/web#18", got.Parent)
	}
	if it := projectItem(t, gh, "acme/web#30"); it.Parent == nil || it.Parent.Key() != "acme/web#18" {
		t.Errorf("project item acme/web#30 has parent %v, want acme/web#18", it.Parent)
	}
}

func TestIssueParentSaysWhatItAttachedInText(t *testing.T) {
	a, _ := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "acme/web#30 is now a sub-issue of acme/web#18\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
}

func TestIssueParentWithTheSameParentAgainChangesNothing(t *testing.T) {
	a, gh := createApp(t)
	if code, _, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18"); code != 0 {
		t.Fatalf("first run: exit code %d, stderr %q", code, errOut)
	}

	code, out, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "acme/web#30 is already a sub-issue of acme/web#18; nothing changed\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if p := projectItem(t, gh, "acme/web#18").SubIssues; p.Total != 1 {
		t.Errorf("acme/web#18 has %d sub-issues, want 1", p.Total)
	}
}

func TestIssueParentRefusesAnIssueWithAnotherParentAndChangesNothing(t *testing.T) {
	a, gh := createApp(t)
	if code, _, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18"); code != 0 {
		t.Fatalf("first run: exit code %d, stderr %q", code, errOut)
	}

	code, out, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/api#5")

	want := "acme/web#30 is already a sub-issue of acme/web#18; MoonLink never replaces a parent"
	if code == 0 || !strings.Contains(errOut, want) {
		t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, want)
	}
	if out != "" {
		t.Errorf("stdout = %q, want nothing", out)
	}
	if it := projectItem(t, gh, "acme/web#30"); it.Parent == nil || it.Parent.Key() != "acme/web#18" {
		t.Errorf("acme/web#30 has parent %v, want still acme/web#18", it.Parent)
	}
	if p := projectItem(t, gh, "acme/api#5").SubIssues; p.Total != 0 {
		t.Errorf("acme/api#5 has %d sub-issues, want 0", p.Total)
	}
}

func TestIssueParentRejectsAPullRequestOnEitherSide(t *testing.T) {
	for _, tc := range []struct{ name, child, parent, want string }{
		{"as the sub-issue", "acme/web#21", "acme/web#18", "acme/web#21 is a pull request; only an issue can be a sub-issue"},
		{"as the parent", "acme/web#30", "acme/web#21", "parent acme/web#21 is a pull request; only an issue can have sub-issues"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)

			code, out, errOut := runApp(t, a, "issue", "parent", tc.child, tc.parent)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if out != "" {
				t.Errorf("stdout = %q, want nothing", out)
			}
			if it := projectItem(t, gh, "acme/web#30"); it.Parent != nil {
				t.Errorf("acme/web#30 has parent %v, want none", it.Parent)
			}
		})
	}
}

func TestIssueParentRejectsAReferenceThatDoesNotResolve(t *testing.T) {
	for _, tc := range []struct{ name, child, parent, want string }{
		{"malformed issue", "web#30", "acme/web#18", `invalid item "web#30"`},
		{"missing issue", "acme/web#999", "acme/web#18", "acme/web#999 not found"},
		{"missing parent", "acme/web#30", "acme/web#999", "acme/web#999 not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := createApp(t)

			code, _, errOut := runApp(t, a, "issue", "parent", tc.child, tc.parent)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
		})
	}
}

// The parent may be in another repository, an item of no project, and owned
// by another profile; the attach is made as that profile (personal, for
// alice-labs), and the fake refuses a token that cannot read the parent.
func TestIssueParentAttachesToAParentInAnotherRepositoryOutsideTheProject(t *testing.T) {
	for _, tc := range []struct{ name, token, repo string }{
		{"same profile", "tok-acme", "acme/design"},
		{"profile that owns the parent", "tok-alice", "alice-labs/notes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)
			gh.SetIssue("github.com", tc.token, app.Item{ContentID: "I_outside", Kind: app.KindIssue, Repo: tc.repo, Number: 7,
				Title: "Outside", URL: "https://github.com/" + tc.repo + "/issues/7", State: app.StateOpen})

			code, out, errOut := runApp(t, a, "issue", "parent", "acme/api#5", tc.repo+"#7")

			if code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, errOut)
			}
			if want := "acme/api#5 is now a sub-issue of " + tc.repo + "#7\n"; out != want {
				t.Fatalf("stdout = %q, want %q", out, want)
			}
			if it := projectItem(t, gh, "acme/api#5"); it.Parent == nil || it.Parent.Key() != tc.repo+"#7" {
				t.Errorf("acme/api#5 has parent %v, want %s#7", it.Parent, tc.repo)
			}
		})
	}
}

func TestIssueParentReportsAFailedAttachAsTheParentsProfile(t *testing.T) {
	a, gh := createApp(t)
	gh.FailMutation("AddSubIssue", errors.New("boom"))

	code, _, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#18")

	want := "attach acme/web#30 to acme/web#18: profile work: boom"
	if code == 0 || !strings.Contains(errOut, want) {
		t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, want)
	}
}

func TestIssueParentRefusesAnIssueAsItsOwnParentBeforeAnyWrite(t *testing.T) {
	a, gh := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "parent", "acme/web#30", "acme/web#30")

	want := "acme/web#30 cannot be a sub-issue of itself"
	if code == 0 || !strings.Contains(errOut, want) {
		t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, want)
	}
	if out != "" {
		t.Errorf("stdout = %q, want nothing", out)
	}
	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
}
