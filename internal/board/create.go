package board

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
	"github.com/yersonargotev/moonlink/internal/issue"
)

// IssueDraft is what Create needs: a repository already in the project
// ("<owner>/<name>", or just the name when unambiguous), a title, an
// optional body, an optional Status option name, and an optional parent
// issue to create it under.
type IssueDraft struct {
	Repo, Title, Body, Status string
	Parent                    *issue.Parent
}

// Repos lists the project's linked repositories and the repositories of its
// items, sorted. They are the repositories an issue can be created in.
func (b Board) Repos() []string {
	repos := slices.Clone(b.Linked)
	for _, it := range b.Items {
		if !slices.ContainsFunc(repos, func(r string) bool { return strings.EqualFold(r, it.Repo) }) {
			repos = append(repos, it.Repo)
		}
	}
	sortRepos(repos)
	return repos
}

// sortRepos sorts "<owner>/<name>" case-insensitively.
func sortRepos(repos []string) {
	slices.SortFunc(repos, func(x, y string) int { return cmp.Compare(strings.ToLower(x), strings.ToLower(y)) })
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
// user, adds it to the project, sets its Status when n.Status is given, and
// attaches it to n.Parent when given. Input is validated before anything is
// created; n.Parent comes already resolved. After creation, a failure
// is a *PartialError and the created issue is still returned.
func Create(ctx context.Context, a *app.App, b Board, n IssueDraft) (app.Item, error) {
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
		if option, err = b.StatusOption(n.Status); err != nil {
			return app.Item{}, err
		}
	}
	auth, err := gh.Auth(ctx, a.System, b.Profile)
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
		if err := a.GitHub.SetItemStatus(ctx, auth, b.statusChange(it.ID, option)); err != nil {
			return it, &PartialError{Issue: it, Step: "set its status to " + option.Name, Err: err}
		}
		it.Status, it.StatusOptionID = option.Name, option.ID
	}
	if p := n.Parent; p != nil {
		attached, err := p.Attach(ctx, a, it)
		if err != nil {
			return it, &PartialError{Issue: it, Step: "attach it to " + p.Key(), Err: err}
		}
		it = attached
	}
	return it, nil
}

// CreateInRepo opens an issue in repository n.Repo ("<owner>/<name>"),
// outside any project, as the profile that writes to it
// (config.Config.ProfileForRepo), assigned to that profile's user, and
// attaches it to n.Parent when given. Only a project item has a Status,
// so n.Status is refused. Input is validated before anything is created;
// a failed attach is a *PartialError and the created issue is still
// returned. It returns the profile the issue was created as.
func CreateInRepo(ctx context.Context, a *app.App, cfg config.Config, n IssueDraft) (app.Item, config.Profile, error) {
	repo, err := ParseRepo(n.Repo)
	if err != nil {
		return app.Item{}, config.Profile{}, err
	}
	title := strings.TrimSpace(n.Title)
	if title == "" {
		return app.Item{}, config.Profile{}, fmt.Errorf("title is empty")
	}
	if n.Status != "" {
		return app.Item{}, config.Profile{}, fmt.Errorf("an issue outside a project has no Status")
	}
	owner, name, _ := strings.Cut(repo, "/")
	prof, ok := cfg.ProfileForRepo(owner, name)
	if !ok {
		return app.Item{}, config.Profile{}, fmt.Errorf("no profile includes %q; add it to a profile's organizations in %s, or pin %s with --profile <name>", owner, config.Path(a.System), repo)
	}
	auth, err := gh.Auth(ctx, a.System, prof)
	if err != nil {
		return app.Item{}, prof, err
	}
	it, err := a.GitHub.CreateIssue(ctx, auth, app.NewIssue{Repo: repo, Title: title, Body: n.Body, Assignees: []string{prof.User}})
	if err != nil {
		return app.Item{}, prof, fmt.Errorf("create issue in %s (profile %s): %w", repo, prof.Name, err)
	}
	if p := n.Parent; p != nil {
		attached, err := p.Attach(ctx, a, it)
		if err != nil {
			return it, prof, &PartialError{Issue: it, Step: "attach it to " + p.Key(), Err: err}
		}
		it = attached
	}
	return it, prof, nil
}

// repo resolves name against Repos: the full "<owner>/<name>" or a unique
// bare name, case-insensitively.
func (b Board) repo(name string) (string, error) {
	repos := b.Repos()
	if len(repos) == 0 {
		return "", fmt.Errorf("%s has no linked repositories or items, so no repository to create an issue in; link one with `moonlink project link`", b.Ref())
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
