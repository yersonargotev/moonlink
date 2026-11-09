package board

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/gh"
)

// IsLinked reports whether repo ("<owner>/<name>") is linked to the
// project, case-insensitively.
func (b Board) IsLinked(repo string) bool {
	return slices.ContainsFunc(b.Linked, func(r string) bool { return strings.EqualFold(r, repo) })
}

// ParseRepo checks repo is "<owner>/<name>".
func ParseRepo(repo string) (string, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	if !ok || owner == "" || name == "" || strings.ContainsAny(name, "/#") {
		return "", fmt.Errorf("invalid repository %q: want <owner>/<name>, e.g. acme/web", repo)
	}
	return owner + "/" + name, nil
}

// Link links repo ("<owner>/<name>") to the project as the board's profile.
// It reports false, without calling GitHub, when repo is already linked.
func Link(ctx context.Context, a *app.App, b Board, repo string) (bool, error) {
	return relink(ctx, a, b, repo, true)
}

// Unlink unlinks repo ("<owner>/<name>") from the project as the board's
// profile. It reports false, without calling GitHub, when repo is not
// linked.
func Unlink(ctx context.Context, a *app.App, b Board, repo string) (bool, error) {
	return relink(ctx, a, b, repo, false)
}

func relink(ctx context.Context, a *app.App, b Board, repo string, link bool) (bool, error) {
	repo, err := ParseRepo(repo)
	if err != nil {
		return false, err
	}
	if b.IsLinked(repo) == link {
		return false, nil
	}
	auth, err := gh.Auth(ctx, a.System, b.Profile)
	if err != nil {
		return false, err
	}
	if link {
		err = a.GitHub.LinkRepo(ctx, auth, b.Project.ID, repo)
		if err != nil {
			return false, fmt.Errorf("link %s to %s: %w", repo, b.Ref(), err)
		}
	} else if err = a.GitHub.UnlinkRepo(ctx, auth, b.Project.ID, repo); err != nil {
		return false, fmt.Errorf("unlink %s from %s: %w", repo, b.Ref(), err)
	}
	return true, nil
}

// WithLinked returns b with repo linked or unlinked, for showing a change
// before a refresh lists it.
func (b Board) WithLinked(repo string, linked bool) Board {
	b.Linked = slices.DeleteFunc(slices.Clone(b.Linked), func(r string) bool { return strings.EqualFold(r, repo) })
	if linked {
		b.Linked = append(b.Linked, repo)
		sortRepos(b.Linked)
	}
	return b
}

// Repositories lists the repositories of the project's owner, as the
// board's profile: the ones that can be linked to it.
func Repositories(ctx context.Context, a *app.App, b Board) ([]string, error) {
	auth, err := gh.Auth(ctx, a.System, b.Profile)
	if err != nil {
		return nil, err
	}
	repos, err := a.GitHub.Repositories(ctx, auth, b.Project.Owner)
	if err != nil {
		return nil, fmt.Errorf("list %s repositories (profile %s): %w", b.Project.Owner, b.Profile.Name, err)
	}
	return repos, nil
}
