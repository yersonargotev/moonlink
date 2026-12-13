package desktop_test

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestSidebarShowsOnboardingUntilMoonLinkCanWork(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(t *testing.T, sys *fake.System)
		want    string
	}{
		{"gh missing", func(t *testing.T, sys *fake.System) {
			sys.Respond("gh --version", fake.Response{Err: exec.ErrNotFound})
		}, desktop.OnboardingGHMissing},
		{"nobody logged in to gh", func(t *testing.T, sys *fake.System) {
			sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(`{"hosts":{}}`)})
		}, desktop.OnboardingGHLogin},
		{"no config", func(t *testing.T, sys *fake.System) {
			if err := sys.Remove(sys.ConfigDir() + "/moonlink/config.yaml"); err != nil {
				t.Fatal(err)
			}
		}, desktop.OnboardingNoProfile},
		{"no profile in the config", func(t *testing.T, sys *fake.System) {
			sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", "profiles: []\n")
		}, desktop.OnboardingNoProfile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, sys, gh := healthyMachine(t)
			c.arrange(t, sys)

			got, err := desktop.New(a).Sidebar(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			if got.Onboarding == nil || got.Onboarding.Reason != c.want {
				t.Fatalf("Onboarding = %+v, want reason %q", got.Onboarding, c.want)
			}
			if got.Onboarding.Detail == "" {
				t.Error("Onboarding has no detail")
			}
			if len(got.Projects) != 0 {
				t.Errorf("Projects = %+v, want none", got.Projects)
			}
			if n := gh.BoardCalls(); n != 0 {
				t.Errorf("GitHub was called %d times before onboarding", n)
			}
		})
	}
}

func TestSidebarKeepsAPinnedProjectThatFailsWithItsError(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.FailBoard("github.com", "tok-acme", "acme", 12, errors.New("rate limited"))

	got, err := desktop.New(a).Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := desktop.PinnedProject{Ref: "acme/12", Owner: "acme", Number: 12, Title: "Roadmap (pinned title)", Profile: "work", Repos: []desktop.ProjectRepo{}}
	if len(got.Projects) != 2 || got.Projects[1].Ref != "alice-labs/3" {
		t.Fatalf("Projects = %+v, want acme/12 then alice-labs/3", got.Projects)
	}
	if p := got.Projects[0]; p.Error == "" || !strings.Contains(p.Error, "rate limited") {
		t.Errorf("Error = %q, want the board's error", p.Error)
	} else if p.Error, p.Problem = "", nil; !reflect.DeepEqual(p, want) {
		t.Errorf("Project = %+v, want %+v", p, want)
	}
}

const twoProfiles = `profiles:
  - name: personal
    user: alice
    organizations: [alice-labs]
  - name: work
    user: alice-acme
    organizations: [acme]
pinned:
  - owner: alice-labs
    number: 3
    title: Side project (pinned title)
  - owner: acme
    number: 12
    title: Roadmap (pinned title)
`

// healthyMachine has gh installed and logged in as both profiles' users,
// a config with two profiles, and a pinned project in each one's
// organization, visible only to that profile's token.
func healthyMachine(t *testing.T) (*app.App, *fake.System, *fake.GitHub) {
	t.Helper()
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfiles)
	sys.Respond("gh --version", fake.Response{Stdout: []byte("gh version 2.103.3 (2026-10-20)\n")})
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(`{"hosts":{"github.com":[
		{"active":true,"host":"github.com","login":"alice","scopes":"project, read:org, repo","state":"success"},
		{"active":false,"host":"github.com","login":"alice-acme","scopes":"project, read:org, repo","state":"success"}]}}`)})
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Stdout: []byte("tok-acme\n")})

	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-acme", fake.RoadmapBoard("alice-acme"))
	side := fake.RoadmapBoard("alice")
	side.Project = app.Project{ID: "PVT_3", Owner: "alice-labs", Number: 3, Title: "Side project", URL: "https://github.com/orgs/alice-labs/projects/3"}
	gh.SetBoard("github.com", "tok-alice", side)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), sys, gh
}

func TestSidebarListsPinnedProjectsByOwnerReadAsTheOwningProfile(t *testing.T) {
	a, _, _ := healthyMachine(t)

	got, err := desktop.New(a).Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	repos := []desktop.ProjectRepo{{Repo: "acme/api", Items: 4}, {Repo: "acme/web", Items: 5}}
	want := desktop.Sidebar{Projects: []desktop.PinnedProject{
		{Ref: "acme/12", Owner: "acme", Number: 12, Title: "Roadmap", Profile: "work", URL: "https://github.com/orgs/acme/projects/12", Repos: repos},
		{Ref: "alice-labs/3", Owner: "alice-labs", Number: 3, Title: "Side project", Profile: "personal", URL: "https://github.com/orgs/alice-labs/projects/3", Repos: repos},
	}, Repos: []desktop.PinnedRepository{}, MyWorkProblems: []desktop.Problem{}, UpdatedAt: "2026-01-05T09:00:00Z", RefreshMinutes: 5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sidebar =\n%+v\nwant\n%+v", got, want)
	}
}
