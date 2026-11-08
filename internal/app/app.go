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
	"io/fs"
	"strings"
	"time"
)

// Version is the MoonLink version. Release builds override it with
// -ldflags "-X github.com/moonlink-cli/moonlink/internal/app.Version=v1.2.3".
var Version = "dev"

// GitHub is the port to the GitHub API (projects, items, pull requests,
// mutations). Every call names the Auth it is made as, so each request uses
// the token of the profile that owns the organization. Feature tickets add
// methods as needed.
type GitHub interface {
	// OrgAccess reports whether auth can read org's Projects, telling SAML
	// SSO enforcement apart from other failures.
	OrgAccess(ctx context.Context, auth Auth, org string) (OrgAccess, error)
	// SSHKeys lists the authentication and signing SSH keys of auth's
	// account.
	SSHKeys(ctx context.Context, auth Auth) ([]SSHKey, error)
	// Projects lists every Project (v2) owned by owner, an organization or
	// user login, that auth can read, including closed ones.
	Projects(ctx context.Context, auth Auth, owner string) ([]Project, error)
}

// Project is a GitHub Project (v2), owned by an organization or a user.
// Owner and Number identify it on its host.
type Project struct {
	ID     string // node ID (PVT_...), needed by mutations
	Owner  string
	Number int
	Title  string
	URL    string
	Closed bool
}

// SSHKey is a public key registered on a GitHub account.
type SSHKey struct {
	Key  string     // "<type> <base64>", without a comment
	Type SSHKeyType // what GitHub uses the key for
}

// SSHKeyType is what GitHub uses an SSH key for.
type SSHKeyType string

const (
	SSHKeyAuthentication SSHKeyType = "authentication"
	SSHKeySigning        SSHKeyType = "signing"
)

// Auth is who a GitHub request is made as: a host and that account's token.
type Auth struct {
	Host  string
	Token string
}

// OrgAccess is the outcome of GitHub.OrgAccess.
type OrgAccess string

const (
	OrgAccessOK          OrgAccess = "ok"
	OrgAccessSSORequired OrgAccess = "sso_required" // token not authorized for the org's SAML SSO
	OrgAccessNotFound    OrgAccess = "not_found"    // no such org, or not visible to the token
)

// System is the port to the local machine: a filesystem rooted at a
// configurable home directory and a runner for external commands
// (gh, git, ssh-keygen, ssh-add).
type System interface {
	// Platform is the operating system as runtime.GOOS spells it ("darwin",
	// "linux", "windows"). Per-OS behavior branches on it.
	Platform() string
	// Home is the user's home directory. All file access is rooted here.
	Home() string
	// Getenv returns the environment variable key, or "" when unset.
	Getenv(key string) string
	// ConfigDir is the user config directory (os.UserConfigDir in
	// production). MoonLink's config lives in ConfigDir()/moonlink.
	ConfigDir() string
	// ReadFile reads the named file. A missing file yields an error
	// matching fs.ErrNotExist.
	ReadFile(name string) ([]byte, error)
	// WriteFile replaces the named file with data, creating parent
	// directories as needed. Production writes atomically (temp + rename).
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// MkdirAll creates the directory path and any missing parents.
	MkdirAll(path string, perm fs.FileMode) error
	// Run executes an external command and returns its standard output.
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
	// Exec runs c, which may add environment variables or take over the
	// terminal. It returns standard output, or nil for an interactive
	// command.
	Exec(ctx context.Context, c Command) ([]byte, error)
}

// Command is an external command for System.Exec.
type Command struct {
	Name string
	Args []string
	// Env holds extra KEY=VALUE variables on top of the inherited
	// environment. It may carry secrets, so String leaves it out.
	Env []string
	// Interactive commands are attached to the user's terminal so they can
	// prompt, for example ssh-keygen asking for a passphrase.
	Interactive bool
}

// String is the command line, without Env.
func (c Command) String() string {
	return strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " "))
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
