// Package project discovers the Projects (v2) each profile can reach and
// pins or unpins them in the config. The CLI (`moonlink project ...`) uses
// it; the TUI reads the pins it writes.
package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// Discovered is an open project together with the profile that reaches it.
type Discovered struct {
	app.Project
	Profile config.Profile
}

// OwnerError reports an owner whose projects could not be listed.
type OwnerError struct {
	Profile, Owner string
	Err            error
}

func (e *OwnerError) Error() string {
	return fmt.Sprintf("%s (profile %s): %v", e.Owner, e.Profile, e.Err)
}

func (e *OwnerError) Unwrap() error { return e.Err }

// ProfileError reports a failure of the profile itself, whichever owner or
// project met it: its token lacks a scope.
type ProfileError struct {
	Profile string
	Err     error
}

func (e *ProfileError) Error() string { return fmt.Sprintf("profile %s: %v", e.Profile, e.Err) }

func (e *ProfileError) Unwrap() error { return e.Err }

// ScopeFailure returns err as a ProfileError of profile when a missing token
// scope caused it, so every request the profile fails that way reports the
// same text.
func ScopeFailure(profile string, err error) (*ProfileError, bool) {
	var scope *app.ScopeError
	if !errors.As(err, &scope) {
		return nil, false
	}
	return &ProfileError{profile, scope}, true
}

// Discover lists the open projects of every profile's owners (organizations,
// then the user account), in config order and by number within an owner.
// An owner that fails is reported in errs and skipped; the rest still list.
// A profile whose token lacks a scope is reported once, as a ProfileError,
// and its remaining owners are skipped. Each profile's identity comes from
// auths, so a caller that goes on to load the projects shares its lookups.
func Discover(ctx context.Context, a *app.App, auths *gh.Auths, cfg config.Config) (found []Discovered, errs []error) {
	for _, p := range cfg.Profiles {
		auth, err := auths.Auth(ctx, p)
		if err != nil {
			for _, o := range p.ProjectOwners() {
				errs = append(errs, &OwnerError{p.Name, o, err})
			}
			continue
		}
		for _, o := range p.ProjectOwners() {
			ps, err := a.GitHub.Projects(ctx, auth, o)
			if pe, ok := ScopeFailure(p.Name, err); ok {
				errs = append(errs, pe)
				break
			}
			if err != nil {
				errs = append(errs, &OwnerError{p.Name, o, err})
				continue
			}
			slices.SortFunc(ps, func(x, y app.Project) int { return cmp.Compare(x.Number, y.Number) })
			for _, pr := range ps {
				if !pr.Closed {
					found = append(found, Discovered{Project: pr, Profile: p})
				}
			}
		}
	}
	return found, errs
}

// ParseRef parses "<owner>/<number>".
func ParseRef(ref string) (owner string, number int, err error) {
	owner, num, ok := strings.Cut(ref, "/")
	n, convErr := strconv.Atoi(num)
	if !ok || owner == "" || convErr != nil || n <= 0 {
		return "", 0, fmt.Errorf("invalid project %q: want <owner>/<number>, e.g. acme/12", ref)
	}
	return owner, n, nil
}

// Pin looks up ref on GitHub as the profile that owns its owner and pins it
// in the config. It reports the pin and whether the config changed (false
// when it was already pinned).
func Pin(ctx context.Context, a *app.App, cfg config.Config, ref string) (config.Pin, bool, error) {
	owner, number, err := ParseRef(ref)
	if err != nil {
		return config.Pin{}, false, err
	}
	if i := slices.IndexFunc(cfg.Pinned, func(p config.Pin) bool { return p.Is(owner, number) }); i >= 0 {
		return cfg.Pinned[i], false, nil
	}
	prof, auth, err := gh.AuthFor(ctx, a.System, cfg, owner)
	if err != nil {
		return config.Pin{}, false, err
	}
	ps, err := a.GitHub.Projects(ctx, auth, owner)
	if err != nil {
		return config.Pin{}, false, fmt.Errorf("list %s projects (profile %s): %w", owner, prof.Name, err)
	}
	i := slices.IndexFunc(ps, func(p app.Project) bool { return p.Number == number })
	switch {
	case i < 0:
		return config.Pin{}, false, fmt.Errorf("%s/%d not found; see `moonlink project list`", owner, number)
	case ps[i].Closed:
		return config.Pin{}, false, fmt.Errorf("%s/%d is closed", owner, number)
	}
	pin := config.Pin{Owner: ps[i].Owner, Number: number, Title: ps[i].Title}
	changed, err := config.AddPin(a.System, pin)
	return pin, changed, err
}

// Unpin removes ref from the config's pins. It reports whether the config
// changed (false when it was not pinned).
func Unpin(a *app.App, ref string) (bool, error) {
	owner, number, err := ParseRef(ref)
	if err != nil {
		return false, err
	}
	return config.RemovePin(a.System, owner, number)
}
