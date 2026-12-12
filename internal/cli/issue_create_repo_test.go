package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// createdItem is the JSON issue create prints, with the profile it was
// created as and whether it is in a project.
type createdItem struct {
	listedItem
	Profile   string `json:"profile"`
	InProject bool   `json:"inProject"`
}

// Without --project the issue is created in --repo only, as the profile
// whose owners include the repository owner (work for acme), assigned to
// that profile's user, and printed with no project or Status.
func TestIssueCreateWithoutAProjectCreatesTheIssueInTheRepository(t *testing.T) {
	a, gh := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "create", "--repo", "acme/infra",
		"--title", "Rotate keys", "--body", "Every 90 days.", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got createdItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	want := createdItem{listedItem: listedItem{Key: "acme/infra#100", Kind: "issue", Repo: "acme/infra", Number: 100, Title: "Rotate keys",
		State: "open", Assignees: []string{"alice-acme"},
		Branches: []string{}, PullRequests: []string{}, URL: "https://github.com/acme/infra/issues/100"}, Profile: "work"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("created =\n%+v\nwant\n%+v", got, want)
	}
	if body := gh.IssueBody("acme/infra", 100); body != "Every 90 days." {
		t.Errorf("issue body = %q", body)
	}
	if got, want := gh.Mutations(), []string{"tok-acme CreateIssue acme/infra"}; !reflect.DeepEqual(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	if it := lastItem(t, gh); it.Key() == "acme/infra#100" {
		t.Errorf("acme/infra#100 was added to acme/12")
	}
}

func TestIssueCreateWithoutAProjectPrintsKeyAndURL(t *testing.T) {
	a, _ := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "create", "--repo", "acme/infra", "--title", "Rotate keys")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Created acme/infra#100 https://github.com/acme/infra/issues/100\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
}

func TestIssueCreateWithoutAProjectRejectsBadInputBeforeCreatingAnything(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"status", []string{"--repo", "acme/infra", "--title", "x", "--status", "Todo"}, "--status needs --project"},
		{"bare repository name", []string{"--repo", "infra", "--title", "x"}, `invalid repository "infra": want <owner>/<name>`},
		{"blank title", []string{"--repo", "acme/infra", "--title", "  "}, "title is empty"},
		{"owner of no profile", []string{"--repo", "zeta/core", "--title", "x"}, `no profile includes "zeta"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)

			code, out, errOut := runApp(t, a, append([]string{"issue", "create"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if m := gh.Mutations(); out != "" || len(m) != 0 {
				t.Errorf("something was created: stdout %q, mutations %q", out, m)
			}
		})
	}
}

func TestIssueCreateWithoutAProjectUnderAParent(t *testing.T) {
	a, gh := createApp(t)

	key, parent := createdParent(t, a, "issue", "create", "--repo", "acme/infra",
		"--title", "Rotate keys", "--parent", "acme/web#18", "--json")

	if key != "acme/infra#100" || parent == nil || *parent != "acme/web#18" {
		t.Fatalf("created %s with parent %v, want acme/infra#100 with parent acme/web#18", key, parent)
	}
	want := []string{"tok-acme CreateIssue acme/infra", "tok-acme AddSubIssue I_1 I_acme/infra#100"}
	if got := gh.Mutations(); !reflect.DeepEqual(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

// A repository no profile covers is written as the profile saved with its
// pin: here bob/tools, pinned with --profile personal.
func TestIssueCreateWithoutAProjectActsAsThePinnedRepositorysProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig+`pinned_repos:
  - owner: bob
    name: tools
    profile: personal
`)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "issue", "create", "--repo", "bob/tools", "--title", "Lint config", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got createdItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	if got.Key != "bob/tools#100" || got.Profile != "personal" || !reflect.DeepEqual(got.Assignees, []string{"alice"}) {
		t.Errorf("created %s as %s assigned to %v, want bob/tools#100 as personal assigned to alice", got.Key, got.Profile, got.Assignees)
	}
	if got, want := gh.Mutations(), []string{"tok-alice CreateIssue bob/tools"}; !reflect.DeepEqual(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}
