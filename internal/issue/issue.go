// Package issue is the domain layer for acting on a single issue or pull
// request: looking it up by "<owner>/<repo>#<number>", reading its
// conversation, assigning someone, and commenting. Every call runs as the
// profile whose owners include the item's repository owner, with that
// profile's own token. The CLI
// (`moonlink issue|pr view|assign|comment`) and the TUI (`enter` on the
// detail, `a`, `c`) both go through it.
package issue

import (
	"context"
	"fmt"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// Get fetches the issue or pull request ref as the profile that owns its
// repository; its Kind says which it is.
func Get(ctx context.Context, a *app.App, cfg config.Config, ref string) (app.Item, error) {
	repo, number, err := app.ParseItemRef(ref)
	if err != nil {
		return app.Item{}, err
	}
	_, auth, err := authFor(ctx, a, cfg, repo)
	if err != nil {
		return app.Item{}, err
	}
	it, err := a.GitHub.Item(ctx, auth, repo, number)
	if err != nil {
		return app.Item{}, fmt.Errorf("get %s: %w", ref, err)
	}
	return it, nil
}

// Conversation fetches the conversation of issue or pull request
// repo#number as the profile that owns its repository.
func Conversation(ctx context.Context, a *app.App, cfg config.Config, repo string, number int) (app.Conversation, error) {
	prof, auth, err := authFor(ctx, a, cfg, repo)
	if err != nil {
		return app.Conversation{}, err
	}
	c, err := a.GitHub.Conversation(ctx, auth, repo, number)
	if err != nil {
		return app.Conversation{}, fmt.Errorf("read the conversation of %s#%d (profile %s): %w", repo, number, prof.Name, err)
	}
	return c, nil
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
	if it.AssignedTo(user) {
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
// afterwards, plus the new comment, authored by the owning profile's user.
// A blank body is refused.
func Comment(ctx context.Context, a *app.App, cfg config.Config, it app.Item, body string) (app.Item, app.Message, error) {
	if strings.TrimSpace(body) == "" {
		return app.Item{}, app.Message{}, fmt.Errorf("comment is empty")
	}
	prof, auth, err := authFor(ctx, a, cfg, it.Repo)
	if err != nil {
		return app.Item{}, app.Message{}, err
	}
	c, err := a.GitHub.AddComment(ctx, auth, it.ContentID, body)
	if err != nil {
		return app.Item{}, app.Message{}, fmt.Errorf("comment on %s (profile %s): %w", it.Key(), prof.Name, err)
	}
	c.Author = prof.User
	it.Comments++
	return it, c, nil
}

// authFor picks the profile whose owners include repo's owner and its token.
func authFor(ctx context.Context, a *app.App, cfg config.Config, repo string) (config.Profile, app.Auth, error) {
	owner, _, _ := strings.Cut(repo, "/")
	return gh.AuthFor(ctx, a.System, cfg, owner)
}
