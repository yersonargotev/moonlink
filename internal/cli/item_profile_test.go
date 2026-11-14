package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// profiledItem is the part of the list item schema that says which profile
// an item was read as. Profile is a pointer so a missing key is not "".
type profiledItem struct {
	Key     string  `json:"key"`
	Project string  `json:"project"`
	Profile *string `json:"profile"`
}

func (p profiledItem) profile(t *testing.T) string {
	t.Helper()
	if p.Profile == nil {
		t.Fatalf("%s in %s has no profile key", p.Key, p.Project)
	}
	return *p.Profile
}

// profiledItems runs args plus --json on a and decodes the listed items.
func profiledItems(t *testing.T, a *app.App, args ...string) []profiledItem {
	t.Helper()
	code, out, errOut := runApp(t, a, append(args, "--json")...)
	if code != 0 {
		t.Fatalf("%v: exit code %d, stderr %q", args, code, errOut)
	}
	var got []profiledItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, out)
	}
	return got
}

func TestListWithProjectNamesTheProfileOfEachItem(t *testing.T) {
	a := acrossApp(t)
	for _, tc := range []struct{ kind, ref, want string }{
		{"issue", "acme/12", "work"},
		{"pr", "acme/12", "work"}, // project items and related pull requests
		{"issue", "alice-labs/1", "personal"},
	} {
		items := profiledItems(t, a, tc.kind, "list", "--all", "--project", tc.ref)
		if len(items) == 0 {
			t.Fatalf("%s list --project %s printed no items", tc.kind, tc.ref)
		}
		for _, it := range items {
			if got := it.profile(t); got != tc.want {
				t.Errorf("%s list --project %s: %s has profile %q, want %q", tc.kind, tc.ref, it.Key, got, tc.want)
			}
		}
	}
}

// Without --project the list spans profiles; each item names its own, as
// `project list --json` names it for the item's project.
func TestListWithoutProjectNamesTheProfileOfEachItem(t *testing.T) {
	a := acrossApp(t)
	want := map[string]string{"alice-labs/1": "personal", "acme/3": "work", "acme/12": "work"}
	for _, kind := range []string{"issue", "pr"} {
		seen := map[string]bool{}
		for _, it := range profiledItems(t, a, kind, "list", "--all") {
			seen[it.Project] = true
			if got := it.profile(t); got != want[it.Project] {
				t.Errorf("%s list: %s in %s has profile %q, want %q", kind, it.Key, it.Project, got, want[it.Project])
			}
		}
		if !seen["acme/3"] || !seen["acme/12"] {
			t.Errorf("%s list covered the projects %v, want acme/3 and acme/12 among them", kind, seen)
		}
	}
}

// A project two profiles reach is listed once per profile; the copies of
// one item differ by profile.
func TestListWithoutProjectTellsTheCopiesOfASharedProjectApartByProfile(t *testing.T) {
	sys, gh := acrossMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml",
		strings.Replace(twoProfilesConfig, "organizations: [alice-labs]", "organizations: [alice-labs, acme]", 1))
	roadmap := app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"}
	gh.SetProjects("github.com", "tok-alice", "acme", roadmap)
	gh.SetBoard("github.com", "tok-alice", app.Board{Project: roadmap, Items: []app.Item{
		{ID: "PVTI_18", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: []string{"alice-acme"}},
	}})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	got := []string{}
	for _, it := range profiledItems(t, a, "issue", "list", "--all") {
		if it.Project == "acme/12" && it.Key == "acme/web#18" {
			got = append(got, it.profile(t))
		}
	}
	if want := []string{"personal", "work"}; !reflect.DeepEqual(got, want) {
		t.Errorf("profiles of the copies of acme/web#18 in acme/12 = %v, want %v", got, want)
	}
}

func TestIssueWritesWithJSONNameTheProfile(t *testing.T) {
	for name, args := range map[string][]string{
		"status": {"issue", "status", "acme/web#18", "Done", "--project", "acme/12", "--json"},
		"create": {"issue", "create", "--project", "acme/12", "--repo", "acme/api", "--title", "Cache tokens", "--json"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := roadmapApp(t)

			code, out, errOut := runApp(t, a, args...)

			if code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, errOut)
			}
			if got := decode[map[string]any](t, out)["profile"]; got != "work" {
				t.Errorf("profile = %v, want work:\n%s", got, out)
			}
		})
	}
}
