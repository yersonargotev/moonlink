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

	if code == 0 || !strings.Contains(errOut, "no origin remote here") || !strings.Contains(errOut, "-R <owner>/<repo>") {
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
