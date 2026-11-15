package cli_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func linkMachine(t *testing.T) (*fake.GitHub, func(args ...string) (int, string, string)) {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	return gh, func(args ...string) (int, string, string) { return runApp(t, a, args...) }
}

func TestProjectLinkReposAndUnlinkRoundTripIdempotently(t *testing.T) {
	gh, run := linkMachine(t)

	steps := []struct {
		args    []string
		wantOut string
	}{
		{[]string{"project", "repos", "acme/12"}, "No repositories linked to acme/12\n"},
		{[]string{"project", "link", "acme/12", "acme/web"}, "Linked acme/web to acme/12\n"},
		{[]string{"project", "link", "acme/12", "acme/web"}, "acme/web is already linked to acme/12\n"},
		{[]string{"project", "link", "acme/12", "acme/api"}, "Linked acme/api to acme/12\n"},
		{[]string{"project", "repos", "acme/12"}, "acme/api\nacme/web\n"},
		{[]string{"project", "unlink", "acme/12", "acme/web"}, "Unlinked acme/web from acme/12\n"},
		{[]string{"project", "unlink", "acme/12", "acme/web"}, "acme/web is not linked to acme/12\n"},
		{[]string{"project", "repos", "acme/12"}, "acme/api\n"},
	}
	for _, s := range steps {
		code, out, errOut := run(s.args...)
		if code != 0 || out != s.wantOut {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q; want stdout %q", s.args, code, out, errOut, s.wantOut)
		}
	}
	want := []string{
		"tok-acme LinkRepo PVT_12 acme/web",
		"tok-acme LinkRepo PVT_12 acme/api",
		"tok-acme UnlinkRepo PVT_12 acme/web",
	}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q (no call when nothing changes)", got, want)
	}
}

func TestProjectReposJSON(t *testing.T) {
	_, run := linkMachine(t)
	run("project", "link", "acme/12", "acme/web")

	code, out, errOut := run("project", "repos", "acme/12", "--json")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got []struct{ Repo, URL string }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if len(got) != 1 || got[0].Repo != "acme/web" || got[0].URL != "https://github.com/acme/web" {
		t.Errorf("repos = %+v", got)
	}
}

func TestProjectReposJSONIsAnEmptyArrayWhenNoneLinked(t *testing.T) {
	_, run := linkMachine(t)

	if code, out, _ := run("project", "repos", "acme/12", "--json"); code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("exit %d, stdout %q, want []", code, out)
	}
}

func TestProjectLinkRejectsAnInvalidRepository(t *testing.T) {
	gh, run := linkMachine(t)

	code, _, errOut := run("project", "link", "acme/12", "web")

	if code == 0 || !strings.Contains(errOut, "want <owner>/<name>") {
		t.Errorf("exit %d, stderr %q, want the repository format error", code, errOut)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestProjectLinkReportsGitHubFailures(t *testing.T) {
	gh, run := linkMachine(t)
	gh.FailMutation("LinkRepo", errors.New("repository owner must match the project owner"))

	code, _, errOut := run("project", "link", "acme/12", "bob/tool")

	if code == 0 || !strings.Contains(errOut, "link bob/tool to acme/12") || !strings.Contains(errOut, "must match") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestIssueCreateWorksInAnEmptyProjectThroughALinkedRepo(t *testing.T) {
	sys, gh := healthyMachine(t)
	b := roadmapBoard()
	b.Items = nil
	gh.SetBoard("github.com", "tok-acme", b)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/web", "--title", "First")
	if code == 0 || !strings.Contains(errOut, "moonlink project link") {
		t.Fatalf("before linking: exit %d, stderr %q, want the hint to link a repository", code, errOut)
	}
	if code, _, errOut := runApp(t, a, "project", "link", "acme/12", "acme/web"); code != 0 {
		t.Fatalf("link: exit %d, stderr %q", code, errOut)
	}
	if code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "web", "--title", "First"); code != 0 {
		t.Fatalf("after linking: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
