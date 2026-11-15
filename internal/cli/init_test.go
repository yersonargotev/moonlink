package cli_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// initMachine scripts gh with alice (active) and alice-acme on github.com,
// no config file, and each account's organizations.
func initMachine(t *testing.T) (*fake.System, *fake.GitHub) {
	t.Helper()
	sys := fake.NewSystem(t.TempDir())
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(allScopes, allScopes))})
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Stdout: []byte("tok-acme\n")})
	gh := fake.NewGitHub()
	gh.SetOrganizations("github.com", "tok-alice", "alice-labs")
	gh.SetOrganizations("github.com", "tok-acme", "acme", "acme-oss")
	return sys, gh
}

func configPath(sys *fake.System) string { return sys.ConfigDir() + "/moonlink/config.yaml" }

func TestInitWritesOneProfilePerGhAccountWithItsOrganizations(t *testing.T) {
	sys, gh := initMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runAppIn(t, a, "y\n", "init")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	want := `profiles:
  - name: alice
    host: github.com
    user: alice
    organizations: [alice-labs]
  - name: alice-acme
    host: github.com
    user: alice-acme
    organizations: [acme, acme-oss]
`
	if got := readFile(t, configPath(sys)); got != want {
		t.Fatalf("config:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(out, want) {
		t.Errorf("stdout does not preview the config:\n%s", out)
	}
	for _, step := range []string{"moonlink setup", "moonlink doctor", "moonlink project list", "moonlink project pin"} {
		if !strings.Contains(out, step) {
			t.Errorf("stdout lacks next step %q:\n%s", step, out)
		}
	}
	// The written file is a valid config: other commands load it.
	if code, _, errOut := runApp(t, a, "project", "unpin", "acme/1"); strings.Contains(errOut, "invalid") {
		t.Errorf("written config does not load: exit %d, %s", code, errOut)
	}
}

func TestInitWritesNothingWhenDeclined(t *testing.T) {
	sys, gh := initMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, _ := runAppIn(t, a, "n\n", "init")

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if _, err := os.Stat(configPath(sys)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config written although declined: %v", err)
	}
}

func TestInitYesSkipsTheQuestion(t *testing.T) {
	sys, gh := initMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runAppIn(t, a, "", "init", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if strings.Contains(out, "[y/N]") {
		t.Errorf("--yes still asked:\n%s", out)
	}
	if _, err := os.Stat(configPath(sys)); err != nil {
		t.Errorf("config not written: %v", err)
	}
}

func TestInitNeverOverwritesAnExistingConfig(t *testing.T) {
	sys, gh := initMachine(t)
	sys.Seed(t, configPath(sys), twoProfilesConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runAppIn(t, a, "y\n", "init", "--yes")

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, "already exists") {
		t.Errorf("stderr %q does not say the config exists", errOut)
	}
	if got := readFile(t, configPath(sys)); got != twoProfilesConfig {
		t.Errorf("existing config changed:\n%s", got)
	}
}

func TestInitWritesProfileWithoutOrganizationsWhenTheyCannotBeRead(t *testing.T) {
	sys, gh := initMachine(t)
	gh.FailOrganizations("github.com", "tok-acme", errors.New("HTTP 403: SAML enforcement"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runAppIn(t, a, "", "init", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if got := readFile(t, configPath(sys)); !strings.Contains(got, "user: alice-acme\n    organizations: []\n") {
		t.Errorf("config:\n%s", got)
	}
	if !strings.Contains(out, "alice-acme") || !strings.Contains(out, "gh auth refresh -h github.com -s read:org") {
		t.Errorf("stdout lacks the warning and its fix:\n%s", out)
	}
}

func TestInitTellsToLogInAgainWhenTheTokenCannotBeRead(t *testing.T) {
	sys, gh := initMachine(t)
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Err: errors.New("no oauth token found")})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runAppIn(t, a, "", "init", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if got := readFile(t, configPath(sys)); !strings.Contains(got, "user: alice-acme\n    organizations: []\n") {
		t.Errorf("config:\n%s", got)
	}
	if !strings.Contains(out, "gh auth login -h github.com") || strings.Contains(out, "read:org") {
		t.Errorf("stdout should point to gh auth login, not a scope refresh:\n%s", out)
	}
}

func TestInitKeepsASharedOrganizationOnTheFirstAccountOnly(t *testing.T) {
	sys, gh := initMachine(t)
	gh.SetOrganizations("github.com", "tok-acme", "acme", "alice-labs")
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runAppIn(t, a, "", "init", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	got := readFile(t, configPath(sys))
	if !strings.Contains(got, "user: alice\n    organizations: [alice-labs]\n") ||
		!strings.Contains(got, "user: alice-acme\n    organizations: [acme]\n") {
		t.Errorf("config:\n%s", got)
	}
	if !strings.Contains(out, "alice-labs") || !strings.Contains(out, "alice-acme") {
		t.Errorf("stdout lacks the shared-organization warning:\n%s", out)
	}
}

func TestInitFailsWithoutGhAccounts(t *testing.T) {
	sys, gh := initMachine(t)
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(`{"hosts":{}}`)})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runAppIn(t, a, "", "init", "--yes")

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, "gh auth login") {
		t.Errorf("stderr %q does not point to gh auth login", errOut)
	}
	if _, err := os.Stat(configPath(sys)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config written without accounts: %v", err)
	}
}

func TestMissingConfigErrorPointsToInit(t *testing.T) {
	a := fake.NewApp(t)

	_, _, errOut := runApp(t, a, "project", "list")

	if !strings.Contains(errOut, "moonlink init") {
		t.Errorf("stderr %q does not mention moonlink init", errOut)
	}
}
