// Package config loads MoonLink's YAML config from
// <user config dir>/moonlink/config.yaml through the app.System port.
//
// Later tickets add fields (pinned projects, status mapping, refresh
// interval, default scope) to Config; unknown keys are rejected so typos
// surface early.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// DefaultHost is the host a profile uses when it names none.
const DefaultHost = "github.com"

// Config is the parsed config file.
type Config struct {
	Profiles []Profile `yaml:"profiles"`
}

// Profile binds a host and a gh account to the organizations it owns.
// Requests to an organization use the token of the profile that owns it.
type Profile struct {
	Name          string   `yaml:"name"`
	Host          string   `yaml:"host"`
	User          string   `yaml:"user"`
	Organizations []string `yaml:"organizations"`
}

// Example is a minimal config file, shown when none exists.
const Example = `profiles:
  - name: personal
    host: github.com
    user: your-personal-login
    organizations: [your-personal-login]
  - name: work
    host: github.com
    user: your-work-login
    organizations: [your-company]
`

// NotFoundError reports a missing config file.
type NotFoundError struct{ Path string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no config file at %s\n\nCreate it with your profiles, for example:\n\n%s", e.Path, Example)
}

// Path is where the config file lives for sys.
func Path(sys app.System) string {
	return filepath.Join(sys.ConfigDir(), "moonlink", "config.yaml")
}

// Load reads and validates the config file. A missing file yields a
// *NotFoundError.
func Load(sys app.System) (Config, error) {
	path := Path(sys)
	data, err := sys.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, &NotFoundError{Path: path}
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := c.normalize(); err != nil {
		return Config{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	return c, nil
}

func (c *Config) normalize() error {
	if len(c.Profiles) == 0 {
		return errors.New("no profiles defined")
	}
	seen := map[string]bool{}
	for i := range c.Profiles {
		p := &c.Profiles[i]
		switch {
		case p.Name == "":
			return fmt.Errorf("profile %d: name is required", i+1)
		case seen[p.Name]:
			return fmt.Errorf("profile %q: duplicate name", p.Name)
		case p.User == "":
			return fmt.Errorf("profile %q: user is required", p.Name)
		}
		seen[p.Name] = true
		if p.Host == "" {
			p.Host = DefaultHost
		}
	}
	return nil
}
