// Package fake provides in-memory adapters for the app ports and a helper
// that builds a fully wired test App. Tests never touch the network, the
// real home directory, or the wall clock.
package fake

import (
	"context"
	"fmt"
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
type GitHub struct{}

// NewGitHub returns an empty in-memory GitHub.
func NewGitHub() *GitHub { return &GitHub{} }

// Command is one external command recorded by System.
type Command struct {
	Name string
	Args []string
}

func (c Command) String() string { return strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " ")) }

// Response is the scripted result of a command.
type Response struct {
	Stdout []byte
	Err    error
}

// System is a temp-home filesystem plus a recording command runner. Commands
// return the Response registered with Respond, or an error if none matches.
type System struct {
	home string

	mu        sync.Mutex
	commands  []Command
	responses map[string]Response
}

// NewSystem returns a System rooted at home.
func NewSystem(home string) *System {
	return &System{home: home, responses: map[string]Response{}}
}

func (s *System) Home() string { return s.home }

// Respond scripts the result of the exact command line, e.g. "gh auth status".
func (s *System) Respond(commandLine string, r Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[commandLine] = r
}

func (s *System) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := Command{Name: name, Args: slices.Clone(args)}
	s.commands = append(s.commands, c)
	r, ok := s.responses[c.String()]
	if !ok {
		return nil, fmt.Errorf("fake: no response scripted for %q", c.String())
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
