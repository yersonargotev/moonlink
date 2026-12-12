package cli_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestRepoPinAndUnpinPersistToConfigIdempotentlyKeepingComments(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", "# my profiles\n"+twoProfilesConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	steps := []struct {
		args       []string
		wantOut    string
		wantConfig string
	}{
		{[]string{"repo", "pin", "acme/web"}, "Pinned acme/web (profile work)\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: acme
    name: web
`},
		{[]string{"repo", "pin", "alice/dotfiles"}, "Pinned alice/dotfiles (profile personal)\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: acme
    name: web
  - owner: alice
    name: dotfiles
`},
		{[]string{"repo", "pin", "ACME/Web"}, "acme/web is already pinned\n", ""},
		{[]string{"repo", "unpin", "acme/web"}, "Unpinned acme/web\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: alice
    name: dotfiles
`},
		{[]string{"repo", "unpin", "acme/web"}, "acme/web is not pinned\n", ""},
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

func TestRepoPinOutsideEveryProfileNeedsAndSavesProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	before := readConfig(t, sys)

	code, _, errOut := runApp(t, a, "repo", "pin", "golang/go")
	if code == 0 || !strings.Contains(errOut, `no profile includes "golang"`) || !strings.Contains(errOut, "--profile") {
		t.Fatalf("code=%d stderr=%q, want non-zero naming --profile", code, errOut)
	}
	if readConfig(t, sys) != before {
		t.Fatal("config changed")
	}

	code, out, errOut := runApp(t, a, "repo", "pin", "golang/go", "--profile", "personal")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Pinned golang/go (profile personal)\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	want := before + `pinned_repos:
  - owner: golang
    name: go
    profile: personal
`
	if got := readConfig(t, sys); got != want {
		t.Errorf("config =\n%s\nwant\n%s", got, want)
	}
}

func TestRepoPinRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"acme"}, `invalid repository "acme": want <owner>/<name>`},
		{[]string{"golang/go", "--profile", "nobody"}, `no profile named "nobody"`},
		{[]string{"acme/web", "--profile", "nobody"}, `no profile named "nobody"`},
		{[]string{"acme/web", "--profile", "personal"}, "acme/web is read as profile work"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			sys, gh := healthyMachine(t)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
			before := readConfig(t, sys)

			code, _, errOut := runApp(t, a, append([]string{"repo", "pin"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.wantErr) {
				t.Errorf("code=%d stderr=%q, want non-zero and %q", code, errOut, tc.wantErr)
			}
			if readConfig(t, sys) != before {
				t.Error("config changed")
			}
		})
	}
}

const pinnedReposConfig = twoProfilesConfig + `# repositories in the sidebar
pinned_repos:
  - owner: acme
    name: web
  - owner: golang
    name: go
    profile: personal
`

type listedRepo struct {
	Repo    string `json:"repo"`
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Profile string `json:"profile"`
	Host    string `json:"host"`
	URL     string `json:"url"`
}

func TestRepoListPrintsPinnedRepositoriesWithTheirProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedReposConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "repo", "list")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := `REPOSITORY  PROFILE
acme/web    work
golang/go   personal
`
	if out != want {
		t.Errorf("stdout =\n%s\nwant\n%s", out, want)
	}

	code, out, errOut = runApp(t, a, "repo", "list", "--json")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got []listedRepo
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, out)
	}
	wantJSON := []listedRepo{
		{"acme/web", "acme", "web", "work", "github.com", "https://github.com/acme/web"},
		{"golang/go", "golang", "go", "personal", "github.com", "https://github.com/golang/go"},
	}
	if !slices.Equal(got, wantJSON) {
		t.Errorf("repos =\n%+v\nwant\n%+v", got, wantJSON)
	}
}

func TestRepoListWithNothingPinnedSaysHowToPin(t *testing.T) {
	sys, gh := healthyMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	_, out, _ := runApp(t, a, "repo", "list")
	if want := "No pinned repositories; pin one with `moonlink repo pin <owner>/<repo>`\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	_, out, _ = runApp(t, a, "repo", "list", "--json")
	if out != "[]\n" {
		t.Errorf("--json stdout = %q, want []", out)
	}
}

func TestDoctorPassesWithPinnedRepos(t *testing.T) {
	sys, gh := setUpMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", readConfig(t, sys)+`pinned_repos:
  - owner: acme
    name: web
  - owner: golang
    name: go
    profile: personal
`)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if code, r := doctorJSON(t, a); code != 0 || !r.OK {
		t.Fatalf("code=%d ok=%v, want 0/true: %+v", code, r.OK, r)
	}
}

func TestAConfigWithAnInvalidPinnedRepoDoesNotLoad(t *testing.T) {
	for _, tc := range []struct{ entry, wantErr string }{
		{"  - owner: golang\n    name: go\n", `pinned_repos golang/go: no profile includes "golang"`},
		{"  - owner: golang\n    name: go\n    profile: nobody\n", `pinned_repos golang/go: no profile named "nobody"`},
		{"  - owner: acme\n", "pinned_repos 1: owner and name are required"},
		{"  - owner: acme\n    name: web\n    title: Web\n", "field title not found"},
	} {
		t.Run(tc.wantErr, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig+"pinned_repos:\n"+tc.entry)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, _, errOut := runApp(t, a, "repo", "list")

			if code == 0 || !strings.Contains(errOut, tc.wantErr) {
				t.Errorf("code=%d stderr=%q, want non-zero and %q", code, errOut, tc.wantErr)
			}
		})
	}
}
