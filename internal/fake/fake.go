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
	projects  map[orgKey][]app.Project
	errs      map[orgKey]error
	boards    map[boardKey]app.Board
	mutations []string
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
func NewGitHub() *GitHub {
	return &GitHub{
		orgAccess: map[orgKey]app.OrgAccess{},
		projects:  map[orgKey][]app.Project{},
		errs:      map[orgKey]error{},
		boards:    map[boardKey]app.Board{},
	}
}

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

// SetProjects scripts the projects owner (an org or user login) has, as
// seen by token on host. Calling it with no projects makes owner visible but
// empty. Projects for unscripted combinations fail as not found.
func (g *GitHub) SetProjects(host, token, owner string, projects ...app.Project) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.projects[orgKey{host, token, owner}] = slices.Clone(projects)
}

// FailProjects makes Projects for owner, as seen by token on host, return err.
func (g *GitHub) FailProjects(host, token, owner string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.errs[orgKey{host, token, owner}] = err
}

func (g *GitHub) Projects(_ context.Context, auth app.Auth, owner string) ([]app.Project, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := orgKey{auth.Host, auth.Token, owner}
	if err, ok := g.errs[k]; ok {
		return nil, err
	}
	ps, ok := g.projects[k]
	if !ok {
		return nil, fmt.Errorf("fake: no owner %q on %s visible to this token", owner, auth.Host)
	}
	return slices.Clone(ps), nil
}

type boardKey struct {
	host, token, owner string
	number             int
}

// SetBoard scripts the board b (keyed by b.Project's owner and number) as
// seen by token on host. Unscripted boards fail as not found.
func (g *GitHub) SetBoard(host, token string, b app.Board) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.boards[boardKey{host, token, b.Project.Owner, b.Project.Number}] = b
}

func (g *GitHub) Board(_ context.Context, auth app.Auth, owner string, number int) (app.Board, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, ok := g.boards[boardKey{auth.Host, auth.Token, owner, number}]
	if !ok {
		return app.Board{}, fmt.Errorf("fake: project %s/%d not found on %s for this token", owner, number, auth.Host)
	}
	b.Items = slices.Clone(b.Items)
	return b, nil
}

// Issue finds the issue among the boards scripted for token on host.
func (g *GitHub) Issue(_ context.Context, auth app.Auth, repo string, number int) (app.Item, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, b := range g.boards {
		if k.host != auth.Host || k.token != auth.Token {
			continue
		}
		for _, it := range b.Items {
			if it.Kind == app.KindIssue && it.Repo == repo && it.Number == number {
				it.ID, it.Status, it.StatusOptionID = "", "", ""
				return it, nil
			}
		}
	}
	return app.Item{}, fmt.Errorf("fake: issue %s#%d not found on %s for this token", repo, number, auth.Host)
}

// AddAssignee adds login to the assignees of content contentID in every
// board scripted for token on host, so later reads reflect it.
func (g *GitHub) AddAssignee(_ context.Context, auth app.Auth, contentID, login string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s AddAssignee %s %s", auth.Token, contentID, login))
	var assignees []string
	found := g.updateContent(auth, contentID, func(it *app.Item) {
		if !slices.Contains(it.Assignees, login) {
			it.Assignees = append(slices.Clone(it.Assignees), login)
		}
		assignees = slices.Clone(it.Assignees)
	})
	if !found {
		return nil, fmt.Errorf("fake: %s not found on %s for this token", contentID, auth.Host)
	}
	return assignees, nil
}

// AddComment counts a comment on content contentID in every board scripted
// for token on host and returns "<item URL>#issuecomment-<new count>".
func (g *GitHub) AddComment(_ context.Context, auth app.Auth, contentID, body string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s AddComment %s %q", auth.Token, contentID, body))
	var url string
	found := g.updateContent(auth, contentID, func(it *app.Item) {
		it.Comments++
		url = fmt.Sprintf("%s#issuecomment-%d", it.URL, it.Comments)
	})
	if !found {
		return "", fmt.Errorf("fake: %s not found on %s for this token", contentID, auth.Host)
	}
	return url, nil
}

// updateContent applies f to every item with contentID in the boards
// scripted for auth and reports whether there was one.
func (g *GitHub) updateContent(auth app.Auth, contentID string, f func(*app.Item)) bool {
	found := false
	for k, b := range g.boards {
		if k.host != auth.Host || k.token != auth.Token {
			continue
		}
		b.Items = slices.Clone(b.Items)
		for i := range b.Items {
			if b.Items[i].ContentID == contentID {
				f(&b.Items[i])
				found = true
			}
		}
		g.boards[k] = b
	}
	return found
}

// Mutations lists every mutation call so far, in order, as
// "<token> <Method> <args...>".
func (g *GitHub) Mutations() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.mutations)
}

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
	opened    []string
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

// WriteFile writes into the real temp directory the System is rooted at,
// creating parent directories. Writes outside the home fail, so a test can
// never touch the real machine.
func (s *System) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if rel, err := filepath.Rel(s.home, name); err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("fake: write outside home: %s", name)
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, data, perm)
}

// MkdirAll creates directories inside the temp home; others fail.
func (s *System) MkdirAll(path string, perm fs.FileMode) error {
	if rel, err := filepath.Rel(s.home, path); err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("fake: mkdir outside home: %s", path)
	}
	return os.MkdirAll(path, perm)
}

// Seed creates name (and its parent directories) with data. It is a test
// helper for arranging files, not part of the app.System port.
func (s *System) Seed(t testing.TB, name, data string) {
	t.Helper()
	if err := s.WriteFile(name, []byte(data), 0o600); err != nil {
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

// OpenBrowser records url instead of launching a browser.
func (s *System) OpenBrowser(url string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened = append(s.opened, url)
	return nil
}

// Opened returns every URL OpenBrowser was called with, in order.
func (s *System) Opened() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.opened)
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
