package cli_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// newSetupMachine is a healthy darwin machine running zsh, ready for the
// full `moonlink setup` flow.
func newSetupMachine(t *testing.T) (*sshMachine, *app.App) {
	t.Helper()
	m := newSSHMachine(t, "darwin")
	m.sys.SetEnv("SHELL", "/bin/zsh")
	return m, fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
}

func TestSetupRunsTheFullFlowAndEndsWithDoctorAllGreen(t *testing.T) {
	m, a := newSetupMachine(t)
	home := m.sys.Home()

	code, out, errOut := runAppIn(t, a, "", "setup", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	wantGit := `[url "git@github.com-personal:alice-labs/"]
	insteadOf = git@github.com:alice-labs/
[url "git@github.com-personal:alice/"]
	insteadOf = git@github.com:alice/

[includeIf "hasconfig:remote.*.url:git@github.com-personal:**"]
	path = ~/.config/moonlink/git/personal.gitconfig
[includeIf "hasconfig:remote.*.url:git@github.com:alice-labs/**"]
	path = ~/.config/moonlink/git/personal.gitconfig
[includeIf "hasconfig:remote.*.url:https://github.com/alice-labs/**"]
	path = ~/.config/moonlink/git/personal.gitconfig
[includeIf "hasconfig:remote.*.url:git@github.com:alice/**"]
	path = ~/.config/moonlink/git/personal.gitconfig
[includeIf "hasconfig:remote.*.url:https://github.com/alice/**"]
	path = ~/.config/moonlink/git/personal.gitconfig

[url "git@github.com-work:acme/"]
	insteadOf = git@github.com:acme/
[url "git@github.com-work:acme-oss/"]
	insteadOf = git@github.com:acme-oss/
[url "git@github.com-work:alice-acme/"]
	insteadOf = git@github.com:alice-acme/

[includeIf "hasconfig:remote.*.url:git@github.com-work:**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:git@github.com:acme/**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:https://github.com/acme/**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:git@github.com:acme-oss/**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:https://github.com/acme-oss/**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:git@github.com:alice-acme/**"]
	path = ~/.config/moonlink/git/work.gitconfig
[includeIf "hasconfig:remote.*.url:https://github.com/alice-acme/**"]
	path = ~/.config/moonlink/git/work.gitconfig
`
	if got := readFile(t, filepath.Join(home, ".gitconfig")); got != wantGit {
		t.Errorf("~/.gitconfig =\n%s\nwant\n%s", got, wantGit)
	}
	wantSigning := `# Written by moonlink setup: SSH commit signing for profile work.
[user]
	signingkey = ` + filepath.ToSlash(filepath.Join(home, ".ssh", "id_ed25519_work.pub")) + `
[gpg]
	format = ssh
[commit]
	gpgsign = true
`
	if got := readFile(t, filepath.Join(home, ".config", "moonlink", "git", "work.gitconfig")); got != wantSigning {
		t.Errorf("work.gitconfig =\n%s\nwant\n%s", got, wantSigning)
	}
	wantZsh := "# Short alias for moonlink, added by moonlink setup.\nalias mlk=moonlink\n"
	if got := readFile(t, filepath.Join(home, ".zshrc")); got != wantZsh {
		t.Errorf("~/.zshrc =\n%s\nwant\n%s", got, wantZsh)
	}
	if !strings.Contains(out, "All checks passed.") {
		t.Errorf("setup should end with an all-green doctor run:\n%s", out)
	}
}

// readOnlySetup are the commands setup may run without changing anything.
var readOnlySetup = append([]string{"gh --version", "gh auth status --json hosts"}, readOnlySSH...)

func TestSetupSecondRunChangesNothing(t *testing.T) {
	m, a := newSetupMachine(t)
	if code, out, errOut := runAppIn(t, a, "", "setup", "--yes"); code != 0 {
		t.Fatalf("first run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	before := snapshot(t, m.sys.Home())
	ran := len(m.sys.Commands())

	code, out, errOut := runAppIn(t, a, "", "setup")

	if code != 0 {
		t.Fatalf("second run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, c := range m.sys.Commands()[ran:] {
		if !slices.Contains(readOnlySetup, c.String()) {
			t.Errorf("second run ran %q", c)
		}
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("second run changed the home:\nbefore %v\nafter  %v", before, after)
	}
	if strings.Contains(out, "[y/N]") || !strings.Contains(out, "No changes") || !strings.Contains(out, "All checks passed.") {
		t.Errorf("second run should neither ask nor change, and pass doctor:\n%s", out)
	}
}
