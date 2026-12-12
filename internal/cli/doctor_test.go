package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/cli"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func runApp(t *testing.T, a *app.App, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = cli.Run(context.Background(), a, args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

const twoProfilesConfig = `profiles:
  - name: personal
    user: alice
    organizations: [alice-labs]
  - name: work
    host: github.com
    user: alice-acme
    organizations: [acme, acme-oss]
`

const apmVersion = "Agent Package Manager (APM) CLI version 0.35.1"

const allScopes = "admin:public_key, admin:ssh_signing_key, gist, project, read:org, repo"

// healthyMachine scripts gh for two accounts on github.com (alice active)
// with every required scope, and grants each org only to its own token.
func healthyMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig)
	sys.Respond("gh --version", fake.Response{Stdout: []byte("gh version 2.103.3 (2026-10-20)\n")})
	sys.Respond("apm --version", fake.Response{Stdout: []byte(apmVersion + "\n")})
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(allScopes, allScopes))})
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Stdout: []byte("tok-acme\n")})

	gh := fake.NewGitHub()
	gh.SetOrgAccess("github.com", "tok-alice", "alice-labs", app.OrgAccessOK)
	gh.SetOrgAccess("github.com", "tok-acme", "acme", app.OrgAccessOK)
	gh.SetOrgAccess("github.com", "tok-acme", "acme-oss", app.OrgAccessOK)
	return sys, gh
}

// setUpMachine is healthyMachine after a full `moonlink setup --yes`: keys,
// aliases, uploads, git rewrites, and signing are in place for both
// profiles.
func setUpMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	m, a := newSetupMachine(t)
	if code, out, errOut := runAppIn(t, a, "", "setup", "--yes"); code != 0 {
		t.Fatalf("setup: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	return m.sys, m.gh
}

func authStatus(aliceScopes, acmeScopes string) string {
	return `{"hosts":{"github.com":[
  {"active":true,"host":"github.com","login":"alice","scopes":"` + aliceScopes + `","state":"success","tokenSource":"keyring"},
  {"active":false,"host":"github.com","login":"alice-acme","scopes":"` + acmeScopes + `","state":"success","tokenSource":"keyring"}]}}`
}

type jsonReport struct {
	OK       bool  `json:"ok"`
	APIOK    *bool `json:"apiOk"`
	Profiles []struct {
		Name   string `json:"name"`
		Host   string `json:"host"`
		User   string `json:"user"`
		OK     bool   `json:"ok"`
		APIOK  *bool  `json:"apiOk"`
		Checks []struct {
			ID     string   `json:"id"`
			Area   string   `json:"area"`
			Org    string   `json:"org"`
			Status string   `json:"status"`
			Detail string   `json:"detail"`
			Fix    []string `json:"fix"`
		} `json:"checks"`
	} `json:"profiles"`
	Optional []struct {
		ID     string   `json:"id"`
		Area   *string  `json:"area"`
		Status string   `json:"status"`
		Detail string   `json:"detail"`
		Fix    []string `json:"fix"`
	} `json:"optional"`
}

func doctorJSON(t *testing.T, a *app.App) (int, jsonReport) {
	t.Helper()
	code, out, errOut := runApp(t, a, "doctor", "--json")
	var r jsonReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("stdout is not JSON: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	return code, r
}

func TestDoctorJSONPassesHealthyProfilesOnSameHost(t *testing.T) {
	sys, gh := setUpMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, r := doctorJSON(t, a)

	if code != 0 || !r.OK {
		t.Fatalf("code=%d ok=%v, want 0/true: %+v", code, r.OK, r)
	}
	if r.APIOK == nil || !*r.APIOK {
		t.Errorf("root apiOk = %v, want true", r.APIOK)
	}
	type row struct{ profile, id, org, area, status string }
	var got []row
	for _, p := range r.Profiles {
		if p.APIOK == nil || !*p.APIOK {
			t.Errorf("%s apiOk = %v, want true", p.Name, p.APIOK)
		}
		for _, c := range p.Checks {
			got = append(got, row{p.Name, c.ID, c.Org, c.Area, c.Status})
		}
	}
	want := []row{
		{"personal", "gh_installed", "", "api", "pass"},
		{"personal", "logged_in", "", "api", "pass"},
		{"personal", "scopes", "", "api", "pass"},
		{"personal", "sso", "alice-labs", "api", "pass"},
		{"personal", "git_scopes", "", "git", "pass"},
		{"personal", "ssh_key", "", "git", "pass"},
		{"personal", "ssh_alias", "", "git", "pass"},
		{"personal", "ssh_upload", "", "git", "pass"},
		{"personal", "git_rewrites", "", "git", "pass"},
		{"personal", "commit_signing", "", "git", "pass"},
		{"work", "gh_installed", "", "api", "pass"},
		{"work", "logged_in", "", "api", "pass"},
		{"work", "scopes", "", "api", "pass"},
		{"work", "sso", "acme", "api", "pass"},
		{"work", "sso", "acme-oss", "api", "pass"},
		{"work", "git_scopes", "", "git", "pass"},
		{"work", "ssh_key", "", "git", "pass"},
		{"work", "ssh_alias", "", "git", "pass"},
		{"work", "ssh_upload", "", "git", "pass"},
		{"work", "git_rewrites", "", "git", "pass"},
		{"work", "commit_signing", "", "git", "pass"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("checks =\n%v\nwant\n%v", got, want)
	}
	if r.Optional[0].Area != nil {
		t.Errorf("optional apm check has area %q, want none", *r.Optional[0].Area)
	}
	if r.Profiles[0].Host != "github.com" || r.Profiles[1].User != "alice-acme" {
		t.Errorf("profile identity wrong: %+v", r.Profiles)
	}
}

func TestDoctorWithoutConfigExplainsWhereToCreateIt(t *testing.T) {
	sys := fake.NewSystem(t)
	a := fake.NewApp(t, fake.WithSystem(sys))

	code, _, errOut := runApp(t, a, "doctor")

	if code == 0 {
		t.Fatal("exit code 0, want non-zero")
	}
	for _, want := range []string{filepath.Join(sys.ConfigDir(), "moonlink", "config.yaml"), "profiles:"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr = %q, want it to mention %q", errOut, want)
		}
	}
}

// The install hint matches what setup would run on the platform: Homebrew
// on macOS, winget on Windows, and the install docs on Linux.
func TestDoctorReportsMissingGhWithInstallCommandPerOS(t *testing.T) {
	for _, tc := range []struct{ platform, want, notWant string }{
		{"darwin", "run: brew install gh", "winget"},
		{"windows", "run: winget install --id GitHub.cli --exact --source winget", "brew"},
		{"linux", "https://github.com/cli/cli/blob/trunk/docs/install_linux.md", "install gh\n"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			sys.SetPlatform(tc.platform)
			sys.Respond("gh --version", fake.Response{Err: fmt.Errorf("gh --version: %w", exec.ErrNotFound)})
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, out, _ := runApp(t, a, "doctor")

			if code == 0 {
				t.Fatal("exit code 0, want non-zero")
			}
			for _, want := range []string{
				"personal (alice on github.com)",
				"✗ gh installed",
				tc.want,
				"- logged in",
				"- SSO acme",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout missing %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, tc.notWant) {
				t.Errorf("stdout should not mention %q on %s:\n%s", tc.notWant, tc.platform, out)
			}
			if got := sys.Commands(); len(got) != 2 {
				t.Errorf("ran %v, want only gh --version and apm --version", got)
			}
		})
	}
}

func TestDoctorReportsLoggedOutAccountAndUnauthorizedSSO(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(`{"hosts":{"github.com":[
  {"active":true,"host":"github.com","login":"alice-acme","scopes":"` + allScopes + `","state":"success"}]}}`)})
	gh.SetOrgAccess("github.com", "tok-acme", "acme-oss", app.OrgAccessSSORequired)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, _ := runApp(t, a, "doctor")

	if code == 0 {
		t.Fatal("exit code 0, want non-zero")
	}
	for _, want := range []string{
		"✗ logged in: alice is not logged in to github.com",
		"run: gh auth login -h github.com -p ssh --skip-ssh-key -w -s repo,read:org,project,admin:public_key,admin:ssh_signing_key",
		"✓ SSO acme: authorized",
		"✗ SSO acme-oss: token not authorized for SAML SSO; sign in at https://github.com/orgs/acme-oss/sso",
		"run: gh auth refresh -h github.com\n",
		"Some checks failed.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestDoctorPrintsChecklistPerProfile(t *testing.T) {
	sys, gh := setUpMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "doctor")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	want := `personal (alice on github.com)
  ✓ gh installed: gh version 2.103.3 (2026-10-20)
  ✓ logged in: alice on github.com
  ✓ scopes: repo, read:org, project
  ✓ SSO alice-labs: authorized
  Git over SSH
    ✓ git scopes: admin:public_key, admin:ssh_signing_key
    ✓ SSH key: ~/.ssh/id_ed25519_personal
    ✓ SSH alias: Host github.com-personal
    ✓ key on GitHub: authentication and signing
    ✓ git rewrites: git@github.com:alice-labs/, git@github.com:alice/ via github.com-personal
    ✓ commit signing: SSH key ~/.ssh/id_ed25519_personal.pub

work (alice-acme on github.com)
  ✓ gh installed: gh version 2.103.3 (2026-10-20)
  ✓ logged in: alice-acme on github.com
  ✓ scopes: repo, read:org, project
  ✓ SSO acme: authorized
  ✓ SSO acme-oss: authorized
  Git over SSH
    ✓ git scopes: admin:public_key, admin:ssh_signing_key
    ✓ SSH key: ~/.ssh/id_ed25519_work
    ✓ SSH alias: Host github.com-work
    ✓ key on GitHub: authentication and signing
    ✓ git rewrites: git@github.com:acme/, git@github.com:acme-oss/, git@github.com:alice-acme/ via github.com-work
    ✓ commit signing: SSH key ~/.ssh/id_ed25519_work.pub

Optional
  ✓ apm installed: Agent Package Manager (APM) CLI version 0.35.1

All checks passed.
`
	if out != want {
		t.Errorf("stdout =\n%s\nwant\n%s", out, want)
	}
}

func TestDoctorMakesNoWritesAndRunsOnlyReadOnlyCommands(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus("repo", "repo"))})
	gh.SetOrgAccess("github.com", "tok-acme", "acme", app.OrgAccessSSORequired)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	before := snapshot(t, sys.Home())

	runApp(t, a, "doctor")
	runApp(t, a, "doctor", "--json")

	readOnly := []string{
		"gh --version",
		"apm --version",
		"gh auth status --json hosts",
		"gh auth token -u alice --hostname github.com",
		"gh auth token -u alice-acme --hostname github.com",
	}
	for _, c := range sys.Commands() {
		if !slices.Contains(readOnly, c.String()) {
			t.Errorf("doctor ran %q, which is not a known read-only command", c)
		}
	}
	if after := snapshot(t, sys.Home()); !maps.Equal(before, after) {
		t.Errorf("home changed:\nbefore %v\nafter  %v", before, after)
	}
}

// snapshot maps every file under root to its contents.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		files[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// The scopes check covers only what the API needs, and git_scopes what only
// setup needs; each fix refreshes its own missing scopes, switching to an
// inactive account and back. A missing API scope makes apiOk false for the
// profile and the root.
func TestDoctorReportsMissingScopesWithFixForActiveAndInactiveAccounts(t *testing.T) {
	sys, gh := setUpMachine(t)
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(
		"gist, read:org, repo",
		"admin:public_key, gist, project, read:org, repo",
	))})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, r := doctorJSON(t, a)

	if code != 1 || r.OK || r.APIOK == nil || *r.APIOK {
		t.Fatalf("code=%d ok=%v apiOk=%v, want 1/false/false", code, r.OK, r.APIOK)
	}
	type row struct{ profile, id, area, status, detail, fix string }
	var got []row
	for _, p := range r.Profiles {
		for _, c := range p.Checks {
			if c.ID == "scopes" || c.ID == "git_scopes" {
				got = append(got, row{p.Name, c.ID, c.Area, c.Status, c.Detail, strings.Join(c.Fix, "; ")})
			}
		}
	}
	want := []row{
		{"personal", "scopes", "api", "fail", "missing project", "gh auth refresh -h github.com -s project"},
		{"personal", "git_scopes", "git", "fail", "missing admin:public_key, admin:ssh_signing_key",
			"gh auth refresh -h github.com -s admin:public_key,admin:ssh_signing_key"},
		{"work", "scopes", "api", "pass", "repo, read:org, project", ""},
		{"work", "git_scopes", "git", "fail", "missing admin:ssh_signing_key",
			"gh auth switch -h github.com -u alice-acme; gh auth refresh -h github.com -s admin:ssh_signing_key; gh auth switch -h github.com -u alice"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("scope checks =\n%v\nwant\n%v", got, want)
	}
	if p := r.Profiles[0]; p.OK || *p.APIOK {
		t.Errorf("personal ok=%v apiOk=%v, want false/false: it lacks project", p.OK, *p.APIOK)
	}
	if p := r.Profiles[1]; p.OK || !*p.APIOK {
		t.Errorf("work ok=%v apiOk=%v, want false/true: it lacks only a setup scope", p.OK, *p.APIOK)
	}
}

// On a machine where setup never ran, doctor reports each missing SSH and
// git piece with `moonlink setup` as the fix, and skips the upload check
// that needs the key.
func TestDoctorReportsMissingSSHAndGitSetup(t *testing.T) {
	sys, gh := healthyMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	before := snapshot(t, sys.Home())

	code, r := doctorJSON(t, a)

	if code != 1 || r.OK {
		t.Fatalf("code=%d ok=%v, want 1/false", code, r.OK)
	}
	if r.APIOK == nil || !*r.APIOK {
		t.Errorf("root apiOk = %v, want true: only git checks fail", r.APIOK)
	}
	for _, p := range r.Profiles {
		if p.OK || !*p.APIOK {
			t.Errorf("%s ok=%v apiOk=%v, want false/true", p.Name, p.OK, *p.APIOK)
		}
	}
	type row struct{ id, status, fix string }
	var got []row
	for _, c := range r.Profiles[1].Checks {
		if c.Area == "git" {
			got = append(got, row{c.ID, c.Status, strings.Join(c.Fix, "; ")})
		}
	}
	fix := "moonlink setup --profile work"
	want := []row{
		{"git_scopes", "pass", ""},
		{"ssh_key", "fail", fix},
		{"ssh_alias", "fail", fix},
		{"ssh_upload", "skip", ""},
		{"git_rewrites", "fail", fix},
		{"commit_signing", "fail", fix},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("work's SSH and git checks =\n%v\nwant\n%v", got, want)
	}
	if after := snapshot(t, sys.Home()); !maps.Equal(before, after) {
		t.Errorf("doctor changed the home")
	}
}

// A key uploaded only for authentication fails the upload check, naming the
// missing use.
func TestDoctorReportsAKeyMissingAsSigningKey(t *testing.T) {
	sys, _ := setUpMachine(t)
	gh := fake.NewGitHub() // a fresh account state: only the work key, for authentication
	gh.SetOrgAccess("github.com", "tok-alice", "alice-labs", app.OrgAccessOK)
	gh.SetOrgAccess("github.com", "tok-acme", "acme", app.OrgAccessOK)
	gh.SetOrgAccess("github.com", "tok-acme", "acme-oss", app.OrgAccessOK)
	gh.AddSSHKey("github.com", "tok-acme", app.SSHKey{Key: workPub, Type: app.SSHKeyAuthentication})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, _ := runApp(t, a, "doctor")

	if code == 0 || !strings.Contains(out, "  Git over SSH\n    ✓ git scopes: admin:public_key, admin:ssh_signing_key\n    ✓ SSH key: ~/.ssh/id_ed25519_work\n    ✓ SSH alias: Host github.com-work\n    ✗ key on GitHub: not uploaded as a signing key\n        run: moonlink setup --profile work\n") {
		t.Fatalf("exit %d, stdout:\n%s", code, out)
	}
}

// The config example lists a personal login under its own profile's
// organizations; a user account has no SAML SSO, so doctor skips it.
func TestDoctorSkipsSSOForTheProfilesOwnLoginListedAsAnOrganization(t *testing.T) {
	sys, gh := setUpMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml",
		strings.Replace(twoProfilesConfig, "organizations: [alice-labs]", "organizations: [alice-labs, alice]", 1))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "doctor")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if strings.Contains(out, "SSO alice:") {
		t.Errorf("doctor checked SSO for the profile's own login:\n%s", out)
	}
}

// apm is optional: without it doctor warns, shows how to install it, and
// still passes.
func TestDoctorWarnsAboutMissingApmWithoutFailing(t *testing.T) {
	for _, tc := range []struct{ platform, want string }{
		{"darwin", "      run: brew install apm\n"},
		{"windows", "      run: winget install --id Microsoft.APM --exact --source winget\n"},
		{"linux", "curl -sSL https://aka.ms/apm-unix | sh\n"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			sys, gh := setUpMachine(t)
			sys.SetPlatform(tc.platform)
			sys.Respond("apm --version", fake.Response{Err: fmt.Errorf("apm --version: %w", exec.ErrNotFound)})
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, out, errOut := runApp(t, a, "doctor")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			for _, want := range []string{"\nOptional\n  ! apm installed: apm not found on PATH; only moonlink packages install needs it", tc.want, "All checks passed."} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout missing %q:\n%s", want, out)
				}
			}

			code, r := doctorJSON(t, a)
			if code != 0 || !r.OK || len(r.Optional) != 1 || r.Optional[0].ID != "apm_installed" || r.Optional[0].Status != "warn" {
				t.Errorf("code=%d ok=%v optional=%+v; want a passing report with apm_installed as warn", code, r.OK, r.Optional)
			}
		})
	}
}

// handMadeDoctorMachine is the hand-made SSH setup with each key on its
// account for authentication and signing, before setup ever ran.
func handMadeDoctorMachine(t *testing.T) *sshMachine {
	t.Helper()
	m := newSSHMachine(t, "darwin")
	m.handMade(t)
	m.gh.AddSSHKey("github.com", "tok-alice", app.SSHKey{Key: personalPub, Type: app.SSHKeySigning})
	m.gh.AddSSHKey("github.com", "tok-acme", app.SSHKey{Key: workPub, Type: app.SSHKeySigning})
	return m
}

type checkRow struct{ profile, id, status, detail string }

func gitChecks(r jsonReport) []checkRow {
	var rows []checkRow
	for _, p := range r.Profiles {
		for _, c := range p.Checks {
			if c.Area == "git" && c.ID != "git_scopes" {
				rows = append(rows, checkRow{p.Name, c.ID, c.Status, c.Detail})
			}
		}
	}
	return rows
}

// Doctor finds hand-made keys and Hosts the way setup does: the key whose
// public half is one of the account's authentication keys.
func TestDoctorRecognizesAHandMadeSSHSetup(t *testing.T) {
	m := handMadeDoctorMachine(t)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
	before := snapshot(t, m.sys.Home())

	_, r := doctorJSON(t, a)

	want := []checkRow{
		{"personal", "ssh_key", "pass", "~/.ssh/id_ed25519 (from Host github.com)"},
		{"personal", "ssh_alias", "warn", `Host github.com lacks "IdentitiesOnly yes"; other profiles use github.com, so ssh may sign in as the wrong account`},
		{"personal", "ssh_upload", "pass", "authentication and signing"},
		{"personal", "git_rewrites", "pass", "not needed, Host github.com uses ~/.ssh/id_ed25519"},
		{"personal", "commit_signing", "fail", "SSH commit signing is not set up for personal's repositories"},
		{"work", "ssh_key", "pass", "~/.ssh/id_work (from Host work.github.com)"},
		{"work", "ssh_alias", "pass", "Host work.github.com"},
		{"work", "ssh_upload", "pass", "authentication and signing"},
		{"work", "git_rewrites", "fail", "no insteadOf rule for git@github.com:acme/, git@github.com:acme-oss/, git@github.com:alice-acme/"},
		{"work", "commit_signing", "fail", "SSH commit signing is not set up for work's repositories"},
	}
	if got := gitChecks(r); !slices.Equal(got, want) {
		t.Errorf("git checks =\n%v\nwant\n%v", got, want)
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("doctor changed the home")
	}
}

// Without the account's key list, doctor falls back to MoonLink's own
// naming and says why it did not look further.
func TestDoctorFallsBackToMoonLinkNamingWithoutTheAccountsKeys(t *testing.T) {
	for _, tc := range []struct {
		name, detail string
		degrade      func(m *sshMachine)
	}{
		{"no token", "not logged in", func(m *sshMachine) {
			m.sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Err: errors.New("no oauth token found")})
		}},
		{"no key scope", "HTTP 404: Not Found", func(m *sshMachine) {
			m.gh.FailSSHKeys("github.com", "tok-acme", app.SSHKeyAuthentication, errors.New("HTTP 404: Not Found"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := handMadeDoctorMachine(t)
			tc.degrade(m)
			a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

			_, r := doctorJSON(t, a)

			got := gitChecks(r)[5]
			want := checkRow{"work", "ssh_key", "fail", "no key at ~/.ssh/id_ed25519_work; keys in ~/.ssh not compared with the account's: " + tc.detail}
			if got != want {
				t.Errorf("work ssh_key = %v, want %v", got, want)
			}
		})
	}
}

// Listing the signing keys needs another scope; failing it still finds the
// key, and only the upload check fails.
func TestDoctorFindsTheKeyWhenOnlyTheSigningKeysCannotBeListed(t *testing.T) {
	m := handMadeDoctorMachine(t)
	m.gh.FailSSHKeys("github.com", "tok-acme", app.SSHKeySigning, errors.New("HTTP 404: Not Found"))
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	_, r := doctorJSON(t, a)

	rows := gitChecks(r)
	want := []checkRow{
		{"work", "ssh_key", "pass", "~/.ssh/id_work (from Host work.github.com)"},
		{"work", "ssh_alias", "pass", "Host work.github.com"},
		{"work", "ssh_upload", "fail", "HTTP 404: Not Found"},
	}
	if !slices.Equal(rows[5:8], want) {
		t.Errorf("work checks =\n%v\nwant\n%v", rows[5:8], want)
	}
}
