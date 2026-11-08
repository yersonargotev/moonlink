// Package project discovers the Projects (v2) each profile can reach and
// pins or unpins them in the config. The CLI (`moonlink project ...`) uses
// it; the TUI reads the pins it writes.
package project

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/gh"
)

// Discovered is an open project together with the profile that reaches it.
type Discovered struct {
	app.Project
	Profile string
	Host    string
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

// Discover lists the open projects of every profile's owners (organizations,
// then the user account), in config order and by number within an owner.
// An owner that fails is reported in errs and skipped; the rest still list.
func Discover(ctx context.Context, a *app.App, cfg config.Config) (found []Discovered, errs []error) {
	for _, p := range cfg.Profiles {
		auth, err := Auth(ctx, a, p)
		if err != nil {
			for _, o := range p.Owners() {
				errs = append(errs, &OwnerError{p.Name, o, err})
			}
			continue
		}
		for _, o := range p.Owners() {
			ps, err := a.GitHub.Projects(ctx, auth, o)
			if err != nil {
				errs = append(errs, &OwnerError{p.Name, o, err})
				continue
			}
			slices.SortFunc(ps, func(x, y app.Project) int { return cmp.Compare(x.Number, y.Number) })
			for _, pr := range ps {
				if !pr.Closed {
					found = append(found, Discovered{Project: pr, Profile: p.Name, Host: p.Host})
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
	prof, ok := cfg.ProfileFor(owner)
	if !ok {
		return config.Pin{}, false, fmt.Errorf("no profile includes %q; add it to a profile's organizations in %s", owner, config.Path(a.System))
	}
	auth, err := Auth(ctx, a, prof)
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

// Auth is the GitHub identity of profile p, using its own gh token.
func Auth(ctx context.Context, a *app.App, p config.Profile) (app.Auth, error) {
	tok, err := gh.Token(ctx, a.System, p.Host, p.User)
	if err != nil {
		return app.Auth{}, err
	}
	return app.Auth{Host: p.Host, Token: tok}, nil
}
