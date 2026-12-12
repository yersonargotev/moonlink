package cli_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/cli"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// Public keys built from fixed bytes (not real keys) and the fingerprints
// `ssh-keygen -lf` reports for them.
const (
	workPub             = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFdXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dX"
	workFingerprint     = "SHA256:P6pbTpts0iTL84lSwGk5tgLqmjC+VAl4EAaVX2aAssQ"
	personalPub         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQ"
	personalFingerprint = "SHA256:1J2Gx8trv6LbdEOgWnro59z8e3cA0MEq0+Gi6rMoaq0"
)

// sshMachine is a healthy machine on platform whose ssh-keygen, ssh-add, and
// gh ssh-key add behave like the real tools against the temp home: keygen
// writes the key pair, ssh-add loads it into the agent, and gh uploads it to
// the fake GitHub account of the token in its environment.
type sshMachine struct {
	sys   *fake.System
	gh    *fake.GitHub
	ssh   string // <home>/.ssh
	agent string // what ssh-add -l prints once a key is loaded
}

func newSSHMachine(t *testing.T, platform string) *sshMachine {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.SetPlatform(platform)
	m := &sshMachine{sys: sys, gh: gh, ssh: filepath.Join(sys.Home(), ".ssh")}
	sys.Respond("ssh-add -l", fake.Response{Stdout: []byte("The agent has no identities.\n"), Err: errors.New("exit status 1")})
	m.scriptProfile(t, "work", "alice-acme", "tok-acme", workPub, workFingerprint)
	m.scriptProfile(t, "personal", "alice", "tok-alice", personalPub, personalFingerprint)
	return m
}

func (m *sshMachine) scriptProfile(t *testing.T, profile, user, token, pub, fingerprint string) {
	key := filepath.Join(m.ssh, "id_ed25519_"+profile)
	m.scriptKey(profile, key, user, token, pub, fingerprint)
	m.sys.Respond("ssh-keygen -t ed25519 -C "+user+"@github.com -f "+key, fake.Response{Effect: func() {
		m.sys.Seed(t, key, "-----BEGIN OPENSSH PRIVATE KEY-----\nfake\n-----END OPENSSH PRIVATE KEY-----\n")
		m.sys.Seed(t, key+".pub", pub+" "+user+"@github.com\n")
	}})
}

// scriptKey scripts ssh-add and gh ssh-key add for profile's key at path,
// which has a passphrase.
func (m *sshMachine) scriptKey(profile, path, user, token, pub, fingerprint string) {
	m.sys.Respond(passphraseCheck(path), fake.Response{Err: errors.New("incorrect passphrase supplied to decrypt private key")})
	loaded := func() {
		m.agent += "256 " + fingerprint + " " + user + "@github.com (ED25519)\n"
		m.sys.Respond("ssh-add -l", fake.Response{Stdout: []byte(m.agent)})
	}
	m.sys.Respond("ssh-add --apple-use-keychain "+path, fake.Response{Effect: loaded})
	m.sys.Respond("ssh-add "+path, fake.Response{Effect: loaded})
	for _, typ := range []app.SSHKeyType{app.SSHKeyAuthentication, app.SSHKeySigning} {
		m.sys.Respond("gh ssh-key add "+path+".pub --title moonlink-"+profile+" --type "+string(typ), fake.Response{
			Effect: func() {
				m.gh.AddSSHKey("github.com", token, app.SSHKey{Key: pub, Type: typ})
			},
		})
	}
}

func runAppIn(t *testing.T, a *app.App, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = cli.Run(context.Background(), a, args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSetupSSHGeneratesKeyLoadsAgentUploadsAndWritesAlias(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	key := filepath.Join(m.ssh, "id_ed25519_work")
	type cmd struct {
		line        string
		env         []string
		interactive bool
	}
	var got []cmd
	for _, c := range m.sys.Commands() {
		got = append(got, cmd{c.String(), c.Env, c.Interactive})
	}
	upEnv := []string{"GH_HOST=github.com", "GH_TOKEN=tok-acme"}
	want := []cmd{
		{"ssh-keygen -t ed25519 -C alice-acme@github.com -f " + key, nil, true},
		{passphraseCheck(key), nil, false},
		{"ssh-add -l", nil, false},
		{"ssh-add --apple-use-keychain " + key, nil, true},
		{"gh auth token -u alice-acme --hostname github.com", nil, false},
		{"gh ssh-key add " + key + ".pub --title moonlink-work --type authentication", upEnv, false},
		{"gh ssh-key add " + key + ".pub --title moonlink-work --type signing", upEnv, false},
	}
	if !slices.EqualFunc(got, want, func(a, b cmd) bool {
		return a.line == b.line && slices.Equal(a.env, b.env) && a.interactive == b.interactive
	}) {
		t.Errorf("commands =\n%v\nwant\n%v", got, want)
	}
	wantConfig := `Host github.com-work
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_ed25519_work
  IdentitiesOnly yes
  AddKeysToAgent yes
  UseKeychain yes
`
	if got := readFile(t, filepath.Join(m.ssh, "config")); got != wantConfig {
		t.Errorf("ssh config =\n%s\nwant\n%s", got, wantConfig)
	}
	if !strings.Contains(out, "github.com-work") {
		t.Errorf("stdout does not name the alias:\n%s", out)
	}
}

// noPassphrase scripts `ssh-keygen -y -P "" -f key` to succeed, as it does
// for a key without a passphrase.
func (m *sshMachine) noPassphrase(key, pub string) {
	m.sys.Respond(passphraseCheck(key), fake.Response{Stdout: []byte(pub + "\n")})
}

// passphraseCheck is the command line that tries key with an empty
// passphrase.
func passphraseCheck(key string) string { return "ssh-keygen -y -P  -f " + key }

func TestSetupSSHRefusesAGeneratedKeyWithoutPassphrase(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	key := filepath.Join(m.ssh, "id_ed25519_work")
	m.noPassphrase(key, workPub)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

	if code == 0 || !strings.Contains(errOut, "no passphrase") || !strings.Contains(errOut, "ssh-keygen -p -f "+key) {
		t.Fatalf("exit %d, stderr %q; want a failure explaining how to add a passphrase\nstdout:\n%s", code, errOut, out)
	}
	for _, c := range m.sys.Commands() {
		if strings.HasPrefix(c.String(), "gh ssh-key add") || strings.HasPrefix(c.String(), "ssh-add "+key) {
			t.Errorf("used the unprotected key: %q", c)
		}
	}
}

func TestSetupSSHWarnsAboutAnExistingKeyWithoutPassphrase(t *testing.T) {
	m := newSSHMachine(t, "linux")
	key := filepath.Join(m.ssh, "id_ed25519_work")
	m.sys.Seed(t, key, "fake private key\n")
	m.sys.Seed(t, key+".pub", workPub+" alice-acme@github.com\n")
	m.noPassphrase(key, workPub)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if !strings.Contains(out, "! key: ~/.ssh/id_ed25519_work has no passphrase; add one with: ssh-keygen -p -f "+key) {
		t.Errorf("stdout should warn about the unprotected key:\n%s", out)
	}
}

// readOnly reports whether line is in list or checks a key's passphrase,
// which only reads the key.
func readOnly(list []string, line string) bool {
	return slices.Contains(list, line) || strings.HasPrefix(line, passphraseCheck(""))
}

// readOnlySSH are the commands the SSH step may run without changing
// anything.
var readOnlySSH = []string{
	"ssh-add -l",
	"gh auth token -u alice --hostname github.com",
	"gh auth token -u alice-acme --hostname github.com",
}

func TestSetupSSHSecondRunChangesNothing(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
	if code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--yes"); code != 0 {
		t.Fatalf("first run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	before := snapshot(t, m.sys.Home())
	ran := len(m.sys.Commands())

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh")

	if code != 0 {
		t.Fatalf("second run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, c := range m.sys.Commands()[ran:] {
		if !readOnly(readOnlySSH, c.String()) {
			t.Errorf("second run ran %q", c)
		}
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("second run changed the home:\nbefore %v\nafter  %v", before, after)
	}
	if strings.Contains(out, "[y/N]") || !strings.Contains(out, "No changes") {
		t.Errorf("second run should neither ask nor change:\n%s", out)
	}
	cfg := readFile(t, filepath.Join(m.ssh, "config"))
	if strings.Count(cfg, "Host github.com-work\n") != 1 || strings.Count(cfg, "Host github.com-personal\n") != 1 {
		t.Errorf("want one alias per profile on the same host:\n%s", cfg)
	}
}

func TestSetupSSHReusesAnExistingAliasForTheProfile(t *testing.T) {
	cases := []struct {
		name, config, key, alias string
	}{
		{
			name: "alias named host-profile with its own key",
			config: `# mine
Host *
  ServerAliveInterval 60

Host github.com-work
  HostName github.com
  IdentityFile ~/.ssh/acme_key
`,
			key: "acme_key", alias: "github.com-work",
		},
		{
			name: "custom alias using the profile key",
			config: `Host gh-work
    Hostname=github.com
    IdentityFile "~/.ssh/id_ed25519_work"
`,
			key: "id_ed25519_work", alias: "gh-work",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newSSHMachine(t, "linux")
			key := filepath.Join(m.ssh, tc.key)
			m.sys.Seed(t, filepath.Join(m.ssh, "config"), tc.config)
			m.sys.Seed(t, key, "fake private key\n")
			m.sys.Seed(t, key+".pub", workPub+" old-comment\n")
			m.scriptKey("work", key, "alice-acme", "tok-acme", workPub, workFingerprint)
			a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
			before := snapshot(t, m.sys.Home())

			code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			var lines []string
			for _, c := range m.sys.Commands() {
				lines = append(lines, c.String())
			}
			want := []string{
				passphraseCheck(key),
				"ssh-add -l",
				"ssh-add " + key,
				"gh auth token -u alice-acme --hostname github.com",
				"gh ssh-key add " + key + ".pub --title moonlink-work --type authentication",
				"gh ssh-key add " + key + ".pub --title moonlink-work --type signing",
			}
			if !slices.Equal(lines, want) {
				t.Errorf("commands =\n%v\nwant\n%v", lines, want)
			}
			if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
				t.Errorf("reusing the alias changed files:\nbefore %v\nafter  %v", before, after)
			}
			if !strings.Contains(out, "git@"+tc.alias+":") {
				t.Errorf("stdout should point at alias %s:\n%s", tc.alias, out)
			}
		})
	}
}

func TestSetupSSHPreviewsAndConfirmsEveryChange(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	// keygen, ssh-add, two uploads, ssh config write
	code, out, errOut := runAppIn(t, a, "y\ny\ny\nY\nyes\n", "setup", "ssh", "--profile", "work")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	if n := strings.Count(out, "[y/N]"); n != 5 {
		t.Errorf("asked %d times, want 5:\n%s", n, out)
	}
	diff := strings.Index(out, "+Host github.com-work")
	ask := strings.Index(out, "Write it? [y/N]")
	if diff < 0 || ask < diff || !strings.Contains(out, "--- /dev/null\n") || !strings.Contains(out, "+  IdentityFile ~/.ssh/id_ed25519_work\n") {
		t.Errorf("want a diff of ~/.ssh/config before the write prompt:\n%s", out)
	}
	keygen := strings.Index(out, "$ ssh-keygen -t ed25519")
	if keygen < 0 || strings.Index(out[keygen:], "Run it? [y/N]") < 0 {
		t.Errorf("want the keygen command shown before its prompt:\n%s", out)
	}
}

func TestSetupSSHDecliningStopsWithoutWriting(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, _ := runAppIn(t, a, "y\ny\ny\ny\nn\n", "setup", "ssh", "--profile", "work")

	if code == 0 {
		t.Fatalf("exit 0 after declining, stdout:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(m.ssh, "config")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ssh config written after declining: %v", err)
	}
	if !strings.Contains(out, "Aborted") {
		t.Errorf("stdout should say it aborted:\n%s", out)
	}
}

func TestSetupSSHWithoutAnswersChangesNothing(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
	before := snapshot(t, m.sys.Home())

	code, _, _ := runAppIn(t, a, "", "setup", "ssh")

	if code == 0 {
		t.Error("exit 0 without confirmation")
	}
	if got := m.sys.Commands(); len(got) != 0 {
		t.Errorf("ran %v without confirmation", got)
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("home changed without confirmation")
	}
}

func TestSetupSSHBacksUpTheConfigOnceAndKeepsItsContent(t *testing.T) {
	m := newSSHMachine(t, "linux")
	original := `# global options stay first
ServerAliveInterval 30

Host build-box
  HostName 10.0.0.5
`
	cfgPath := filepath.Join(m.ssh, "config")
	m.sys.Seed(t, cfgPath, original)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	backups, _ := filepath.Glob(cfgPath + ".moonlink-backup-*")
	want := cfgPath + ".moonlink-backup-20260105T090000Z"
	if !slices.Equal(backups, []string{want}) {
		t.Fatalf("backups = %v, want only %s", backups, want)
	}
	if got := readFile(t, want); got != original {
		t.Errorf("backup =\n%s\nwant the original\n%s", got, original)
	}
	wantCfg := `# global options stay first
ServerAliveInterval 30

Host github.com-work
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_ed25519_work
  IdentitiesOnly yes
  AddKeysToAgent yes

Host github.com-personal
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_ed25519_personal
  IdentitiesOnly yes
  AddKeysToAgent yes

Host build-box
  HostName 10.0.0.5
`
	if got := readFile(t, cfgPath); got != wantCfg {
		t.Errorf("ssh config =\n%s\nwant\n%s", got, wantCfg)
	}
}

func TestSetupSSHLoadsTheAgentPerOS(t *testing.T) {
	cases := []struct {
		platform, addCmd, hint string
		keychain               bool
	}{
		{"darwin", "ssh-add --apple-use-keychain", "", true},
		{"linux", "ssh-add", `eval "$(ssh-agent -s)"`, false},
		{"windows", "ssh-add", "Start-Service ssh-agent", false},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			m := newSSHMachine(t, tc.platform)
			a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
			key := filepath.Join(m.ssh, "id_ed25519_work")

			code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			var added bool
			for _, c := range m.sys.Commands() {
				added = added || (c.String() == tc.addCmd+" "+key && c.Interactive)
			}
			if !added {
				t.Errorf("did not run %q interactively; ran %v", tc.addCmd+" "+key, m.sys.Commands())
			}
			cfg := readFile(t, filepath.Join(m.ssh, "config"))
			if strings.Contains(cfg, "UseKeychain yes") != tc.keychain {
				t.Errorf("UseKeychain in config = %v, want %v:\n%s", !tc.keychain, tc.keychain, cfg)
			}
			if tc.hint == "" {
				return
			}

			m2 := newSSHMachine(t, tc.platform)
			m2.sys.Respond(tc.addCmd+" "+filepath.Join(m2.ssh, "id_ed25519_work"), fake.Response{Err: errors.New("exit status 2")})
			a2 := fake.NewApp(t, fake.WithSystem(m2.sys), fake.WithGitHub(m2.gh))

			code, _, errOut = runAppIn(t, a2, "", "setup", "ssh", "--profile", "work", "--yes")

			if code == 0 || !strings.Contains(errOut, tc.hint) {
				t.Errorf("agent failure: exit %d, stderr %q, want the hint %q", code, errOut, tc.hint)
			}
		})
	}
}

// handMadeSSHConfig is a per-account SSH setup made without MoonLink: the
// personal account's key on the bare host, the work account's key behind
// its own Host.
const handMadeSSHConfig = `Host github.com
  AddKeysToAgent yes
  UseKeychain yes
  IdentityFile ~/.ssh/id_ed25519

Host work.github.com
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_work
  IdentitiesOnly yes
`

// seedKeyPair writes a key pair named name in ~/.ssh with public key pub.
func (m *sshMachine) seedKeyPair(t *testing.T, name, pub string) string {
	t.Helper()
	key := filepath.Join(m.ssh, name)
	m.sys.Seed(t, key, "fake private key\n")
	m.sys.Seed(t, key+".pub", pub+" "+name+"\n")
	return key
}

// handMade gives the machine handMadeSSHConfig, both key pairs, and each
// key on its account as an authentication key, as a user who set up SSH by
// hand has it. It returns the personal and work keys.
func (m *sshMachine) handMade(t *testing.T) (personalKey, workKey string) {
	t.Helper()
	m.sys.Seed(t, filepath.Join(m.ssh, "config"), handMadeSSHConfig)
	personalKey = m.seedKeyPair(t, "id_ed25519", personalPub)
	workKey = m.seedKeyPair(t, "id_work", workPub)
	m.scriptKey("personal", personalKey, "alice", "tok-alice", personalPub, personalFingerprint)
	m.scriptKey("work", workKey, "alice-acme", "tok-acme", workPub, workFingerprint)
	m.gh.AddSSHKey("github.com", "tok-alice", app.SSHKey{Key: personalPub, Type: app.SSHKeyAuthentication})
	m.gh.AddSSHKey("github.com", "tok-acme", app.SSHKey{Key: workPub, Type: app.SSHKeyAuthentication})
	return personalKey, workKey
}

func commandLines(sys *fake.System) []string {
	var lines []string
	for _, c := range sys.Commands() {
		lines = append(lines, c.String())
	}
	return lines
}

// A Host block made by hand whose key is one of the account's
// authentication keys is reused as is: no new key, no ssh config edit, and
// only the missing signing upload.
func TestSetupSSHReusesAHandMadeHostWhoseKeyIsOnTheAccount(t *testing.T) {
	m := newSSHMachine(t, "darwin")
	_, workKey := m.handMade(t)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
	before := snapshot(t, m.sys.Home())

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	want := []string{
		"gh auth token -u alice-acme --hostname github.com",
		passphraseCheck(workKey),
		"ssh-add -l",
		"ssh-add --apple-use-keychain " + workKey,
		"gh ssh-key add " + workKey + ".pub --title moonlink-work --type signing",
	}
	if got := commandLines(m.sys); !slices.Equal(got, want) {
		t.Errorf("commands =\n%v\nwant\n%v", got, want)
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("reusing the hand-made Host changed files:\nbefore %v\nafter  %v", before, after)
	}
	for _, w := range []string{"✓ key: ~/.ssh/id_work (from Host work.github.com)", "git remote: git@work.github.com:"} {
		if !strings.Contains(out, w) {
			t.Errorf("stdout missing %q:\n%s", w, out)
		}
	}
}

// When the account's key sits behind both a real alias and the bare host
// block, the alias wins.
func TestSetupSSHPrefersAnAliasOverTheBareHostForTheSameKey(t *testing.T) {
	m := newSSHMachine(t, "linux")
	m.sys.Seed(t, filepath.Join(m.ssh, "config"), `Host github.com
  IdentityFile ~/.ssh/id_ed25519

Host gh-personal
  HostName github.com
  IdentityFile ~/.ssh/id_ed25519
  IdentitiesOnly yes
`)
	key := m.seedKeyPair(t, "id_ed25519", personalPub)
	m.scriptKey("personal", key, "alice", "tok-alice", personalPub, personalFingerprint)
	m.gh.AddSSHKey("github.com", "tok-alice", app.SSHKey{Key: personalPub, Type: app.SSHKeyAuthentication})
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "personal", "--yes")

	if code != 0 || !strings.Contains(out, "git remote: git@gh-personal:") {
		t.Fatalf("exit %d, stderr %q; want Host gh-personal reused:\n%s", code, errOut, out)
	}
}

// A key pair on the account with no Host block gets MoonLink's block and no
// new key.
func TestSetupSSHWritesAHostForAKeyOnTheAccount(t *testing.T) {
	m := newSSHMachine(t, "linux")
	key := m.seedKeyPair(t, "id_mine", workPub)
	m.scriptKey("work", key, "alice-acme", "tok-acme", workPub, workFingerprint)
	m.gh.AddSSHKey("github.com", "tok-acme", app.SSHKey{Key: workPub, Type: app.SSHKeyAuthentication})
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, line := range commandLines(m.sys) {
		if strings.HasPrefix(line, "ssh-keygen -t") || strings.Contains(line, "--type authentication") {
			t.Errorf("ran %q; the key is already on the account", line)
		}
	}
	wantConfig := `Host github.com-work
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_mine
  IdentitiesOnly yes
  AddKeysToAgent yes
`
	if got := readFile(t, filepath.Join(m.ssh, "config")); got != wantConfig {
		t.Errorf("ssh config =\n%s\nwant\n%s", got, wantConfig)
	}
	secondRunChangesNothing(t, m, a, "setup", "ssh", "--profile", "work")
}

// secondRunChangesNothing runs args again, without answers, and checks
// that it runs only read-only commands (of the SSH step for setup ssh, of
// setup otherwise), asks nothing, and changes nothing.
func secondRunChangesNothing(t *testing.T, m *sshMachine, a *app.App, args ...string) {
	t.Helper()
	allowed := readOnlySetup
	if len(args) > 1 && args[1] == "ssh" {
		allowed = readOnlySSH
	}
	before := snapshot(t, m.sys.Home())
	ran := len(m.sys.Commands())

	code, out, errOut := runAppIn(t, a, "", args...)

	if code != 0 {
		t.Fatalf("second run: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, c := range m.sys.Commands()[ran:] {
		if !readOnly(allowed, c.String()) {
			t.Errorf("second run ran %q", c)
		}
	}
	if after := snapshot(t, m.sys.Home()); !maps.Equal(before, after) {
		t.Errorf("second run changed the home:\nbefore %v\nafter  %v", before, after)
	}
	if strings.Contains(out, "[y/N]") || strings.Contains(out, "Choose") || !strings.Contains(out, "No changes") {
		t.Errorf("second run should neither ask nor change:\n%s", out)
	}
}

// keyChoiceMachine has, besides personal's MoonLink key, a key pair
// id_old that is on no account yet, so setup asks which key work should use.
func keyChoiceMachine(t *testing.T) (m *sshMachine, old string) {
	t.Helper()
	m = newSSHMachine(t, "linux")
	m.seedKeyPair(t, "id_ed25519_personal", personalPub)
	old = m.seedKeyPair(t, "id_old", workPub)
	m.scriptKey("work", old, "alice-acme", "tok-acme", workPub, workFingerprint)
	return m, old
}

func TestSetupSSHLetsTheUserChooseAnExistingKey(t *testing.T) {
	m, old := keyChoiceMachine(t)
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	// choose id_old; ssh-add, two uploads, ssh config
	code, out, errOut := runAppIn(t, a, "1\ny\ny\ny\ny\n", "setup", "ssh", "--profile", "work")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	wantMenu := "    1) ~/.ssh/id_old\n    2) generate a new key at ~/.ssh/id_ed25519_work\n  Choose 1-2 [2] "
	if !strings.Contains(out, wantMenu) {
		t.Errorf("want the key menu without personal's key:\n%s", out)
	}
	for _, want := range []string{
		"gh ssh-key add " + old + ".pub --title moonlink-work --type authentication",
		"gh ssh-key add " + old + ".pub --title moonlink-work --type signing",
	} {
		if !slices.Contains(commandLines(m.sys), want) {
			t.Errorf("did not run %q; ran %v", want, commandLines(m.sys))
		}
	}
	if cfg := readFile(t, filepath.Join(m.ssh, "config")); !strings.Contains(cfg, "Host github.com-work\n") || !strings.Contains(cfg, "IdentityFile ~/.ssh/id_old\n") {
		t.Errorf("want Host github.com-work using ~/.ssh/id_old:\n%s", cfg)
	}
	secondRunChangesNothing(t, m, a, "setup", "ssh", "--profile", "work")
}

func TestSetupSSHGeneratesAKeyWhenChosenOrUnattended(t *testing.T) {
	for _, tc := range []struct{ name, stdin string }{
		{"chosen", "2\ny\ny\ny\ny\ny\n"},
		{"default answer", "\ny\ny\ny\ny\ny\n"},
		{"--yes", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := keyChoiceMachine(t)
			a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))
			args := []string{"setup", "ssh", "--profile", "work"}
			if tc.stdin == "" {
				args = append(args, "--yes")
			}

			code, out, errOut := runAppIn(t, a, tc.stdin, args...)

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
			}
			key := filepath.Join(m.ssh, "id_ed25519_work")
			if !slices.Contains(commandLines(m.sys), "ssh-keygen -t ed25519 -C alice-acme@github.com -f "+key) {
				t.Errorf("did not generate %s; ran %v", key, commandLines(m.sys))
			}
			if tc.stdin == "" && strings.Contains(out, "Choose") {
				t.Errorf("--yes asked which key to use:\n%s", out)
			}
		})
	}
}

// GitHub refuses a key another account already uses for authentication:
// setup says so and asks again without that key.
func TestSetupSSHOffersTheKeysAgainWhenGitHubRefusesOne(t *testing.T) {
	m, old := keyChoiceMachine(t)
	m.sys.Respond("gh ssh-key add "+old+".pub --title moonlink-work --type authentication", fake.Response{
		Err: errors.New("gh ssh-key add: exit status 1: HTTP 422: Validation Failed (key is already in use)"),
	})
	m.seedKeyPair(t, "id_spare", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFNTU1NTU1NTU1NTU1NTU1NTU1NTU1NTU1NTU1NTU1NT")
	a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

	// choose id_old, ssh-add, refused upload; then generate: keygen, ssh-add, two uploads, ssh config
	code, out, errOut := runAppIn(t, a, "1\ny\ny\n2\ny\ny\ny\ny\ny\n", "setup", "ssh", "--profile", "work")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	refusal := strings.Index(out, "~/.ssh/id_old is already an authentication key of another GitHub account; choose another key")
	if refusal < 0 || !strings.Contains(out[refusal:], "    1) ~/.ssh/id_spare\n    2) generate a new key") {
		t.Errorf("want the refusal, then the menu without id_old:\n%s", out)
	}
	if cfg := readFile(t, filepath.Join(m.ssh, "config")); !strings.Contains(cfg, "IdentityFile ~/.ssh/id_ed25519_work\n") {
		t.Errorf("want the generated key in the ssh config:\n%s", cfg)
	}
}

// The bare host block lacks IdentitiesOnly while two profiles share
// github.com: setup warns and offers to add it, and declining keeps only
// the warning.
func TestSetupSSHOffersIdentitiesOnlyForASharedBareHost(t *testing.T) {
	t.Run("declined", func(t *testing.T) {
		m := newSSHMachine(t, "darwin")
		m.handMade(t)
		a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

		// ssh-add, signing upload, then decline the ssh config edit
		code, out, errOut := runAppIn(t, a, "y\ny\nn\n", "setup", "ssh", "--profile", "personal")

		if code != 0 {
			t.Fatalf("declining IdentitiesOnly should not abort: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
		}
		for _, want := range []string{`! ssh config: Host github.com lacks "IdentitiesOnly yes"`, "+  IdentitiesOnly yes", "- IdentitiesOnly: skipped"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
		}
		if got := readFile(t, filepath.Join(m.ssh, "config")); got != handMadeSSHConfig {
			t.Errorf("ssh config changed after declining:\n%s", got)
		}
	})
	t.Run("accepted", func(t *testing.T) {
		m := newSSHMachine(t, "darwin")
		m.handMade(t)
		a := fake.NewApp(t, fake.WithSystem(m.sys), fake.WithGitHub(m.gh))

		code, out, errOut := runAppIn(t, a, "", "setup", "ssh", "--profile", "personal", "--yes")

		if code != 0 {
			t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
		}
		want := strings.Replace(handMadeSSHConfig, "Host github.com\n", "Host github.com\n  IdentitiesOnly yes\n", 1)
		if got := readFile(t, filepath.Join(m.ssh, "config")); got != want {
			t.Errorf("ssh config =\n%s\nwant\n%s", got, want)
		}
	})
}
