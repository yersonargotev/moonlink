package cli_test

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// apmRun returns the one apm install command sys recorded.
func apmRun(t *testing.T, sys *fake.System) app.Command {
	t.Helper()
	var found []app.Command
	for _, c := range sys.Commands() {
		if c.Name == "apm" {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("apm ran %d times (%v), want once", len(found), found)
	}
	return found[0]
}

func TestPackagesInstallGivesApmEachProfilesTokenPerOwner(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("apm install", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "packages", "install")

	if code != 0 || out != "" || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want a silent success", code, out, errOut)
	}
	c := apmRun(t, sys)
	if !c.Interactive {
		t.Error("apm install should be attached to the terminal")
	}
	want := []string{
		"GITHUB_APM_PAT_ALICE_LABS=tok-alice",
		"GITHUB_APM_PAT_ALICE=tok-alice",
		"GITHUB_APM_PAT_ACME=tok-acme",
		"GITHUB_APM_PAT_ACME_OSS=tok-acme",
		"GITHUB_APM_PAT_ALICE_ACME=tok-acme",
	}
	if !slices.Equal(c.Env, want) {
		t.Errorf("env = %v\nwant  %v", c.Env, want)
	}
}

func TestPackagesInstallForwardsArgumentsAfterDash(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("apm install --frozen --target claude", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if code, _, errOut := runApp(t, a, "packages", "install", "--", "--frozen", "--target", "claude"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	apmRun(t, sys)
}

func TestPackagesInstallRefusesArgumentsItWouldMisread(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"before the dash", []string{"acme/kit"}, `after "--"`},
		{"global short", []string{"--", "-g"}, "current repository only"},
		{"global long", []string{"--", "--global"}, "current repository only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, _, errOut := runApp(t, a, append([]string{"packages", "install"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stderr %q; want an error mentioning %q", code, errOut, tc.want)
			}
			if got := sys.Commands(); len(got) != 0 {
				t.Errorf("ran %v, want nothing", got)
			}
		})
	}
}

func TestPackagesInstallLeavesAVariableTheUserSetAlone(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.SetEnv("GITHUB_APM_PAT_ACME", "mine")
	sys.Respond("apm install", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if code, _, errOut := runApp(t, a, "packages", "install"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, kv := range apmRun(t, sys).Env {
		if strings.HasPrefix(kv, "GITHUB_APM_PAT_ACME=") {
			t.Errorf("env overrides the user's variable with %q", kv)
		}
	}
}

func TestPackagesInstallWarnsAndGoesOnWhenAProfileHasNoToken(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Err: errors.New("no oauth token found for alice-acme")})
	sys.Respond("apm install", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "packages", "install")

	if code != 0 || !strings.Contains(errOut, "Warning: profile work gets no token") {
		t.Errorf("exit %d, stderr %q; want success with a warning about profile work", code, errOut)
	}
	want := []string{"GITHUB_APM_PAT_ALICE_LABS=tok-alice", "GITHUB_APM_PAT_ALICE=tok-alice"}
	if got := apmRun(t, sys).Env; !slices.Equal(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestPackagesInstallWarnsWhenTwoHostsShareAnOwnerName(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", `profiles:
  - name: cloud
    user: alice
    organizations: [acme]
  - name: server
    host: ghe.example.com
    user: alice-ghe
    organizations: [acme]
`)
	sys.Respond("gh auth token -u alice-ghe --hostname ghe.example.com", fake.Response{Stdout: []byte("tok-ghe\n")})
	sys.Respond("apm install", fake.Response{})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "packages", "install")

	if code != 0 || !strings.Contains(errOut, "Warning: acme on ghe.example.com gets no token: GITHUB_APM_PAT_ACME already holds the one for github.com") {
		t.Errorf("exit %d, stderr %q; want a warning about acme on ghe.example.com", code, errOut)
	}
	want := []string{"GITHUB_APM_PAT_ACME=tok-alice", "GITHUB_APM_PAT_ALICE=tok-alice", "GITHUB_APM_PAT_ALICE_GHE=tok-ghe"}
	if got := apmRun(t, sys).Env; !slices.Equal(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

// exitStatus stands in for *exec.ExitError, which only a real process makes.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitStatus) ExitCode() int { return int(e) }

func TestPackagesInstallExitsWithApmsStatus(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("apm install", fake.Response{Err: fmt.Errorf("apm install: %w", exitStatus(2))})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "packages", "install")

	if code != 2 || out != "" || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want apm's status 2 and nothing added to its own report", code, out, errOut)
	}
}

func TestPackagesInstallPointsAtSetupWhenApmIsMissing(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("apm install", fake.Response{Err: fmt.Errorf("apm install: %w", exec.ErrNotFound)})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "packages", "install")

	if code != 1 || !strings.Contains(errOut, "apm is not installed; run moonlink setup") {
		t.Errorf("exit %d, stderr %q; want a pointer to moonlink setup", code, errOut)
	}
}
