// Package issue is the domain layer for acting on a single issue or pull
// request: looking it up by "<owner>/<repo>#<number>", assigning someone,
// and commenting. Every call runs as the profile whose owners include the
// item's repository owner, with that profile's own token. The CLI
// (`moonlink issue assign|comment`) and the TUI (`a`, `c`) both go through
// it.
package issue

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/project"
)

// ParseRef parses "<owner>/<repo>#<number>" into repo ("<owner>/<repo>")
// and number.
func ParseRef(ref string) (repo string, number int, err error) {
	repo, num, ok := strings.Cut(ref, "#")
	owner, name, slash := strings.Cut(repo, "/")
	n, convErr := strconv.Atoi(num)
	if !ok || !slash || owner == "" || name == "" || strings.Contains(name, "/") || convErr != nil || n <= 0 {
		return "", 0, fmt.Errorf("invalid issue %q: want <owner>/<repo>#<number>, e.g. acme/web#18", ref)
	}
	return repo, n, nil
}

// Get fetches issue ref as the profile that owns its repository.
func Get(ctx context.Context, a *app.App, cfg config.Config, ref string) (app.Item, error) {
	repo, number, err := ParseRef(ref)
	if err != nil {
		return app.Item{}, err
	}
	_, auth, err := authFor(ctx, a, cfg, repo)
	if err != nil {
		return app.Item{}, err
	}
	it, err := a.GitHub.Issue(ctx, auth, repo, number)
	if err != nil {
		return app.Item{}, fmt.Errorf("get %s: %w", ref, err)
	}
	return it, nil
}

// Assignment is the outcome of Assign.
type Assignment struct {
	Item    app.Item // it with its assignees afterwards
	User    string   // who was assigned
	Changed bool     // false when User was already assigned
}

// Assign assigns user to it, or the owning profile's user when user is
// empty. Someone already assigned (logins compare case-insensitively) is a
// no-op that makes no request.
func Assign(ctx context.Context, a *app.App, cfg config.Config, it app.Item, user string) (Assignment, error) {
	prof, auth, err := authFor(ctx, a, cfg, it.Repo)
	if err != nil {
		return Assignment{}, err
	}
	if user == "" {
		user = prof.User
	}
	if slices.ContainsFunc(it.Assignees, func(l string) bool { return strings.EqualFold(l, user) }) {
		return Assignment{Item: it, User: user}, nil
	}
	assignees, err := a.GitHub.AddAssignee(ctx, auth, it.ContentID, user)
	if err != nil {
		return Assignment{}, fmt.Errorf("assign %s to %s (profile %s): %w", user, it.Key(), prof.Name, err)
	}
	it.Assignees = assignees
	return Assignment{Item: it, User: user, Changed: true}, nil
}

// Comment posts body on it and returns it with its comment count
// afterwards, plus the new comment's URL. A blank body is refused.
func Comment(ctx context.Context, a *app.App, cfg config.Config, it app.Item, body string) (app.Item, string, error) {
	if strings.TrimSpace(body) == "" {
		return app.Item{}, "", fmt.Errorf("comment is empty")
	}
	prof, auth, err := authFor(ctx, a, cfg, it.Repo)
	if err != nil {
		return app.Item{}, "", err
	}
	url, err := a.GitHub.AddComment(ctx, auth, it.ContentID, body)
	if err != nil {
		return app.Item{}, "", fmt.Errorf("comment on %s (profile %s): %w", it.Key(), prof.Name, err)
	}
	it.Comments++
	return it, url, nil
}

// authFor picks the profile whose owners include repo's owner and its token.
func authFor(ctx context.Context, a *app.App, cfg config.Config, repo string) (config.Profile, app.Auth, error) {
	owner, _, _ := strings.Cut(repo, "/")
	prof, ok := cfg.ProfileFor(owner)
	if !ok {
		return config.Profile{}, app.Auth{}, fmt.Errorf("no profile includes %q; add it to a profile's organizations in %s", owner, config.Path(a.System))
	}
	auth, err := project.Auth(ctx, a, prof)
	return prof, auth, err
}
