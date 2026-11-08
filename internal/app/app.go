// Package app is MoonLink's composition root.
//
// An App is built from three ports: GitHub (the GitHub API), System (files
// under a home directory and external commands), and Clock (the current
// time). Production wires real adapters in cmd/moonlink; tests wire the
// in-memory fakes from internal/fake. Both the CLI (internal/cli) and the TUI
// (internal/tui) receive the same *App, so every feature reaches the outside
// world only through these ports.
//
// How tests build the app:
//
//	a := fake.NewApp(t)                         // default fakes: temp home, fixed clock
//	code := cli.Run(ctx, a, args, in, out, err) // CLI: run the Cobra root in-process
//	tm := teatest.NewTestModel(t, tui.New(a))   // TUI: drive the root model with teatest
//
// To customize a fake, build it and pass it in:
// fake.NewApp(t, fake.WithClock(...)), or construct app.New(app.Deps{...}).
//
// Extending a port: add the method to the interface here, implement it in
// the production adapter and in internal/fake. Keep each port cohesive; add a
// new port only for a genuinely separate outside dependency.
package app

import (
	"context"
	"time"
)

// Version is the MoonLink version. Release builds override it with
// -ldflags "-X github.com/moonlink-cli/moonlink/internal/app.Version=v1.2.3".
var Version = "dev"

// GitHub is the port to the GitHub API (projects, items, pull requests,
// mutations). It has no methods yet; feature tickets add them as needed.
type GitHub interface{}

// System is the port to the local machine: a filesystem rooted at a
// configurable home directory and a runner for external commands
// (gh, git, ssh-keygen, ssh-add).
type System interface {
	// Home is the user's home directory. All file access is rooted here.
	Home() string
	// Run executes an external command and returns its standard output.
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Clock is the port to the current time.
type Clock interface {
	Now() time.Time
}

// Deps holds the adapters an App is built from.
type Deps struct {
	GitHub GitHub
	System System
	Clock  Clock
}

// App is the wired application shared by the CLI and the TUI.
type App struct {
	GitHub GitHub
	System System
	Clock  Clock
}

// New builds an App from its adapters.
func New(d Deps) *App {
	return &App{GitHub: d.GitHub, System: d.System, Clock: d.Clock}
}
