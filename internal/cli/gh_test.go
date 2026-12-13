package cli_test

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// workEnv is what gh gets to run as the work profile.
var workEnv = []string{"GH_HOST=github.com", "GH_TOKEN=tok-acme"}

// ghRun returns the one passed-through gh command sys recorded: the one
// attached to the terminal.
func ghRun(t *testing.T, sys *fake.System) app.Command {
	t.Helper()
	var found []app.Command
	for _, c := range sys.Commands() {
		if c.Name == "gh" && c.Interactive {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("gh ran attached %d times (%v), want once", len(found), found)
	}
	return found[0]
}

// ghMachine is healthyMachine in a clone whose origin is remote.
func ghMachine(t *testing.T, remote string) (*fake.System, *app.App) {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Respond("git remote get-url origin", fake.Response{Stdout: []byte(remote + "\n")})
	return sys, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// Every way origin can name the repository: HTTPS, SSH, and an SSH host
// alias, which ssh -G resolves to the real host as gh does.
func TestGHReadsTheOwnerFromEachFormOfOrigin(t *testing.T) {
	for _, remote := range []string{
		"git@github.com:acme/web.git",
		"ssh://git@github.com/acme/web.git",
		"git@github.com-work:acme/web.git",
	} {
		t.Run(remote, func(t *testing.T) {
			sys, a := ghMachine(t, remote)
			sys.Respond("ssh -G github.com-work", fake.Response{Stdout: []byte("user git\nhostname github.com\nport 22\n")})
			sys.Respond("gh repo view", fake.Response{})

			if code, _, errOut := runApp(t, a, "gh", "repo", "view"); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
				t.Errorf("env = %v, want GH_TOKEN of the work profile", c.Env)
			}
		})
	}
}

// An alias whose host no profile uses reaches no profile, even when the
// owner is in one: the token would be for the wrong host.
func TestGHRefusesAnOwnerOnAHostNoProfileUses(t *testing.T) {
	sys, a := ghMachine(t, "git@ghe-work:acme/web.git")
	sys.Respond("ssh -G ghe-work", fake.Response{Stdout: []byte("hostname ghe.acme.com\n")})

	code, _, errOut := runApp(t, a, "gh", "repo", "view")

	if code == 0 || !strings.Contains(errOut, `no profile includes "acme" on ghe.acme.com`) {
		t.Fatalf("exit %d, stderr %q; want the no-profile error naming the host", code, errOut)
	}
	if slices.ContainsFunc(sys.Commands(), func(c app.Command) bool { return c.Name == "gh" && c.Interactive }) {
		t.Error("gh ran; want it not to run")
	}
}

// -R, --repo, and GH_REPO name the repository gh acts on, in any form gh
// accepts, so they pick the profile and origin is not read.
func TestGHTakesTheOwnerFromTheRepoGHIsGiven(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		ghRepo string
	}{
		{"short flag", []string{"issue", "list", "-R", "acme/web"}, ""},
		{"short flag joined", []string{"issue", "list", "-Racme/web"}, ""},
		{"long flag", []string{"issue", "list", "--repo", "acme/web"}, ""},
		{"long flag with equals", []string{"issue", "list", "--repo=github.com/acme/web"}, ""},
		{"URL", []string{"issue", "list", "-R", "https://github.com/acme/web"}, ""},
		{"GH_REPO", []string{"issue", "list"}, "acme/web"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			if tc.ghRepo != "" {
				sys.SetEnv("GH_REPO", tc.ghRepo)
			}
			sys.Respond(strings.Join(append([]string{"gh"}, tc.args...), " "), fake.Response{})
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			if code, _, errOut := runApp(t, a, append([]string{"gh"}, tc.args...)...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
				t.Errorf("env = %v, want GH_TOKEN of the work profile", c.Env)
			}
		})
	}
}

// The profile's token replaces a GH_TOKEN the user exported, with a
// warning when it held another value.
func TestGHReplacesAnExportedTokenAndSaysSoWhenItDiffered(t *testing.T) {
	for _, tc := range []struct{ exported, wantErr string }{
		{"tok-other", "Warning: GH_TOKEN is replaced by the token of profile work (alice-acme) for acme\n"},
		{"tok-acme", ""},
	} {
		sys, a := ghMachine(t, "https://github.com/acme/web.git")
		sys.SetEnv("GH_TOKEN", tc.exported)
		sys.Respond("gh pr list", fake.Response{})

		code, _, errOut := runApp(t, a, "gh", "pr", "list")

		if code != 0 || errOut != tc.wantErr {
			t.Errorf("exported %s: exit %d, stderr %q, want %q", tc.exported, code, errOut, tc.wantErr)
		}
		if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
			t.Errorf("exported %s: env = %v, want the work profile's GH_TOKEN", tc.exported, c.Env)
		}
	}
}

// gh reads GH_ENTERPRISE_TOKEN for a GitHub Enterprise Server host, not
// GH_TOKEN.
func TestGHGivesAnEnterpriseHostItsOwnVariable(t *testing.T) {
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", `profiles:
  - name: corp
    host: ghe.acme.com
    user: alice-corp
    organizations: [acme]
`)
	sys.Respond("gh auth token -u alice-corp --hostname ghe.acme.com", fake.Response{Stdout: []byte("tok-corp\n")})
	sys.Respond("git remote get-url origin", fake.Response{Stdout: []byte("git@ghe.acme.com:acme/web.git\n")})
	sys.Respond("gh pr list", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys))

	if code, _, errOut := runApp(t, a, "gh", "pr", "list"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if c := ghRun(t, sys); !slices.Equal(c.Env, []string{"GH_HOST=ghe.acme.com", "GH_ENTERPRISE_TOKEN=tok-corp"}) {
		t.Errorf("env = %v, want GH_ENTERPRISE_TOKEN and GH_HOST for ghe.acme.com", c.Env)
	}
}

func TestGHOutsideACloneAsksForTheRepository(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("git remote get-url origin", fake.Response{Err: errors.New("exit status 2")})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "gh", "pr", "list")

	if code == 0 || !strings.Contains(errOut, "no origin remote here") || !strings.Contains(errOut, "run it in a clone, pass -R <owner>/<repo> to a command that takes it, or put --profile <name> first") {
		t.Fatalf("exit %d, stderr %q; want the no-origin error", code, errOut)
	}
}

func TestGHExitsWithGHsStatus(t *testing.T) {
	sys, a := ghMachine(t, "https://github.com/acme/web.git")
	sys.Respond("gh pr view 9", fake.Response{Err: exitStatus(4)})

	if code, out, errOut := runApp(t, a, "gh", "pr", "view", "9"); code != 4 || out != "" || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want gh's status 4 and nothing more", code, out, errOut)
	}
}

func TestGHWithoutGHSaysToInstallIt(t *testing.T) {
	sys, a := ghMachine(t, "https://github.com/acme/web.git")
	sys.Respond("gh pr list", fake.Response{Err: exec.ErrNotFound})

	if code, _, errOut := runApp(t, a, "gh", "pr", "list"); code == 0 || !strings.Contains(errOut, "gh is not installed; run moonlink setup") {
		t.Fatalf("exit %d, stderr %q; want the install hint", code, errOut)
	}
}

// gh reads hosts lowercased and takes any *.github.com host for
// github.com, so MoonLink must too, or gh would fall back to the active
// account for a token MoonLink set under another host.
func TestGHNormalizesHostsAsGHDoes(t *testing.T) {
	for _, tc := range []struct{ remote, sshG string }{
		{"https://GitHub.com/acme/web.git", ""},
		{"git@exito.github.com:acme/web.git", "hostname exito.github.com\n"},
		{"git@github-443:acme/web.git", "hostname ssh.github.com\n"},
	} {
		t.Run(tc.remote, func(t *testing.T) {
			sys, a := ghMachine(t, tc.remote)
			sys.Respond("ssh -G exito.github.com", fake.Response{Stdout: []byte(tc.sshG)})
			sys.Respond("ssh -G github-443", fake.Response{Stdout: []byte(tc.sshG)})
			sys.Respond("gh pr list", fake.Response{})

			if code, _, errOut := runApp(t, a, "gh", "pr", "list"); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
				t.Errorf("env = %v, want %v", c.Env, workEnv)
			}
		})
	}
}

// A flag value that merely starts with -R is gh's, not a repository.
func TestGHLeavesFlagValuesThatStartWithRAlone(t *testing.T) {
	sys, a := ghMachine(t, "https://github.com/acme/web.git")
	sys.Respond("gh pr comment 12 -b -R is required", fake.Response{})

	if code, _, errOut := runApp(t, a, "gh", "pr", "comment", "12", "-b", "-R is required"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
		t.Errorf("env = %v, want %v", c.Env, workEnv)
	}
}

func TestGHRunsAsTheProfileThatOwnsTheOriginRepository(t *testing.T) {
	sys, a := ghMachine(t, "https://github.com/acme/web.git")
	sys.Respond("gh pr list --state all", fake.Response{})

	code, out, errOut := runApp(t, a, "gh", "pr", "list", "--state", "all")

	if code != 0 || out != "" || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want a silent success", code, out, errOut)
	}
	if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
		t.Errorf("env = %v, want GH_TOKEN of the work profile", c.Env)
	}
}

// personalEnv is what gh gets to run as the personal profile.
var personalEnv = []string{"GH_HOST=github.com", "GH_TOKEN=tok-alice"}

// ghNoClone is healthyMachine in a directory with no origin remote.
func ghNoClone(t *testing.T) (*fake.System, *app.App) {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Respond("git remote get-url origin", fake.Response{Err: errors.New("exit status 2")})
	return sys, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// ghDidNotRun fails the test when a gh command ran attached to the terminal.
func ghDidNotRun(t *testing.T, sys *fake.System) {
	t.Helper()
	if slices.ContainsFunc(sys.Commands(), func(c app.Command) bool { return c.Name == "gh" && c.Interactive }) {
		t.Error("gh ran; want it not to run")
	}
}

// Outside a clone, a leading --profile picks the profile for a gh command
// that names no repository, and never reaches gh.
func TestGHRunsAsTheProfileGivenFirstWhenNoRepositoryResolves(t *testing.T) {
	for _, args := range [][]string{
		{"--profile", "personal", "api", "user"},
		{"--profile=personal", "api", "user"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			sys, a := ghNoClone(t)
			sys.Respond("gh api user", fake.Response{})

			if code, _, errOut := runApp(t, a, append([]string{"gh"}, args...)...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			c := ghRun(t, sys)
			if !slices.Equal(c.Env, personalEnv) {
				t.Errorf("env = %v, want %v", c.Env, personalEnv)
			}
			if !slices.Equal(c.Args, []string{"api", "user"}) {
				t.Errorf("gh args = %v, want [api user]", c.Args)
			}
		})
	}
}

// A --profile after the first argument is gh's own and passes through.
func TestGHPassesALaterProfileFlagToGH(t *testing.T) {
	sys, a := ghMachine(t, "https://github.com/acme/web.git")
	sys.Respond("gh api user --profile personal", fake.Response{})

	if code, _, errOut := runApp(t, a, "gh", "api", "user", "--profile", "personal"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	c := ghRun(t, sys)
	if !slices.Equal(c.Args, []string{"api", "user", "--profile", "personal"}) {
		t.Errorf("gh args = %v, want --profile passed through", c.Args)
	}
	if !slices.Equal(c.Env, workEnv) {
		t.Errorf("env = %v, want %v (origin's profile)", c.Env, workEnv)
	}
}

// A repository owner in no profile runs as the profile --profile names.
func TestGHRunsAsTheProfileGivenForAnOwnerInNoProfile(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		ghRepo string
		origin string
	}{
		{"repo flag", []string{"issue", "list", "-R", "oss/tool"}, "", ""},
		{"GH_REPO", []string{"issue", "list"}, "oss/tool", ""},
		{"origin", []string{"issue", "list"}, "", "https://github.com/oss/tool.git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			sys.Respond("git remote get-url origin", fake.Response{Stdout: []byte(tc.origin + "\n")})
			if tc.ghRepo != "" {
				sys.SetEnv("GH_REPO", tc.ghRepo)
			}
			sys.Respond(strings.Join(append([]string{"gh"}, tc.args...), " "), fake.Response{})
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			if code, _, errOut := runApp(t, a, append([]string{"gh", "--profile", "personal"}, tc.args...)...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if c := ghRun(t, sys); !slices.Equal(c.Env, personalEnv) {
				t.Errorf("env = %v, want %v", c.Env, personalEnv)
			}
		})
	}
}

// When a profile includes the resolved owner, --profile is refused and the
// error names that profile, as assign does, even when it names that same
// profile.
func TestGHRefusesProfileForAnOwnerAProfileIncludes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		ghRepo  string
		profile string
	}{
		{"repo flag, other profile", []string{"issue", "list", "-R", "acme/web"}, "", "personal"},
		{"GH_REPO, other profile", []string{"issue", "list"}, "acme/web", "personal"},
		{"origin, other profile", []string{"pr", "list"}, "", "personal"},
		{"origin, same profile", []string{"pr", "list"}, "", "work"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, a := ghMachine(t, "https://github.com/acme/web.git")
			if tc.ghRepo != "" {
				sys.SetEnv("GH_REPO", tc.ghRepo)
			}

			code, _, errOut := runApp(t, a, append([]string{"gh", "--profile", tc.profile}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, `"acme" is in profile work`) || !strings.Contains(errOut, "drop --profile") {
				t.Fatalf("exit %d, stderr %q; want the error naming profile work", code, errOut)
			}
			ghDidNotRun(t, sys)
		})
	}
}

// An unknown profile fails before gh runs and names the configured ones.
func TestGHRefusesAnUnknownProfile(t *testing.T) {
	sys, a := ghNoClone(t)

	code, _, errOut := runApp(t, a, "gh", "--profile", "nope", "api", "user")

	if code == 0 || !strings.Contains(errOut, `no profile named "nope"`) || !strings.Contains(errOut, "personal, work") {
		t.Fatalf("exit %d, stderr %q; want the unknown-profile error listing personal, work", code, errOut)
	}
	ghDidNotRun(t, sys)
}

// A leading --profile with no name is an error, not a profile named "".
func TestGHRefusesAProfileFlagWithoutAName(t *testing.T) {
	for _, args := range [][]string{{"--profile"}, {"--profile="}, {"--profile=", "api", "user"}} {
		sys, a := ghNoClone(t)

		code, _, errOut := runApp(t, a, append([]string{"gh"}, args...)...)

		if code == 0 || !strings.Contains(errOut, "--profile needs a profile name") {
			t.Errorf("%v: exit %d, stderr %q; want the missing-name error", args, code, errOut)
		}
		ghDidNotRun(t, sys)
	}
}

// The chosen profile's token is for its own host; a repository on another
// host would get the wrong token, so it is refused.
func TestGHRefusesAProfileOnAnotherHostThanTheRepository(t *testing.T) {
	sys, a := ghNoClone(t)

	code, _, errOut := runApp(t, a, "gh", "--profile", "personal", "issue", "list", "-R", "ghe.acme.com/oss/tool")

	if code == 0 || !strings.Contains(errOut, "profile personal is on github.com, not ghe.acme.com") {
		t.Fatalf("exit %d, stderr %q; want the host mismatch error", code, errOut)
	}
	ghDidNotRun(t, sys)
}

// The agent guide describes a leading --profile for moonlink gh and no
// longer sends agents to -R for a repository gh takes only positionally.
func TestAgentGuideDescribesGHProfile(t *testing.T) {
	code, out, errOut := run(t, "skill", "show")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"moonlink gh --profile <name> api user", "moonlink gh --profile <name> repo view <owner>/<repo>", "drop --profile"} {
		if !strings.Contains(out, want) {
			t.Errorf("the guide lacks %q", want)
		}
	}
	if strings.Contains(out, "so pass `-R` there") {
		t.Error("the guide still advises -R for gh repo view <owner>/<repo>")
	}
}

// collaboratorConfig is twoProfilesConfig with work also reaching the
// repositories of vtex-sites, an owner alice-acme is only a collaborator of.
const collaboratorConfig = `profiles:
  - name: personal
    user: alice
    organizations: [alice-labs]
  - name: work
    host: github.com
    user: alice-acme
    organizations: [acme, acme-oss]
    collaborator_owners: [vtex-sites]
`

// A collaborator owner routes moonlink gh to its profile like an
// organization does, and a --profile for it is refused the same way.
func TestGHRunsACollaboratorOwnerAsItsProfile(t *testing.T) {
	sys, a := ghNoClone(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", collaboratorConfig)
	sys.Respond("gh pr list -R vtex-sites/exito.store", fake.Response{})

	if code, _, errOut := runApp(t, a, "gh", "pr", "list", "-R", "vtex-sites/exito.store"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if c := ghRun(t, sys); !slices.Equal(c.Env, workEnv) {
		t.Errorf("env = %v, want GH_TOKEN of the work profile", c.Env)
	}

	sys, a = ghNoClone(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", collaboratorConfig)
	code, _, errOut := runApp(t, a, "gh", "--profile", "personal", "pr", "list", "-R", "vtex-sites/exito.store")
	if code == 0 || !strings.Contains(errOut, `"vtex-sites" is in profile work`) {
		t.Fatalf("exit %d, stderr %q; want --profile refused naming profile work", code, errOut)
	}
	ghDidNotRun(t, sys)
}

// pinnedOSSConfig is twoProfilesConfig with oss/tool, an owner no profile
// includes, pinned as the personal profile.
const pinnedOSSConfig = twoProfilesConfig + `pinned_repos:
  - owner: oss
    name: tool
    profile: personal
`

// For a repository no profile includes, moonlink gh runs as the profile
// saved with its pin, whether -R or origin names it; a leading --profile
// still chooses, and another repository of that owner still fails.
func TestGHRunsAPinnedRepositoryAsItsSavedProfile(t *testing.T) {
	for _, tc := range []struct {
		name, origin string
		args         []string
		want         []string
	}{
		{"repo flag", "", []string{"pr", "list", "-R", "oss/tool"}, personalEnv},
		{"origin", "git@github.com:oss/tool.git", []string{"pr", "list"}, personalEnv},
		{"origin, case differs", "https://github.com/OSS/Tool.git", []string{"pr", "list"}, personalEnv},
		{"--profile wins", "", []string{"--profile", "work", "pr", "list", "-R", "oss/tool"}, workEnv},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, a := ghNoClone(t)
			if tc.origin != "" {
				sys, a = ghMachine(t, tc.origin)
			}
			sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedOSSConfig)
			ghArgs := tc.args
			if ghArgs[0] == "--profile" {
				ghArgs = ghArgs[2:]
			}
			sys.Respond("gh "+strings.Join(ghArgs, " "), fake.Response{})

			if code, _, errOut := runApp(t, a, append([]string{"gh"}, tc.args...)...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if c := ghRun(t, sys); !slices.Equal(c.Env, tc.want) {
				t.Errorf("env = %v, want %v", c.Env, tc.want)
			}
		})
	}

	sys, a := ghNoClone(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedOSSConfig)
	code, _, errOut := runApp(t, a, "gh", "pr", "list", "-R", "oss/other")
	if code == 0 || !strings.Contains(errOut, `no profile includes "oss" on github.com`) {
		t.Fatalf("exit %d, stderr %q; want the no-profile error for an unpinned repository", code, errOut)
	}
	ghDidNotRun(t, sys)
}
