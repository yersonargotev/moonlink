// Package fake provides in-memory adapters for the app ports and a helper
// that builds a fully wired test App. Tests never touch the network, the
// real home directory, or the wall clock.
package fake

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// Epoch is the default time of the fake Clock: Monday 2026-01-05 09:00 UTC.
var Epoch = time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)

// Clock is a fixed, manually advanced clock.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock returns a Clock fixed at t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// GitHub is an in-memory GitHub API. Feature tickets add state and methods.
// State is keyed by the Auth a call is made as, so a call with the wrong
// profile's token observably fails.
type GitHub struct {
	mu        sync.Mutex
	orgAccess map[orgKey]app.OrgAccess
	sshKeys   map[app.Auth][]app.SSHKey
}

type orgKey struct{ host, token, org string }

// AddSSHKey registers key on the account of token on host.
func (g *GitHub) AddSSHKey(host, token string, key app.SSHKey) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sshKeys == nil {
		g.sshKeys = map[app.Auth][]app.SSHKey{}
	}
	a := app.Auth{Host: host, Token: token}
	g.sshKeys[a] = append(g.sshKeys[a], key)
}

func (g *GitHub) SSHKeys(_ context.Context, auth app.Auth) ([]app.SSHKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.sshKeys[auth]), nil
}

// NewGitHub returns an empty in-memory GitHub.
func NewGitHub() *GitHub { return &GitHub{orgAccess: map[orgKey]app.OrgAccess{}} }

// SetOrgAccess scripts OrgAccess for token on host. Unscripted combinations
// report app.OrgAccessNotFound.
func (g *GitHub) SetOrgAccess(host, token, org string, access app.OrgAccess) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.orgAccess[orgKey{host, token, org}] = access
}

func (g *GitHub) OrgAccess(_ context.Context, auth app.Auth, org string) (app.OrgAccess, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if a, ok := g.orgAccess[orgKey{auth.Host, auth.Token, org}]; ok {
		return a, nil
	}
	return app.OrgAccessNotFound, nil
}

// Command is one external command recorded by System. Commands run with Run
// are recorded with only Name and Args.
type Command = app.Command

// Response is the scripted result of a command.
type Response struct {
	Stdout []byte
	Err    error
	// Effect, when set, runs before the command returns, to simulate what
	// the command does (for example ssh-keygen creating key files). It may
	// call Respond to change later answers.
	Effect func()
}

// System is a temp-home filesystem plus a recording command runner. Commands
// return the Response registered with Respond, or an error if none matches.
type System struct {
	home     string
	platform string

	mu        sync.Mutex
	commands  []Command
	responses map[string]Response
}

// NewSystem returns a System rooted at home, on platform "linux".
func NewSystem(home string) *System {
	return &System{home: home, platform: "linux", responses: map[string]Response{}}
}

// SetPlatform changes what Platform reports ("darwin", "linux", "windows").
func (s *System) SetPlatform(p string) { s.platform = p }

func (s *System) Platform() string { return s.platform }

func (s *System) Home() string { return s.home }

// ConfigDir is <home>/.config.
func (s *System) ConfigDir() string { return filepath.Join(s.home, ".config") }

// ReadFile reads from the real temp directory the System is rooted at.
func (s *System) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

// SaveFile writes into the real temp directory the System is rooted at.
func (s *System) SaveFile(name string, data []byte, perm fs.FileMode) error {
	if err := s.inHome(name); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	return os.WriteFile(name, data, perm)
}

// MkdirAll creates directories inside the temp home.
func (s *System) MkdirAll(path string, perm fs.FileMode) error {
	if err := s.inHome(path); err != nil {
		return err
	}
	return os.MkdirAll(path, perm)
}

// inHome guards against a test writing outside its temp home.
func (s *System) inHome(name string) error {
	rel, err := filepath.Rel(s.home, name)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("fake: %s is outside the temp home %s", name, s.home)
	}
	return nil
}

// WriteFile creates name (and its parent directories) with data. It is a
// test helper for seeding files, not part of the app.System port.
func (s *System) WriteFile(t testing.TB, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Respond scripts the result of the exact command line, e.g. "gh auth status".
// The command line never includes Command.Env.
func (s *System) Respond(commandLine string, r Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[commandLine] = r
}

func (s *System) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return s.Exec(ctx, Command{Name: name, Args: args})
}

func (s *System) Exec(_ context.Context, c Command) ([]byte, error) {
	c.Args, c.Env = slices.Clone(c.Args), slices.Clone(c.Env)
	s.mu.Lock()
	s.commands = append(s.commands, c)
	r, ok := s.responses[c.String()]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("fake: no response scripted for %q", c.String())
	}
	if r.Effect != nil {
		r.Effect()
	}
	return r.Stdout, r.Err
}

// Commands returns every command run so far, in order.
func (s *System) Commands() []Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands)
}

// Option customizes the deps NewApp wires.
type Option func(*app.Deps)

// WithGitHub replaces the default fake GitHub.
func WithGitHub(g app.GitHub) Option { return func(d *app.Deps) { d.GitHub = g } }

// WithSystem replaces the default fake System.
func WithSystem(s app.System) Option { return func(d *app.Deps) { d.System = s } }

// WithClock replaces the default fake Clock.
func WithClock(c app.Clock) Option { return func(d *app.Deps) { d.Clock = c } }

// NewApp builds an App wired with fakes: an empty GitHub, a System rooted at
// a fresh t.TempDir(), and a Clock fixed at Epoch.
func NewApp(t testing.TB, opts ...Option) *app.App {
	t.Helper()
	d := app.Deps{
		GitHub: NewGitHub(),
		System: NewSystem(t.TempDir()),
		Clock:  NewClock(Epoch),
	}
	for _, o := range opts {
		o(&d)
	}
	return app.New(d)
}
