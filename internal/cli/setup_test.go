package cli_test

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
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

[includeIf "hasconfig:remote.*.url:git@github.com-personal:*/**"]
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

[includeIf "hasconfig:remote.*.url:git@github.com-work:*/**"]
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
var readOnlySetup = append([]string{"gh --version", "apm --version", "gh auth status --json hosts"}, readOnlySSH...)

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
		if !readOnly(readOnlySetup, c.String()) {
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

// For an inactive account setup prints the switch/refresh/switch-back
// commands and continues with every step that does not need the missing
// scopes: only the key upload waits for a re-run.
func TestSetupRefreshesMissingScopesOnlyForTheActiveAccount(t *testing.T) {
	m, a := newSetupMachine(t)
	m.sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(
		"admin:public_key, admin:ssh_signing_key, read:org, repo",
		"admin:public_key, read:org, repo",
	))})
	m.sys.Respond("gh auth refresh -h github.com -s project", fake.Response{Effect: func() {
		m.sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(
			allScopes, "admin:public_key, read:org, repo",
		))})
	}})

	code, out, errOut := runAppIn(t, a, "", "setup", "--yes")

	if code != 1 {
		t.Fatalf("exit %d, want 1 (doctor still fails for work); stderr %q, stdout:\n%s", code, errOut, out)
	}
	var refreshed, workKey, workUpload bool
	for _, c := range m.sys.Commands() {
		line := c.String()
		if strings.HasPrefix(line, "gh auth refresh") {
			if line != "gh auth refresh -h github.com -s project" || !c.Interactive {
				t.Errorf("ran %q (interactive %v); want only the active account's interactive refresh", line, c.Interactive)
			}
			refreshed = true
		}
		if strings.HasPrefix(line, "gh auth switch") {
			t.Errorf("setup must never switch accounts; ran %q", line)
		}
		workKey = workKey || strings.HasPrefix(line, "ssh-keygen -t ed25519 -C alice-acme@github.com")
		workUpload = workUpload || (strings.HasPrefix(line, "gh ssh-key add") && strings.Contains(line, "id_ed25519_work"))
	}
	if !refreshed {
		t.Error("did not refresh the active account's scopes")
	}
	for _, want := range []string{
		"gh auth switch -h github.com -u alice-acme",
		"gh auth refresh -h github.com -s project,admin:ssh_signing_key",
		"gh auth switch -h github.com -u alice",
	} {
		if !strings.Contains(out, "      "+want+"\n") {
			t.Errorf("stdout should tell the user to run %q:\n%s", want, out)
		}
	}
	if !workKey {
		t.Error("work's SSH key should be generated: it needs no scopes")
	}
	if workUpload {
		t.Error("work's key was uploaded although admin:ssh_signing_key is still missing")
	}
	if !strings.Contains(out, "GitHub keys: skipped until gh has admin:ssh_signing_key") {
		t.Errorf("stdout should say the upload was skipped and why:\n%s", out)
	}
	if !strings.Contains(readFile(t, filepath.Join(m.sys.Home(), ".ssh", "config")), "Host github.com-work\n") {
		t.Error("work's ssh alias should be written")
	}
	git := readFile(t, filepath.Join(m.sys.Home(), ".gitconfig"))
	for _, want := range []string{"github.com-personal", `[url "git@github.com-work:acme/"]`, "path = ~/.config/moonlink/git/work.gitconfig"} {
		if !strings.Contains(git, want) {
			t.Errorf("~/.gitconfig should contain %q:\n%s", want, git)
		}
	}
}

func TestSetupLogsInAnAccountThatIsNotLoggedIn(t *testing.T) {
	m, a := newSetupMachine(t)
	alone := `{"hosts":{"github.com":[{"active":true,"host":"github.com","login":"alice","scopes":"` + allScopes + `","state":"success"}]}}`
	m.sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(alone)})
	login := "gh auth login -h github.com -p ssh --skip-ssh-key -w -s repo,read:org,project,admin:public_key,admin:ssh_signing_key"
	m.sys.Respond(login, fake.Response{Effect: func() {
		m.sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(authStatus(allScopes, allScopes))})
	}})

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	var logins []string
	for _, c := range m.sys.Commands() {
		if strings.HasPrefix(c.String(), "gh auth login") && c.Interactive {
			logins = append(logins, c.String())
		}
	}
	if !slices.Equal(logins, []string{login}) {
		t.Errorf("interactive logins = %v, want [%s]", logins, login)
	}
}

func TestSetupInstallsGhPerOS(t *testing.T) {
	cases := []struct{ platform, install string }{
		{"darwin", "brew install gh"},
		{"windows", "winget install --id GitHub.cli --exact --source winget"},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			m, a := newSetupMachine(t)
			m.sys.SetPlatform(tc.platform)
			m.sys.Respond("gh --version", fake.Response{Err: exec.ErrNotFound})
			m.sys.Respond(tc.install, fake.Response{Effect: func() {
				m.sys.Respond("gh --version", fake.Response{Stdout: []byte("gh version 2.103.3 (2026-10-20)\n")})
			}})

			code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			if first := m.sys.Commands()[1]; first.String() != tc.install || !first.Interactive {
				t.Errorf("after gh --version ran %q (interactive %v), want %q", first, first.Interactive, tc.install)
			}
		})
	}
	t.Run("linux", func(t *testing.T) {
		m, a := newSetupMachine(t)
		m.sys.SetPlatform("linux")
		m.sys.Respond("gh --version", fake.Response{Err: exec.ErrNotFound})

		code, _, errOut := runAppIn(t, a, "", "setup", "--yes")

		if code == 0 || !strings.Contains(errOut, "https://github.com/cli/cli/blob/trunk/docs/install_linux.md") {
			t.Errorf("exit %d, stderr %q; want install instructions", code, errOut)
		}
		if got := m.sys.Commands(); len(got) != 1 {
			t.Errorf("ran %v; want only gh --version", got)
		}
	})
}

func TestSetupGuidesSSOAuthorization(t *testing.T) {
	m, a := newSetupMachine(t)
	m.gh.SetOrgAccess("github.com", "tok-alice", "alice-labs", app.OrgAccessSSORequired)
	m.sys.Respond("gh auth refresh -h github.com", fake.Response{Effect: func() {
		m.gh.SetOrgAccess("github.com", "tok-alice", "alice-labs", app.OrgAccessOK)
	}})

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "personal", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if !strings.Contains(out, "https://github.com/orgs/alice-labs/sso") {
		t.Errorf("stdout should link the org's SSO page:\n%s", out)
	}
	var refreshed bool
	for _, c := range m.sys.Commands() {
		refreshed = refreshed || (c.String() == "gh auth refresh -h github.com" && c.Interactive)
	}
	if !refreshed {
		t.Errorf("did not re-authorize gh; ran %v", m.sys.Commands())
	}
}

func TestSetupKeepsExistingGitConfigAndBacksItUp(t *testing.T) {
	m, a := newSetupMachine(t)
	gitPath := filepath.Join(m.sys.Home(), ".gitconfig")
	original := `[user]
	name = Alice
[url "git@my-acme:acme/"]
	insteadOf = git@github.com:acme/  # mine
[url "https://github.com/"]
	insteadOf = gh:
`
	m.sys.Seed(t, gitPath, original)

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	got := readFile(t, gitPath)
	if !strings.HasPrefix(got, original) {
		t.Errorf("existing git config was not kept as is:\n%s", got)
	}
	if strings.Contains(got, `[url "git@github.com-work:acme/"]`) {
		t.Errorf("added a second rewrite for a prefix the user already routes:\n%s", got)
	}
	if !strings.Contains(got, "[url \"git@github.com-work:acme-oss/\"]\n\tinsteadOf = git@github.com:acme-oss/\n") {
		t.Errorf("missing the acme-oss rewrite:\n%s", got)
	}
	backups, _ := filepath.Glob(gitPath + ".moonlink-backup-*")
	if len(backups) != 1 || readFile(t, backups[0]) != original {
		t.Errorf("want one backup of the original git config, got %v", backups)
	}
}

func TestSetupWritesTheGitConfigWhereGitAlreadyKeepsIt(t *testing.T) {
	m, a := newSetupMachine(t)
	xdg := filepath.Join(m.sys.Home(), ".config", "git", "config")
	m.sys.Seed(t, xdg, "[user]\n\tname = Alice\n")

	if code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes"); code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}

	if !strings.Contains(readFile(t, xdg), "git@github.com-work:acme/") {
		t.Errorf("rewrites not in %s", xdg)
	}
	if _, err := os.Stat(filepath.Join(m.sys.Home(), ".gitconfig")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("created ~/.gitconfig next to the XDG config: %v", err)
	}
}

func TestSetupConfiguresSigningOnlyAfterConfirmation(t *testing.T) {
	m, a := newSetupMachine(t)
	signing := filepath.Join(m.sys.Home(), ".config", "moonlink", "git", "work.gitconfig")

	// keygen, ssh-add, two uploads, ssh config, git rewrites; then decline signing
	code, out, _ := runAppIn(t, a, "y\ny\ny\ny\ny\ny\nn\n", "setup", "--profile", "work")

	if code == 0 {
		t.Fatalf("exit 0 after declining signing:\n%s", out)
	}
	ask := strings.LastIndex(out, "Write it? [y/N]")
	if ask < 0 || !strings.Contains(out[:ask], "+\tgpgsign = true") {
		t.Errorf("want the signing config previewed before its prompt:\n%s", out)
	}
	if _, err := os.Stat(signing); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("signing config written after declining: %v", err)
	}
	if strings.Contains(readFile(t, filepath.Join(m.sys.Home(), ".gitconfig")), "includeIf") {
		t.Error("signing include written after declining")
	}
}

func TestSetupInstallsTheMlkAliasForTheUsersShell(t *testing.T) {
	cases := []struct {
		shell, platform, file, line string
	}{
		{"/bin/zsh", "darwin", ".zshrc", "alias mlk=moonlink"},
		{"/usr/bin/bash", "linux", ".bashrc", "alias mlk=moonlink"},
		{"/usr/bin/fish", "linux", ".config/fish/config.fish", "alias mlk moonlink"},
		{"/usr/bin/pwsh", "linux", ".config/powershell/Microsoft.PowerShell_profile.ps1", "Set-Alias -Name mlk -Value moonlink"},
		{"", "windows", "Documents/PowerShell/Microsoft.PowerShell_profile.ps1", "Set-Alias -Name mlk -Value moonlink"},
	}
	for _, tc := range cases {
		t.Run(tc.platform+tc.shell, func(t *testing.T) {
			m, a := newSetupMachine(t)
			m.sys.SetPlatform(tc.platform)
			m.sys.SetEnv("SHELL", tc.shell)
			rc := filepath.Join(m.sys.Home(), filepath.FromSlash(tc.file))
			m.sys.Seed(t, rc, "# my rc\n")

			if code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes"); code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}

			want := "# my rc\n\n# Short alias for moonlink, added by moonlink setup.\n" + tc.line + "\n"
			if got := readFile(t, rc); got != want {
				t.Errorf("%s =\n%s\nwant\n%s", tc.file, got, want)
			}
		})
	}
}

func TestSetupMlkAliasIsOptional(t *testing.T) {
	m2, a2 := newSetupMachine(t)
	zshrc := filepath.Join(m2.sys.Home(), ".zshrc")
	m2.sys.Seed(t, zshrc, "alias mlk='moonlink --profile work'\n")

	// keygen, ssh-add, two uploads, ssh config, git rewrites, signing file, signing include
	code, out, errOut := runAppIn(t, a2, "y\ny\ny\ny\ny\ny\ny\ny\n", "setup", "--profile", "work")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if got := readFile(t, zshrc); got != "alias mlk='moonlink --profile work'\n" {
		t.Errorf("an existing mlk alias was changed:\n%s", got)
	}

	m3, a3 := newSetupMachine(t)
	code, out, errOut = runAppIn(t, a3, "y\ny\ny\ny\ny\ny\ny\ny\nn\n", "setup", "--profile", "work")

	if code != 0 || !strings.Contains(out, "mlk alias: skipped") {
		t.Fatalf("declining the alias should skip it, not abort: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if _, err := os.Stat(filepath.Join(m3.sys.Home(), ".zshrc")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("~/.zshrc written after declining: %v", err)
	}
}

func TestSetupInstallsApmPerOS(t *testing.T) {
	for _, tc := range []struct{ platform, install string }{
		{"darwin", "brew install apm"},
		{"windows", "winget install --id Microsoft.APM --exact --source winget"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			m, a := newSetupMachine(t)
			m.sys.SetPlatform(tc.platform)
			m.sys.Respond("apm --version", fake.Response{Err: exec.ErrNotFound})
			m.sys.Respond(tc.install, fake.Response{Effect: func() {
				m.sys.Respond("apm --version", fake.Response{Stdout: []byte(apmVersion + "\n")})
			}})

			code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			if !strings.Contains(out, "$ "+tc.install+"\n") || !strings.Contains(out, "✓ apm: "+apmVersion) {
				t.Errorf("stdout should preview %q and report apm:\n%s", tc.install, out)
			}
			if !slices.ContainsFunc(m.sys.Commands(), func(c app.Command) bool { return c.String() == tc.install && c.Interactive }) {
				t.Errorf("ran %v, want %q on the terminal", m.sys.Commands(), tc.install)
			}
		})
	}
}

// apm is optional: declining it, or having no way to install it, skips the
// step and setup still finishes with a passing doctor.
func TestSetupCarriesOnWithoutApm(t *testing.T) {
	t.Run("declined", func(t *testing.T) {
		m, a := newSetupMachine(t)
		if code, out, errOut := runAppIn(t, a, "", "setup", "--yes"); code != 0 {
			t.Fatalf("first run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
		}
		m.sys.Respond("apm --version", fake.Response{Err: exec.ErrNotFound})

		code, out, errOut := runAppIn(t, a, "n\n", "setup")

		if code != 0 {
			t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
		}
		for _, want := range []string{"$ brew install apm\n", "- apm: skipped", "! apm installed", "All checks passed."} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
		}
		if slices.ContainsFunc(m.sys.Commands(), func(c app.Command) bool { return c.String() == "brew install apm" }) {
			t.Error("setup installed apm after the user declined")
		}
	})
	t.Run("linux", func(t *testing.T) {
		m, a := newSetupMachine(t)
		m.sys.SetPlatform("linux")
		m.sys.Respond("apm --version", fake.Response{Err: exec.ErrNotFound})

		code, out, errOut := runAppIn(t, a, "", "setup", "--yes")

		if code != 0 || !strings.Contains(out, "- apm: not installed; install apm with: curl -sSL https://aka.ms/apm-unix | sh") {
			t.Errorf("exit %d, stderr %q; want setup to finish and show how to install apm:\n%s", code, errOut, out)
		}
	})
}

// A machine with a hand-made SSH setup per account keeps it: no new keys,
// no rewrite for the profile whose key is on the bare host, rewrites to its
// own Host for the other, a passing doctor, and a second run that changes
// nothing.
func TestSetupReusesHandMadeHostsForTwoProfiles(t *testing.T) {
	m, a := newSetupMachine(t)
	m.handMade(t)

	code, out, errOut := runAppIn(t, a, "", "setup", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, line := range commandLines(m.sys) {
		if strings.HasPrefix(line, "ssh-keygen -t") {
			t.Errorf("generated a key: %q", line)
		}
	}
	git := readFile(t, filepath.Join(m.sys.Home(), ".gitconfig"))
	for _, unwanted := range []string{"insteadOf = git@github.com:alice-labs/", "insteadOf = git@github.com:alice/", "hasconfig:remote.*.url:git@github.com:**"} {
		if strings.Contains(git, unwanted) {
			t.Errorf("~/.gitconfig has %q:\n%s", unwanted, git)
		}
	}
	for _, want := range []string{
		"[url \"git@work.github.com:acme/\"]\n\tinsteadOf = git@github.com:acme/\n",
		"[includeIf \"hasconfig:remote.*.url:git@work.github.com:*/**\"]",
		"[includeIf \"hasconfig:remote.*.url:git@github.com:alice-labs/**\"]",
	} {
		if !strings.Contains(git, want) {
			t.Errorf("~/.gitconfig missing %q:\n%s", want, git)
		}
	}
	for _, want := range []string{"✓ git rewrite: not needed, Host github.com uses ~/.ssh/id_ed25519", "All checks passed."} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	}

	before := snapshot(t, m.sys.Home())
	ran := len(m.sys.Commands())
	code, out, errOut = runAppIn(t, a, "", "setup")

	if code != 0 {
		t.Fatalf("second run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, c := range m.sys.Commands()[ran:] {
		if !readOnly(readOnlySetup, c.String()) {
			t.Errorf("second run ran %q", c)
		}
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("second run changed the home:\nbefore %v\nafter  %v", before, after)
	}
	if strings.Contains(out, "[y/N]") || !strings.Contains(out, "No changes") {
		t.Errorf("second run should neither ask nor change:\n%s", out)
	}
}

// signingSetupMachine is handMadeDoctorMachine, running zsh, with
// gitconfig as ~/.gitconfig and files (relative to the home) seeded.
func signingSetupMachine(t *testing.T, gitconfig string, files map[string]string) (*sshMachine, *app.App) {
	t.Helper()
	m := handMadeDoctorMachine(t)
	m.sys.SetEnv("SHELL", "/bin/zsh")
	m.sys.Seed(t, filepath.Join(m.sys.Home(), ".gitconfig"), gitconfig)
	for name, data := range files {
		m.sys.Seed(t, filepath.Join(m.sys.Home(), name), data)
	}
	return m, fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
}

// setupSigning runs `setup --yes` and reports which profiles got MoonLink's
// signing file, and the final ~/.gitconfig.
func setupSigning(t *testing.T, m *sshMachine, a *app.App) (out string, written []string, gitconfig string) {
	t.Helper()
	code, out, errOut := runAppIn(t, a, "", "setup", "--yes")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, p := range []string{"personal", "work"} {
		if _, err := os.Stat(filepath.Join(m.sys.Home(), ".config", "moonlink", "git", p+".gitconfig")); err == nil {
			written = append(written, p)
		}
	}
	return out, written, readFile(t, filepath.Join(m.sys.Home(), ".gitconfig"))
}

// Setup keeps a hand-made signing setup whose key is on the profile's
// account, writing nothing for it, and gives MoonLink's signing to a
// profile whose commits it would leave Unverified. Doctor then passes, and
// a second run changes nothing.
func TestSetupReusesHandMadeSigning(t *testing.T) {
	for _, tc := range []struct {
		name, gitconfig string
		files           map[string]string
		written         []string // profiles that get MoonLink's signing
		out             []string
	}{
		{"global", sshSigning("~/.ssh/id_ed25519.pub"), nil, []string{"work"}, []string{
			"✓ commit signing: reusing SSH key ~/.ssh/id_ed25519.pub, from ~/.gitconfig",
			"! commit signing: ~/.ssh/id_ed25519.pub (from ~/.gitconfig) is not a signing key of alice-acme; commits show as Unverified",
		}},
		{"hasconfig", "[includeIf \"hasconfig:remote.*.url:git@github.com:alice-labs/**\"]\n\tpath = ~/.gitconfig-personal\n",
			map[string]string{".gitconfig-personal": sshSigning("~/.ssh/id_ed25519.pub")}, []string{"work"}, []string{
				`✓ commit signing: reusing SSH key ~/.ssh/id_ed25519.pub, from includeIf "hasconfig:remote.*.url:git@github.com:alice-labs/**" (~/.gitconfig-personal)`,
			}},
		{"gitdir", handMadeSigning, map[string]string{".gitconfig-work": "[user]\n\tsigningkey = ~/.ssh/id_work.pub\n"}, nil, []string{
			"✓ commit signing: reusing SSH key ~/.ssh/id_ed25519.pub, from ~/.gitconfig",
			`✓ commit signing: reusing SSH key ~/.ssh/id_work.pub, from includeIf "gitdir:~/work/" (~/.gitconfig-work), which applies by directory`,
		}},
		{"no signing key", "[gpg]\n\tformat = ssh\n[commit]\n\tgpgsign = true\n", nil, []string{"personal", "work"}, []string{
			"! commit signing: gpg.format is ssh and commit.gpgsign is true (from ~/.gitconfig) but user.signingkey is not set",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, a := signingSetupMachine(t, tc.gitconfig, tc.files)

			out, written, git := setupSigning(t, m, a)

			if !slices.Equal(written, tc.written) {
				t.Errorf("MoonLink's signing written for %v, want %v", written, tc.written)
			}
			for _, p := range []struct{ name, owner string }{{"personal", "alice-labs"}, {"work", "acme"}} {
				include := "hasconfig:remote.*.url:git@github.com:" + p.owner + "/**\"]\n\tpath = ~/.config/moonlink/"
				if got, want := strings.Contains(git, include), slices.Contains(tc.written, p.name); got != want {
					t.Errorf("%s's MoonLink include in ~/.gitconfig: %v, want %v:\n%s", p.name, got, want, git)
				}
			}
			if !strings.HasPrefix(git, tc.gitconfig) {
				t.Errorf("the hand-made git config was not kept:\n%s", git)
			}
			for _, w := range append(tc.out, "All checks passed.") {
				if !strings.Contains(out, w) {
					t.Errorf("stdout missing %q:\n%s", w, out)
				}
			}
			secondRunChangesNothing(t, m, a, "setup")
		})
	}
}

// When commits are signed with another key, setup uploads the profile's
// SSH key for authentication only.
func TestSetupUploadsTheKeyForAuthenticationOnlyWhenCommitsAreSignedWithAnotherKey(t *testing.T) {
	m := signingKeyMachine(t)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "personal", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, line := range commandLines(m.sys) {
		if strings.HasPrefix(line, "gh ssh-key add") {
			t.Errorf("ran %q; the key is already an authentication key and commits are signed with another key", line)
		}
	}
	for _, w := range []string{
		"✓ GitHub signing key: not needed, commits are signed with ~/.ssh/id_signing.pub",
		"✓ commit signing: reusing SSH key ~/.ssh/id_signing.pub, from ~/.gitconfig",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("stdout missing %q:\n%s", w, out)
		}
	}
	if _, err := os.Stat(filepath.Join(m.sys.Home(), ".config", "moonlink", "git", "personal.gitconfig")); err == nil {
		t.Error("wrote MoonLink's signing over the reused one")
	}
	secondRunChangesNothing(t, m, a, "setup", "--profile", "personal")
}

// A new key, when commits are signed with another key, is uploaded for
// authentication only.
func TestSetupUploadsANewKeyForAuthenticationOnlyWhenCommitsAreSignedWithAnotherKey(t *testing.T) {
	m, a := newSetupMachine(t)
	m.sys.Seed(t, filepath.Join(m.ssh, "id_signing.pub"), signingPub+" signing\n")
	m.sys.Seed(t, filepath.Join(m.sys.Home(), ".gitconfig"), sshSigning("~/.ssh/id_signing.pub"))
	m.gh.AddSSHKey("github.com", "tok-alice", app.SSHKey{Key: signingPub, Type: app.SSHKeySigning})

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "personal", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	key := filepath.Join(m.ssh, "id_ed25519_personal")
	var uploads []string
	for _, line := range commandLines(m.sys) {
		if strings.HasPrefix(line, "gh ssh-key add") {
			uploads = append(uploads, line)
		}
	}
	if want := []string{"gh ssh-key add " + key + ".pub --title moonlink-personal --type authentication"}; !slices.Equal(uploads, want) {
		t.Errorf("uploads =\n%v\nwant\n%v", uploads, want)
	}
	if !strings.Contains(out, "All checks passed.") {
		t.Errorf("doctor after setup should pass:\n%s", out)
	}
}

// Earlier versions included MoonLink's signing for git@<alias>:**, which
// git never matches against git@<alias>:<owner>/<repo> ("**" after ":" does
// not cross "/"), so clones through the alias went unsigned. Doctor reports
// the missing include, and setup rewrites the old one in place.
func TestSetupFixesTheAliasIncludeOfEarlierVersions(t *testing.T) {
	m, a := newSetupMachine(t)
	if code, out, errOut := runAppIn(t, a, "", "setup", "--yes"); code != 0 {
		t.Fatalf("setup: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	gitPath := filepath.Join(m.sys.Home(), ".gitconfig")
	old := strings.ReplaceAll(readFile(t, gitPath), ":*/**\"]", ":**\"]")
	m.sys.Seed(t, gitPath, old)

	_, r := doctorJSON(t, a)

	want := checkRow{"work", "commit_signing", "fail", `SSH commit signing is not set up for work's repositories: ~/.config/moonlink/git/work.gitconfig is not included for "hasconfig:remote.*.url:git@github.com-work:*/**"`}
	if got := signingRows(r)[1]; got != want {
		t.Errorf("work commit_signing =\n%v\nwant\n%v", got, want)
	}

	code, out, errOut := runAppIn(t, a, "", "setup", "--yes")

	if code != 0 || !strings.Contains(out, "All checks passed.") {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	git := readFile(t, gitPath)
	if want := strings.ReplaceAll(old, ":**\"]", ":*/**\"]"); git != want {
		t.Errorf("~/.gitconfig =\n%s\nwant the old alias includes rewritten in place:\n%s", git, want)
	}
	secondRunChangesNothing(t, m, a, "setup")
}
