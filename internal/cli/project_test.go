package cli_test

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// projectsMachine is healthyMachine plus Projects (v2) on each owner the
// profiles can reach: org-owned under acme and alice-labs, user-owned under
// alice and alice-acme. Each owner is visible only to its own profile's token.
func projectsMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetProjects("github.com", "tok-alice", "alice-labs",
		app.Project{Owner: "alice-labs", Number: 1, Title: "Experiments", URL: "https://github.com/orgs/alice-labs/projects/1"})
	gh.SetProjects("github.com", "tok-alice", "alice",
		app.Project{Owner: "alice", Number: 4, Title: "Reading list", URL: "https://github.com/users/alice/projects/4"})
	gh.SetProjects("github.com", "tok-acme", "acme",
		app.Project{Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		app.Project{Owner: "acme", Number: 3, Title: "Platform", URL: "https://github.com/orgs/acme/projects/3"},
		app.Project{Owner: "acme", Number: 7, Title: "Old board", URL: "https://github.com/orgs/acme/projects/7", Closed: true})
	gh.SetProjects("github.com", "tok-acme", "acme-oss")
	gh.SetProjects("github.com", "tok-acme", "alice-acme")
	return sys, gh
}

type listedProject struct {
	Owner   string `json:"owner"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Profile string `json:"profile"`
	Host    string `json:"host"`
	URL     string `json:"url"`
}

func TestProjectListJSONDiscoversOrgAndUserProjectsAcrossProfiles(t *testing.T) {
	sys, gh := projectsMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "project", "list", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got []listedProject
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, out)
	}
	want := []listedProject{
		{"alice-labs", 1, "Experiments", "personal", "github.com", "https://github.com/orgs/alice-labs/projects/1"},
		{"alice", 4, "Reading list", "personal", "github.com", "https://github.com/users/alice/projects/4"},
		{"acme", 3, "Platform", "work", "github.com", "https://github.com/orgs/acme/projects/3"},
		{"acme", 12, "Roadmap", "work", "github.com", "https://github.com/orgs/acme/projects/12"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("projects =\n%+v\nwant\n%+v", got, want)
	}
}

func readConfig(t *testing.T, sys *fake.System) string {
	t.Helper()
	b, err := os.ReadFile(sys.ConfigDir() + "/moonlink/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPinAndUnpinPersistToConfigIdempotentlyKeepingComments(t *testing.T) {
	sys, gh := projectsMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", "# my profiles\n"+twoProfilesConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	steps := []struct {
		args       []string
		wantOut    string
		wantConfig string
	}{
		{[]string{"project", "pin", "acme/12"}, "Pinned acme/12 (Roadmap)\n", "# my profiles\n" + twoProfilesConfig + `pinned:
  - owner: acme
    number: 12
    title: Roadmap
`},
		{[]string{"project", "pin", "alice/4"}, "Pinned alice/4 (Reading list)\n", "# my profiles\n" + twoProfilesConfig + `pinned:
  - owner: acme
    number: 12
    title: Roadmap
  - owner: alice
    number: 4
    title: Reading list
`},
		{[]string{"project", "pin", "ACME/12"}, "acme/12 is already pinned\n", ""},
		{[]string{"project", "unpin", "acme/12"}, "Unpinned acme/12\n", "# my profiles\n" + twoProfilesConfig + `pinned:
  - owner: alice
    number: 4
    title: Reading list
`},
		{[]string{"project", "unpin", "acme/12"}, "acme/12 is not pinned\n", ""},
	}
	prev := readConfig(t, sys)
	for _, s := range steps {
		code, out, errOut := runApp(t, a, s.args...)
		if code != 0 {
			t.Fatalf("%v: exit code %d, stderr %q", s.args, code, errOut)
		}
		if out != s.wantOut {
			t.Errorf("%v: stdout = %q, want %q", s.args, out, s.wantOut)
		}
		want := s.wantConfig
		if want == "" {
			want = prev // no-op: file unchanged
		}
		if got := readConfig(t, sys); got != want {
			t.Errorf("%v: config =\n%s\nwant\n%s", s.args, got, want)
		}
		prev = readConfig(t, sys)
	}
}

func TestPinRejectsUnknownProjectsAndOwners(t *testing.T) {
	for _, tc := range []struct{ ref, wantErr string }{
		{"acme/7", "acme/7 is closed"},
		{"acme/99", "acme/99 not found"},
		{"globex/1", `no profile includes "globex"`},
		{"acme", `invalid project "acme": want <owner>/<number>`},
	} {
		t.Run(tc.ref, func(t *testing.T) {
			sys, gh := projectsMachine(t)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
			before := readConfig(t, sys)

			code, _, errOut := runApp(t, a, "project", "pin", tc.ref)

			if code == 0 || !strings.Contains(errOut, tc.wantErr) {
				t.Errorf("code=%d stderr=%q, want non-zero and %q", code, errOut, tc.wantErr)
			}
			if readConfig(t, sys) != before {
				t.Error("config changed")
			}
		})
	}
}

func TestProjectListWarnsAboutUnreachableOwnersAndListsTheRest(t *testing.T) {
	sys, gh := projectsMachine(t)
	gh.FailProjects("github.com", "tok-acme", "acme-oss", errors.New("Resource protected by organization SAML enforcement"))
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Err: errors.New("no oauth token found for alice")})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "project", "list")

	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	wantOut := `PROJECT  TITLE     PROFILE
acme/3   Platform  work
acme/12  Roadmap   work
`
	if out != wantOut {
		t.Errorf("stdout =\n%s\nwant\n%s", out, wantOut)
	}
	wantErr := `Warning: alice-labs (profile personal): no oauth token found for alice
Warning: alice (profile personal): no oauth token found for alice
Warning: acme-oss (profile work): Resource protected by organization SAML enforcement
`
	if errOut != wantErr {
		t.Errorf("stderr =\n%s\nwant\n%s", errOut, wantErr)
	}
}

// missingProjectScope is what the GitHub adapter returns for a token without
// the project scope.
func missingProjectScope() error {
	return &app.ScopeError{Scope: "read:project", Err: errors.New("GraphQL: Your token has not been granted the required scopes")}
}

func TestProjectListWarnsOncePerProfileAboutAMissingScope(t *testing.T) {
	sys, gh := projectsMachine(t)
	for _, owner := range []string{"acme", "acme-oss", "alice-acme"} {
		gh.FailProjects("github.com", "tok-acme", owner, missingProjectScope())
	}
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "project", "list")

	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	wantOut := `PROJECT       TITLE         PROFILE
alice-labs/1  Experiments   personal
alice/4       Reading list  personal
`
	if out != wantOut {
		t.Errorf("stdout =\n%s\nwant\n%s", out, wantOut)
	}
	wantErr := `Warning: profile work: token lacks the read:project scope; run "moonlink doctor" for the fix
`
	if errOut != wantErr {
		t.Errorf("stderr =\n%s\nwant\n%s", errOut, wantErr)
	}
}
