package cli_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
)

// createdParent runs args against a and returns the created issue's key
// and parent as the JSON prints them.
func createdParent(t *testing.T, a *app.App, args ...string) (key string, parent *string) {
	t.Helper()
	code, out, errOut := runApp(t, a, args...)
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got struct {
		Key    string  `json:"key"`
		Parent *string `json:"parent"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	return got.Key, got.Parent
}

func TestIssueCreateWithParentCreatesASubIssueOfIt(t *testing.T) {
	a, gh := createApp(t)

	key, parent := createdParent(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/web",
		"--title", "Login form", "--parent", "acme/web#18", "--json")

	if key != "acme/web#100" || parent == nil || *parent != "acme/web#18" {
		t.Fatalf("created %s with parent %v, want acme/web#100 with parent acme/web#18", key, parent)
	}
	if it := lastItem(t, gh); it.Key() != "acme/web#100" || it.Parent == nil || it.Parent.Key() != "acme/web#18" {
		t.Errorf("project item = %s with parent %v, want acme/web#100 under acme/web#18", it.Key(), it.Parent)
	}
}

func TestIssueCreateWithParentNamesTheParentInText(t *testing.T) {
	a, _ := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/web",
		"--title", "Login form", "--parent", "acme/web#18")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Created acme/web#100 https://github.com/acme/web/issues/100\nSub-issue of acme/web#18\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
}

// The parent may be in another repository and an item of no project.
func TestIssueCreateWithAParentInAnotherRepositoryOutsideTheProject(t *testing.T) {
	a, gh := createApp(t)
	gh.SetIssue("github.com", "tok-acme", app.Item{ContentID: "I_design_1", Kind: app.KindIssue, Repo: "acme/design", Number: 1,
		Title: "Design system", URL: "https://github.com/acme/design/issues/1", State: app.StateOpen})

	key, parent := createdParent(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/api",
		"--title", "Tokens", "--parent", "acme/design#1", "--json")

	if key != "acme/api#100" || parent == nil || *parent != "acme/design#1" {
		t.Fatalf("created %s with parent %v, want acme/api#100 with parent acme/design#1", key, parent)
	}
	if it := lastItem(t, gh); it.Parent == nil || it.Parent.Key() != "acme/design#1" {
		t.Errorf("project item %s has parent %v, want acme/design#1", it.Key(), it.Parent)
	}
}

func TestIssueCreateRejectsABadParentBeforeCreatingAnything(t *testing.T) {
	for _, tc := range []struct{ name, parent, want string }{
		{"malformed", "web#18", `invalid item "web#18"`},
		{"not found", "acme/web#999", "acme/web#999 not found"},
		{"pull request", "acme/web#21", "parent acme/web#21 is a pull request; only an issue can have sub-issues"},
		{"owner of no profile", "zeta/core#1", "parent: zeta/core#1: no profile includes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)

			code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/api",
				"--title", "x", "--body", "orphan", "--parent", tc.parent)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if out != "" || gh.IssueBody("acme/api", 100) != "" {
				t.Errorf("an issue was created: stdout %q", out)
			}
		})
	}
}

func TestIssueCreateReportsAFailedAttachWithTheIssueURL(t *testing.T) {
	a, gh := createApp(t)
	gh.FailMutation("AddSubIssue", errors.New("boom"))

	code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/api",
		"--title", "x", "--parent", "acme/web#18")

	want := "created acme/api#100 (https://github.com/acme/api/issues/100) but could not attach it to acme/web#18: profile work: boom"
	if code == 0 || !strings.Contains(errOut, want) {
		t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, want)
	}
	if want := "Created acme/api#100 https://github.com/acme/api/issues/100\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

// The parent is what changes, so the attach is made as the profile that
// owns the parent's repository: here personal (alice-labs), while the
// issue is created as work (acme). The fake refuses a token that cannot
// read the parent.
func TestIssueCreateAttachesAsTheProfileThatOwnsTheParent(t *testing.T) {
	a, gh := createApp(t)
	gh.SetIssue("github.com", "tok-alice", app.Item{ContentID: "I_labs_7", Kind: app.KindIssue, Repo: "alice-labs/notes", Number: 7,
		Title: "Notes", URL: "https://github.com/alice-labs/notes/issues/7", State: app.StateOpen})

	key, parent := createdParent(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/api",
		"--title", "Tokens", "--parent", "alice-labs/notes#7", "--json")

	if key != "acme/api#100" || parent == nil || *parent != "alice-labs/notes#7" {
		t.Fatalf("created %s with parent %v, want acme/api#100 with parent alice-labs/notes#7", key, parent)
	}
	if it := lastItem(t, gh); it.Parent == nil || it.Parent.Key() != "alice-labs/notes#7" {
		t.Errorf("project item %s has parent %v, want alice-labs/notes#7", it.Key(), it.Parent)
	}
}
