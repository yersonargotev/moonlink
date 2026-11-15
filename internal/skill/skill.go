// Package skill installs MoonLink's own skill into coding agents: a stub
// that sends the agent to `moonlink skill show` for the agent guide. It
// manages that one skill and never touches one it did not install.
package skill

import (
	_ "embed"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"

	"github.com/yersonargotev/moonlink/internal/app"
)

// Name is the skill's name and the directory each agent holds it in.
const Name = "moonlink-cli"

// stub is the SKILL.md MoonLink installs. Its moonlink-stub marker says
// MoonLink wrote it; bump the marker's number when the stub's text changes.
//
//go:embed stub.md
var stub string

var marker = regexp.MustCompile(`(?m)^\s*moonlink-stub:`)

// State is what a destination holds.
type State string

const (
	Installed State = "installed" // the current stub
	Outdated  State = "outdated"  // a stub from another MoonLink version
	Missing   State = "missing"   // nothing
	Conflict  State = "conflict"  // something MoonLink did not install
)

// Destination is one agent's copy of the skill.
type Destination struct {
	Agent string `json:"agent"`
	Path  string `json:"path"` // the skill directory
	State State  `json:"state"`
}

func (d Destination) file() string { return filepath.Join(d.Path, "SKILL.md") }

// Status reports every destination, user level only: Claude Code's config
// directory (CLAUDE_CONFIG_DIR, else ~/.claude) and ~/.agents, which Codex
// and compatible agents read.
func Status(sys app.System) []Destination {
	claude := sys.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(sys.Home(), ".claude")
	}
	ds := []Destination{
		{Agent: "claude", Path: filepath.Join(claude, "skills", Name)},
		{Agent: "agents", Path: filepath.Join(sys.Home(), ".agents", "skills", Name)},
	}
	for i := range ds {
		ds[i].State = state(sys, ds[i])
	}
	return ds
}

func state(sys app.System, d Destination) State {
	b, err := sys.ReadFile(d.file())
	switch {
	case err == nil && string(b) == stub:
		return Installed
	case err == nil && marker.Match(b):
		return Outdated
	case err == nil:
		return Conflict
	}
	// No readable SKILL.md. Only a path that does not exist at all is free
	// to install into; a directory without one, or anything unreadable,
	// belongs to someone else.
	if _, err := sys.ReadFile(d.Path); errors.Is(err, fs.ErrNotExist) {
		return Missing
	}
	return Conflict
}

// Setup installs or updates the stub in every destination except those in
// conflict, which it leaves untouched. It returns the destinations as they
// were before, so the caller can say what changed.
func Setup(sys app.System) ([]Destination, error) {
	ds := Status(sys)
	for _, d := range ds {
		if d.State != Missing && d.State != Outdated {
			continue
		}
		if err := sys.WriteFile(d.file(), []byte(stub), 0o644); err != nil {
			return ds, err
		}
	}
	return ds, nil
}

// Remove deletes MoonLink's stub from every destination that holds one. It
// returns the destinations as they were before.
func Remove(sys app.System) ([]Destination, error) {
	ds := Status(sys)
	for _, d := range ds {
		if d.State != Installed && d.State != Outdated {
			continue
		}
		if err := sys.Remove(d.file()); err != nil {
			return ds, err
		}
		// The directory goes too unless the user put other files in it.
		_ = sys.Remove(d.Path)
	}
	return ds, nil
}
