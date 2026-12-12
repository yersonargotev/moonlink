// Package config loads MoonLink's YAML config from
// <user config dir>/moonlink/config.yaml through the app.System port.
//
// Unknown keys are rejected so typos surface early.
//
// MoonLink writes the file only through AddPin, RemovePin, AddRepo, and
// RemoveRepo, which edit the YAML node tree via app.System.WriteFile so the
// user's comments survive.
// Follow the same edit pattern for any future config write.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/yersonargotev/moonlink/internal/app"
)

// DefaultHost is the host a profile uses when it names none.
const DefaultHost = "github.com"

// Config is the parsed config file.
type Config struct {
	Profiles []Profile `yaml:"profiles"`
	Pinned   []Pin     `yaml:"pinned,omitempty"`
	// PinnedRepos are the repositories shown in the sidebar's Repositories
	// section with all of their issues and pull requests.
	PinnedRepos []PinnedRepo `yaml:"pinned_repos,omitempty"`
	// RefreshMinutes is how often the TUI refreshes automatically; zero
	// means DefaultRefreshMinutes.
	RefreshMinutes int `yaml:"refresh_minutes,omitempty"`
	// StatusMapping overrides, per project ref ("<owner>/<number>"), the
	// Today group of Status option names (case-insensitive), e.g.
	//
	//	status_mapping:
	//	  acme/12:
	//	    Cooking: in_progress
	StatusMapping map[string]map[string]app.StatusGroup `yaml:"status_mapping,omitempty"`
	// DefaultScope is what lists and Today show until toggled: ScopeMine
	// (the default when empty) or ScopeAll.
	DefaultScope string `yaml:"default_scope,omitempty"`
}

// Scopes for DefaultScope.
const (
	ScopeMine = "mine" // items of the profile user
	ScopeAll  = "all"  // the whole project
)

// AllByDefault reports whether lists and Today show the whole project
// unless told otherwise.
func (c Config) AllByDefault() bool { return c.DefaultScope == ScopeAll }

// DefaultRefreshMinutes is the automatic refresh interval when the config
// sets none.
const DefaultRefreshMinutes = 5

// RefreshInterval is how often the TUI refreshes automatically.
func (c Config) RefreshInterval() time.Duration {
	if c.RefreshMinutes > 0 {
		return time.Duration(c.RefreshMinutes) * time.Minute
	}
	return DefaultRefreshMinutes * time.Minute
}

// StatusOverride is the group the config maps status to in project ref,
// if any. Refs and status names compare case-insensitively.
func (c Config) StatusOverride(ref, status string) (app.StatusGroup, bool) {
	for r, m := range c.StatusMapping {
		if !strings.EqualFold(r, ref) {
			continue
		}
		for name, g := range m {
			if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(status)) {
				return g, true
			}
		}
	}
	return "", false
}

// PinsByOwner are the pins grouped by owner (case-insensitive), keeping
// config order within an owner: the sidebar order.
func (c Config) PinsByOwner() []Pin {
	pins := slices.Clone(c.Pinned)
	slices.SortStableFunc(pins, func(x, y Pin) int {
		return strings.Compare(strings.ToLower(x.Owner), strings.ToLower(y.Owner))
	})
	return pins
}

// ReposByOwner are the pinned repositories grouped by owner
// (case-insensitive), keeping config order within an owner: the sidebar
// order.
func (c Config) ReposByOwner() []PinnedRepo {
	repos := slices.Clone(c.PinnedRepos)
	slices.SortStableFunc(repos, func(x, y PinnedRepo) int {
		return strings.Compare(strings.ToLower(x.Owner), strings.ToLower(y.Owner))
	})
	return repos
}

// Pin is a pinned project, shown in the TUI sidebar. Title is recorded at
// pin time so the sidebar renders without a network call.
type Pin struct {
	Owner  string `yaml:"owner"`
	Number int    `yaml:"number"`
	Title  string `yaml:"title,omitempty"`
}

// Ref is the pin's "<owner>/<number>".
func (p Pin) Ref() string { return fmt.Sprintf("%s/%d", p.Owner, p.Number) }

// Is reports whether p names owner/number (owner compared case-insensitively).
func (p Pin) Is(owner string, number int) bool {
	return p.Number == number && strings.EqualFold(p.Owner, owner)
}

// PinnedRepo is a pinned repository. Profile is set only when no profile's
// owners include Owner: it names the profile that reads the repository.
type PinnedRepo struct {
	Owner   string `yaml:"owner"`
	Name    string `yaml:"name"`
	Profile string `yaml:"profile,omitempty"`
}

// Repo is the pinned repository's "<owner>/<name>".
func (r PinnedRepo) Repo() string { return r.Owner + "/" + r.Name }

// Is reports whether r names owner/name (compared case-insensitively).
func (r PinnedRepo) Is(owner, name string) bool {
	return strings.EqualFold(r.Owner, owner) && strings.EqualFold(r.Name, name)
}

// RepoProfile is the profile that reads and writes a repository of owner:
// the profile whose owners include owner, else the profile named saved (a
// pinned repository's Profile). It reports false when neither exists.
func (c Config) RepoProfile(owner, saved string) (Profile, bool) {
	if p, ok := c.ProfileFor(owner); ok {
		return p, true
	}
	p, err := c.ProfileNamed(saved)
	return p, err == nil
}

// ProfileForRepo is the profile that reads and writes repository
// owner/name: the profile whose owners include owner, else PinProfile.
func (c Config) ProfileForRepo(owner, name string) (Profile, bool) {
	if p, ok := c.ProfileFor(owner); ok {
		return p, true
	}
	return c.PinProfile(owner, name)
}

// PinProfile is the profile saved with the pin of repository owner/name,
// which pinned_repos has only when no profile's owners include owner. It
// reports false when the repository is not pinned with one.
func (c Config) PinProfile(owner, name string) (Profile, bool) {
	i := slices.IndexFunc(c.PinnedRepos, func(r PinnedRepo) bool { return r.Is(owner, name) })
	if i < 0 {
		return Profile{}, false
	}
	p, err := c.ProfileNamed(c.PinnedRepos[i].Profile)
	return p, err == nil
}

// ProfileNamed is the profile called name; its error says no profile has
// that name.
func (c Config) ProfileNamed(name string) (Profile, error) {
	i := slices.IndexFunc(c.Profiles, func(p Profile) bool { return name != "" && p.Name == name })
	if i < 0 {
		names := make([]string, len(c.Profiles))
		for i, p := range c.Profiles {
			names[i] = p.Name
		}
		return Profile{}, fmt.Errorf("no profile named %q; the profiles are %s", name, strings.Join(names, ", "))
	}
	return c.Profiles[i], nil
}

// Profile binds a host and a gh account to the organizations it owns.
// Requests to an organization use the token of the profile that owns it.
type Profile struct {
	Name          string   `yaml:"name"`
	Host          string   `yaml:"host"`
	User          string   `yaml:"user"`
	Organizations []string `yaml:"organizations"`
	// CollaboratorOwners are the owners whose repositories the account
	// reaches only as an outside collaborator, not as a member: they route
	// to the profile like its organizations, but are not checked for SSO
	// and have no projects to discover.
	CollaboratorOwners []string `yaml:"collaborator_owners,omitempty"`
}

// Owners are the logins whose repositories the profile acts on: its
// organizations, its own user account, then its collaborator owners,
// without duplicates.
func (p Profile) Owners() []string {
	return dedupe(append(p.ProjectOwners(), p.CollaboratorOwners...))
}

// ProjectOwners are the logins whose Projects the profile reaches: its
// organizations, then its own user account, without duplicates.
func (p Profile) ProjectOwners() []string {
	return dedupe(append(slices.Clone(p.Organizations), p.User))
}

// dedupe drops the logins that repeat an earlier one (case-insensitively).
func dedupe(logins []string) []string {
	var owners []string
	for _, o := range logins {
		if !slices.ContainsFunc(owners, func(s string) bool { return strings.EqualFold(s, o) }) {
			owners = append(owners, o)
		}
	}
	return owners
}

// SSOOrgs are the profile's organizations that can enforce SAML SSO: all
// but the profile's own user login, which Example lists there too.
func (p Profile) SSOOrgs() []string {
	return slices.DeleteFunc(slices.Clone(p.Organizations), func(o string) bool { return strings.EqualFold(o, p.User) })
}

// ProfileFor returns the first profile whose Owners include owner
// (logins compare case-insensitively, as on GitHub).
func (c Config) ProfileFor(owner string) (Profile, bool) {
	for _, p := range c.Profiles {
		if slices.ContainsFunc(p.Owners(), func(s string) bool { return strings.EqualFold(s, owner) }) {
			return p, true
		}
	}
	return Profile{}, false
}

// ProfileOn returns the first profile on host whose Owners include owner
// (hosts and logins compare case-insensitively).
func (c Config) ProfileOn(host, owner string) (Profile, bool) {
	for _, p := range c.Profiles {
		if strings.EqualFold(p.Host, host) && slices.ContainsFunc(p.Owners(), func(s string) bool { return strings.EqualFold(s, owner) }) {
			return p, true
		}
	}
	return Profile{}, false
}

// HasHost reports whether a profile is on host (compared case-insensitively).
func (c Config) HasHost(host string) bool {
	return slices.ContainsFunc(c.Profiles, func(p Profile) bool { return strings.EqualFold(p.Host, host) })
}

// Format renders a config file holding only profiles, in the style of
// Example: one block per profile, organizations as a flow list.
func Format(profiles []Profile) []byte {
	var b strings.Builder
	b.WriteString("profiles:\n")
	for _, p := range profiles {
		fmt.Fprintf(&b, "  - name: %s\n    host: %s\n    user: %s\n    organizations: [%s]\n",
			p.Name, p.Host, p.User, strings.Join(p.Organizations, ", "))
	}
	return []byte(b.String())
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
	return fmt.Sprintf("no config file at %s\n\nRun `moonlink init` to create it from your gh accounts, or write it by hand, for example:\n\n%s", e.Path, Example)
}

// AddOwnerHint tells how to make a profile include an owner, for the
// errors that find no profile including it.
func AddOwnerHint(sys app.System) string {
	return fmt.Sprintf("add it to a profile's organizations, or to its collaborator_owners when the account is only a collaborator there, in %s", Path(sys))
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
	switch c.DefaultScope {
	case "", ScopeMine, ScopeAll:
	default:
		return fmt.Errorf("default_scope %q: want one of: mine, all", c.DefaultScope)
	}
	if c.RefreshMinutes < 0 {
		return errors.New("refresh_minutes must be positive")
	}
	for i, p := range c.Pinned {
		if p.Owner == "" || p.Number <= 0 {
			return fmt.Errorf("pinned %d: owner and a positive number are required", i+1)
		}
	}
	for i, r := range c.PinnedRepos {
		switch _, covered := c.ProfileFor(r.Owner); {
		case r.Owner == "" || r.Name == "":
			return fmt.Errorf("pinned_repos %d: owner and name are required", i+1)
		case r.Profile != "":
			if _, err := c.ProfileNamed(r.Profile); err != nil {
				return fmt.Errorf("pinned_repos %s: %w", r.Repo(), err)
			}
		case !covered:
			return fmt.Errorf("pinned_repos %s: no profile includes %q; set its profile", r.Repo(), r.Owner)
		}
	}
	for ref, m := range c.StatusMapping {
		for name, g := range m {
			if !slices.Contains(app.StatusGroups, g) {
				return fmt.Errorf("status_mapping %s: %q maps to %q; want one of: in_progress, up_next, done", ref, name, g)
			}
		}
	}
	return nil
}

// AddPin appends pin to the config file unless owner/number is already
// pinned. It reports whether the file changed.
func AddPin(sys app.System, pin Pin) (bool, error) {
	c, err := Load(sys)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(c.Pinned, func(p Pin) bool { return p.Is(pin.Owner, pin.Number) }) {
		return false, nil
	}
	return true, edit(sys, func(root *yaml.Node) error {
		var n yaml.Node
		if err := n.Encode(pin); err != nil {
			return err
		}
		seq := seqNode(root, "pinned")
		seq.Style = 0 // block style, even if the user wrote `pinned: []`
		seq.Content = append(seq.Content, &n)
		return nil
	})
}

// RemovePin removes owner/number from the config file's pins. It reports
// whether the file changed.
func RemovePin(sys app.System, owner string, number int) (bool, error) {
	c, err := Load(sys)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(c.Pinned, func(p Pin) bool { return p.Is(owner, number) })
	if i < 0 {
		return false, nil
	}
	return true, edit(sys, func(root *yaml.Node) error {
		seq := seqNode(root, "pinned")
		seq.Content = slices.Delete(seq.Content, i, i+1)
		return nil
	})
}

// AddRepo appends repo to the config file's pinned repositories unless it is
// already pinned. It reports the pinned entry and whether the file changed.
func AddRepo(sys app.System, repo PinnedRepo) (PinnedRepo, bool, error) {
	c, err := Load(sys)
	if err != nil {
		return PinnedRepo{}, false, err
	}
	if i := slices.IndexFunc(c.PinnedRepos, func(r PinnedRepo) bool { return r.Is(repo.Owner, repo.Name) }); i >= 0 {
		return c.PinnedRepos[i], false, nil
	}
	return repo, true, edit(sys, func(root *yaml.Node) error {
		var n yaml.Node
		if err := n.Encode(repo); err != nil {
			return err
		}
		seq := seqNode(root, "pinned_repos")
		seq.Style = 0 // block style, even if the user wrote `pinned_repos: []`
		seq.Content = append(seq.Content, &n)
		return nil
	})
}

// RemoveRepo removes owner/name from the config file's pinned repositories.
// It reports whether the file changed.
func RemoveRepo(sys app.System, owner, name string) (bool, error) {
	c, err := Load(sys)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(c.PinnedRepos, func(r PinnedRepo) bool { return r.Is(owner, name) })
	if i < 0 {
		return false, nil
	}
	return true, edit(sys, func(root *yaml.Node) error {
		seq := seqNode(root, "pinned_repos")
		seq.Content = slices.Delete(seq.Content, i, i+1)
		return nil
	})
}

// edit rewrites the config file through its YAML node tree, so the user's
// comments, key order, and unrelated values survive. Load must succeed first.
func edit(sys app.System, change func(root *yaml.Node) error) error {
	path := Path(sys)
	data, err := sys.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if err := change(doc.Content[0]); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return sys.WriteFile(path, buf.Bytes(), 0o600)
}

// seqNode returns the key sequence of the top-level mapping, adding an
// empty one if absent.
func seqNode(root *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			n := root.Content[i+1]
			if n.Kind != yaml.SequenceNode { // `key:` with no value
				*n = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			}
			return n
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, seq)
	return seq
}
