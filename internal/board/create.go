package board

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/project"
)

// NewIssue is what Create needs: a repository already in the project
// ("<owner>/<name>", or just the name when unambiguous), a title, an
// optional body, and an optional Status option name.
type NewIssue struct {
	Repo, Title, Body, Status string
}

// Repos lists the repositories of the project's items, sorted. They are the
// repositories an issue can be created in.
func (b Board) Repos() []string {
	var repos []string
	for _, it := range b.Items {
		if !slices.ContainsFunc(repos, func(r string) bool { return strings.EqualFold(r, it.Repo) }) {
			repos = append(repos, it.Repo)
		}
	}
	slices.SortFunc(repos, func(x, y string) int { return cmp.Compare(strings.ToLower(x), strings.ToLower(y)) })
	return repos
}

// PartialError reports an issue that was created but not fully set up: not
// added to the project, or added without its Status.
type PartialError struct {
	Issue app.Item // the created issue; ID is set once it is in the project
	Step  string   // what failed, e.g. "add it to acme/12"
	Err   error
}

func (e *PartialError) Error() string {
	return fmt.Sprintf("created %s (%s) but could not %s: %v", e.Issue.Key(), e.Issue.URL, e.Step, e.Err)
}

func (e *PartialError) Unwrap() error { return e.Err }

// Create opens an issue as the board's profile, assigned to the profile
// user, adds it to the project, and sets its Status when n.Status is given.
// Input is validated before anything is created. After creation, a failure
// is a *PartialError and the created issue is still returned.
func Create(ctx context.Context, a *app.App, b Board, n NewIssue) (app.Item, error) {
	repo, err := b.repo(n.Repo)
	if err != nil {
		return app.Item{}, err
	}
	title := strings.TrimSpace(n.Title)
	if title == "" {
		return app.Item{}, fmt.Errorf("title is empty")
	}
	var option app.StatusOption
	if n.Status != "" {
		if option, err = b.option(n.Status); err != nil {
			return app.Item{}, err
		}
	}
	auth, err := project.Auth(ctx, a, b.Profile)
	if err != nil {
		return app.Item{}, err
	}
	it, err := a.GitHub.CreateIssue(ctx, auth, app.NewIssue{Repo: repo, Title: title, Body: n.Body, Assignees: []string{b.Profile.User}})
	if err != nil {
		return app.Item{}, fmt.Errorf("create issue in %s: %w", repo, err)
	}
	if it.ID, err = a.GitHub.AddToProject(ctx, auth, b.Project.ID, it.ContentID); err != nil {
		return it, &PartialError{Issue: it, Step: "add it to " + b.Ref(), Err: err}
	}
	if option.ID != "" {
		if err := a.GitHub.SetItemStatus(ctx, auth, b.Project.ID, it.ID, b.Status.ID, option.ID); err != nil {
			return it, &PartialError{Issue: it, Step: "set its status to " + option.Name, Err: err}
		}
		it.Status, it.StatusOptionID = option.Name, option.ID
	}
	return it, nil
}

// repo resolves name against Repos: the full "<owner>/<name>" or a unique
// bare name, case-insensitively.
func (b Board) repo(name string) (string, error) {
	repos := b.Repos()
	if len(repos) == 0 {
		return "", fmt.Errorf("%s has no items, so no repository to create an issue in", b.Ref())
	}
	var found []string
	for _, r := range repos {
		_, short, _ := strings.Cut(r, "/")
		if strings.EqualFold(r, name) || strings.EqualFold(short, name) {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%s is not in %s; choose one of %s", name, b.Ref(), strings.Join(repos, ", "))
	}
	return found[0], nil
}

func (b Board) option(name string) (app.StatusOption, error) {
	for _, o := range b.Status.Options {
		if strings.EqualFold(o.Name, strings.TrimSpace(name)) {
			return o, nil
		}
	}
	names := make([]string, 0, len(b.Status.Options))
	for _, o := range b.Status.Options {
		names = append(names, o.Name)
	}
	return app.StatusOption{}, fmt.Errorf("no status %q in %s; choose one of %s", name, b.Ref(), strings.Join(names, ", "))
}
