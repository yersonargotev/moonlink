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

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/cli"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// Public keys built from fixed bytes (not real keys) and the fingerprints
// `ssh-keygen -lf` reports for them.
const (
	workPub         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFdXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dXV1dX"
	workFingerprint = "SHA256:P6pbTpts0iTL84lSwGk5tgLqmjC+VAl4EAaVX2aAssQ"
	personalPub     = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQ"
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
	m.scriptProfile(t, "personal", "alice", "tok-alice", personalPub, "SHA256:1J2Gx8trv6LbdEOgWnro59z8e3cA0MEq0+Gi6rMoaq0")
	return m
}

func (m *sshMachine) scriptProfile(t *testing.T, profile, user, token, pub, fingerprint string) {
	key := filepath.Join(m.ssh, "id_ed25519_"+profile)
	m.scriptKey(profile, key, user, token, pub, fingerprint)
	m.sys.Respond("ssh-keygen -t ed25519 -C "+user+"@github.com -f "+key, fake.Response{Effect: func() {
		m.sys.WriteFile(t, key, "-----BEGIN OPENSSH PRIVATE KEY-----\nfake\n-----END OPENSSH PRIVATE KEY-----\n")
		m.sys.WriteFile(t, key+".pub", pub+" "+user+"@github.com\n")
	}})
}

// scriptKey scripts ssh-add and gh ssh-key add for profile's key at path.
func (m *sshMachine) scriptKey(profile, path, user, token, pub, fingerprint string) {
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
		if !slices.Contains(readOnlySSH, c.String()) {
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
			m.sys.WriteFile(t, filepath.Join(m.ssh, "config"), tc.config)
			m.sys.WriteFile(t, key, "fake private key\n")
			m.sys.WriteFile(t, key+".pub", workPub+" old-comment\n")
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
