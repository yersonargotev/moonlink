// Package issue is the domain layer for acting on a single issue or pull
// request: looking it up by "<owner>/<repo>#<number>", reading its
// conversation, assigning or unassigning someone, commenting, and attaching a sub-issue to
// a parent issue. Every call runs as the
// profile whose owners include the item's repository owner, with that
// profile's own token; when none does, the calls that take a
// fallbackProfile run as it: the acting profile (the profile saved with a
// pinned repository, the profile whose My work found the item, or one the
// user chose). Never as the active gh account. The CLI
// (`moonlink issue|pr view|assign|unassign|comment`) and the TUI (`enter` on the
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
// repository, else as fallbackProfile (see authFor); its Kind says which it is.
func Get(ctx context.Context, a *app.App, cfg config.Config, ref, fallbackProfile string) (app.Item, error) {
	f, err := lookup(ctx, a, cfg, ref, fallbackProfile)
	return f.item, err
}

// found is an item read by reference, with the profile and token it was
// read as.
type found struct {
	item    app.Item
	profile config.Profile
	auth    app.Auth
}

// lookup fetches the issue or pull request ref as the profile that owns its
// repository, else as fallbackProfile. Its errors name ref, and the profile once
// one is picked.
func lookup(ctx context.Context, a *app.App, cfg config.Config, ref, fallbackProfile string) (found, error) {
	repo, number, err := app.ParseItemRef(ref)
	if err != nil {
		return found{}, err
	}
	prof, auth, err := authFor(ctx, a, cfg, repo, fallbackProfile)
	if err != nil {
		return found{}, fmt.Errorf("%s: %w", ref, err)
	}
	it, err := a.GitHub.Item(ctx, auth, repo, number)
	if err != nil {
		return found{}, fmt.Errorf("%s (profile %s): %w", ref, prof.Name, err)
	}
	return found{item: it, profile: prof, auth: auth}, nil
}

// Parent is an issue that takes sub-issues, resolved as the profile that
// owns its repository. It may be in another repository than its sub-issues
// and need not be an item of any project.
type Parent struct {
	ref       app.IssueRef
	contentID string
	profile   string
	auth      app.Auth
}

// GetParent fetches issue ref as the profile that owns its repository, to
// be a parent. A pull request is refused.
func GetParent(ctx context.Context, a *app.App, cfg config.Config, ref string) (Parent, error) {
	f, err := lookup(ctx, a, cfg, ref, "")
	if err != nil {
		return Parent{}, fmt.Errorf("parent: %w", err)
	}
	it := f.item
	if it.Kind != app.KindIssue {
		return Parent{}, fmt.Errorf("parent %s is %s; only an issue can have sub-issues", it.Key(), it.Kind.Noun())
	}
	return Parent{ref: app.IssueRef{Repo: it.Repo, Number: it.Number}, contentID: it.ContentID, profile: f.profile.Name, auth: f.auth}, nil
}

// Key is the parent's "<owner>/<repo>#<number>".
func (p Parent) Key() string { return p.ref.Key() }

// Attach makes child a sub-issue of p, as p's profile, since the parent is
// what changes, and returns child with p as its parent.
func (p Parent) Attach(ctx context.Context, a *app.App, child app.Item) (app.Item, error) {
	if err := a.GitHub.AddSubIssue(ctx, p.auth, p.contentID, child.ContentID); err != nil {
		return child, fmt.Errorf("profile %s: %w", p.profile, err)
	}
	ref := p.ref
	child.Parent = &ref
	return child, nil
}

// SubIssue is the outcome of SetParent.
type SubIssue struct {
	Item    app.Item // the sub-issue with its parent afterwards
	Profile string   // the profile the sub-issue was read as
	Changed bool     // false when it already had that parent
}

// SetParent makes issue ref a sub-issue of issue parentRef. Both must be
// issues, and not the same one. An issue that already has that parent is a
// no-op; one with another parent is refused, naming it, since MoonLink
// never replaces a parent. Deeper cycles are left for GitHub to refuse.
func SetParent(ctx context.Context, a *app.App, cfg config.Config, ref, parentRef string) (SubIssue, error) {
	f, err := lookup(ctx, a, cfg, ref, "")
	if err != nil {
		return SubIssue{}, err
	}
	it := f.item
	if it.Kind != app.KindIssue {
		return SubIssue{}, fmt.Errorf("%s is %s; only an issue can be a sub-issue", it.Key(), it.Kind.Noun())
	}
	p, err := GetParent(ctx, a, cfg, parentRef)
	if err != nil {
		return SubIssue{}, err
	}
	if strings.EqualFold(it.Key(), p.Key()) {
		return SubIssue{}, fmt.Errorf("%s cannot be a sub-issue of itself", it.Key())
	}
	if cur := it.Parent; cur != nil {
		if strings.EqualFold(cur.Key(), p.Key()) {
			return SubIssue{Item: it, Profile: f.profile.Name}, nil
		}
		return SubIssue{}, fmt.Errorf("%s is already a sub-issue of %s; MoonLink never replaces a parent", it.Key(), cur.Key())
	}
	it, err = p.Attach(ctx, a, it)
	if err != nil {
		return SubIssue{}, fmt.Errorf("attach %s to %s: %w", it.Key(), p.Key(), err)
	}
	return SubIssue{Item: it, Profile: f.profile.Name, Changed: true}, nil
}

// Conversation fetches the conversation of issue or pull request
// repo#number as the profile that owns its repository, else as fallbackProfile.
func Conversation(ctx context.Context, a *app.App, cfg config.Config, repo string, number int, fallbackProfile string) (app.Conversation, error) {
	prof, auth, err := authFor(ctx, a, cfg, repo, fallbackProfile)
	if err != nil {
		return app.Conversation{}, err
	}
	c, err := a.GitHub.Conversation(ctx, auth, repo, number)
	if err != nil {
		return app.Conversation{}, fmt.Errorf("read the conversation of %s#%d (profile %s): %w", repo, number, prof.Name, err)
	}
	return c, nil
}

// Assignment is the outcome of Assign and Unassign.
type Assignment struct {
	Item    app.Item // it with its assignees afterwards
	User    string   // who was assigned (Assign) or unassigned (Unassign)
	Changed bool     // false when User already was (Assign) or was not (Unassign) assigned
}

// Assign assigns user to it, or the acting profile's user when user is
// empty, as the profile that owns its repository, else as fallbackProfile.
// Someone already assigned (logins compare case-insensitively) is a
// no-op that makes no request.
func Assign(ctx context.Context, a *app.App, cfg config.Config, it app.Item, user, fallbackProfile string) (Assignment, error) {
	return setAssigned(ctx, a, cfg, it, user, fallbackProfile, true)
}

// Unassign unassigns user from it, or the acting profile's user when user
// is empty, as the profile that owns its repository, else as
// fallbackProfile. Someone not assigned (logins compare case-insensitively)
// is a no-op that makes no request, so it should be a fresh read, as Get
// returns. User is who was unassigned.
func Unassign(ctx context.Context, a *app.App, cfg config.Config, it app.Item, user, fallbackProfile string) (Assignment, error) {
	return setAssigned(ctx, a, cfg, it, user, fallbackProfile, false)
}

// setAssigned assigns user to it (assigned) or unassigns user from it,
// unless it already is or is not assigned; see Assign and Unassign.
func setAssigned(ctx context.Context, a *app.App, cfg config.Config, it app.Item, user, fallbackProfile string, assigned bool) (Assignment, error) {
	prof, auth, err := authFor(ctx, a, cfg, it.Repo, fallbackProfile)
	if err != nil {
		return Assignment{}, err
	}
	if user == "" {
		user = prof.User
	}
	if it.AssignedTo(user) == assigned {
		return Assignment{Item: it, User: user}, nil
	}
	write, action := a.GitHub.AddAssignee, "assign %s to %s"
	if !assigned {
		write, action = a.GitHub.RemoveAssignee, "unassign %s from %s"
	}
	assignees, err := write(ctx, auth, it.ContentID, user)
	if err != nil {
		return Assignment{}, fmt.Errorf(action+" (profile %s): %w", user, it.Key(), prof.Name, err)
	}
	it.Assignees = assignees
	return Assignment{Item: it, User: user, Changed: true}, nil
}

// Comment posts body on it and returns it with its comment count
// afterwards, plus the new comment, authored by the acting profile's user:
// the profile that owns its repository, else fallbackProfile. A blank body is
// refused.
func Comment(ctx context.Context, a *app.App, cfg config.Config, it app.Item, body, fallbackProfile string) (app.Item, app.Message, error) {
	if strings.TrimSpace(body) == "" {
		return app.Item{}, app.Message{}, fmt.Errorf("comment is empty")
	}
	prof, auth, err := authFor(ctx, a, cfg, it.Repo, fallbackProfile)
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

// authFor picks the profile whose owners include repo's owner, else the
// profile named fallbackProfile ("" for none), and its token. With neither, its error
// names the owner no profile includes.
func authFor(ctx context.Context, a *app.App, cfg config.Config, repo, fallbackProfile string) (config.Profile, app.Auth, error) {
	owner, _, _ := strings.Cut(repo, "/")
	if prof, ok := cfg.RepoProfile(owner, fallbackProfile); ok {
		auth, err := gh.Auth(ctx, a.System, prof)
		return prof, auth, err
	}
	return gh.AuthFor(ctx, a.System, cfg, owner)
}
