package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/issue"
	"github.com/yersonargotev/moonlink/internal/today"
)

// The writes: each is made as the profile that owns the item's
// organization and shows through the replay (see board.Replay), so a list
// read meanwhile, or a refresh that started before GitHub reflected it,
// still shows it. Each returns the outcome to report, as the TUI's status
// line says it; a failed write returns an error and leaves nothing behind.

// SetStatus sets the project Status of item ref of pinned project project
// to the option called status. The list shows it while GitHub is asked;
// if GitHub refuses, it reverts.
func (s *Service) SetStatus(ctx context.Context, project, ref, status string) (string, error) {
	b, err := s.board(project)
	if err != nil {
		return "", err
	}
	it, err := b.Item(ref)
	if err != nil {
		return "", err
	}
	opt, err := b.StatusOption(status)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(opt.Name, it.Status) {
		return it.Key() + " is already " + opt.Name, nil
	}
	settle := s.edit(project, func(b board.Board) board.Board { return b.WithStatus(it.ID, opt) })
	err = board.SetStatus(ctx, s.app, b, it, opt)
	settle(err == nil)
	if err != nil {
		return "", hinted(fmt.Errorf("could not set %s to %s: %w", it.Key(), opt.Name, err), b.Profile)
	}
	return "Set " + it.Key() + " to " + opt.Name, nil
}

// statuses are the names of b's Status options, in order; empty when it
// has no Status field.
func statuses(b board.Board) []string {
	out := []string{}
	for _, o := range b.Status.Options {
		out = append(out, o.Name)
	}
	return out
}

// statusGroups maps each of b's Status options to the Today group it maps
// to, which picks its color, leaving out the ones that map to none.
func statusGroups(cfg config.Config, b board.Board) map[string]string {
	out := map[string]string{}
	for _, o := range b.Status.Options {
		if g := today.GroupOf(cfg, b.Ref(), o.Name); g != "" {
			out[o.Name] = string(g)
		}
	}
	return out
}

// owning is the profile that owns it's repository's owner.
func owning(cfg config.Config, it app.Item) config.Profile {
	owner, _, _ := strings.Cut(it.Repo, "/")
	prof, _ := cfg.ProfileFor(owner)
	return prof
}

// contentWrite makes write, which does what to item or related pull
// request ref of pinned project project as its owning profile, and shows
// the fields its returned set changes through the replay (none when set is
// nil: nothing changed). A failure is "could not <what> <ref>: <error>".
func (s *Service) contentWrite(ctx context.Context, project, ref, what string,
	write func(config.Config, app.Item) (set func(*app.Item), outcome string, err error)) (string, error) {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return "", err
	}
	b, err := s.board(project)
	if err != nil {
		return "", err
	}
	it, err := b.Content(ref)
	if err != nil {
		return "", err
	}
	set, outcome, err := write(cfg, it)
	if err != nil {
		return "", hinted(fmt.Errorf("could not %s %s: %w", what, it.Key(), err), owning(cfg, it))
	}
	if set != nil {
		s.edit(project, func(b board.Board) board.Board { return b.WithContent(it.ContentID, set) })(true)
	}
	return outcome, nil
}

// Assign assigns the owning profile's user to item ref of pinned project
// project. Someone already assigned is left alone.
func (s *Service) Assign(ctx context.Context, project, ref string) (string, error) {
	return s.contentWrite(ctx, project, ref, "assign", func(cfg config.Config, it app.Item) (func(*app.Item), string, error) {
		res, err := issue.Assign(ctx, s.app, cfg, it, "", "")
		if err != nil {
			return nil, "", err
		}
		if !res.Changed {
			return nil, fmt.Sprintf("%s is already assigned to %s", it.Key(), res.User), nil
		}
		assignees := res.Item.Assignees
		return func(it *app.Item) { it.Assignees = assignees }, fmt.Sprintf("Assigned %s to %s", res.User, it.Key()), nil
	})
}

// Comment posts body on item ref of pinned project project as the owning
// profile's user. A blank body is refused.
func (s *Service) Comment(ctx context.Context, project, ref, body string) (string, error) {
	return s.contentWrite(ctx, project, ref, "comment on", func(cfg config.Config, it app.Item) (func(*app.Item), string, error) {
		updated, c, err := issue.Comment(ctx, s.app, cfg, it, body, "")
		if err != nil {
			return nil, "", err
		}
		comments := updated.Comments
		return func(it *app.Item) { it.Comments = comments }, fmt.Sprintf("Commented on %s: %s", it.Key(), c.URL), nil
	})
}

// NewIssue is what the new issue form submits: a repository the project
// can create in (IssueList.Repositories), a title, an optional body, and an
// optional Status option name.
type NewIssue struct {
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Status string `json:"status"`
}

// Created is a created issue.
type Created struct {
	Ref string `json:"ref"`
	URL string `json:"url"`
	// Mine is whether the scope "mine" selects it; when not, the list
	// switches to the whole project to show it.
	Mine    bool   `json:"mine"`
	Message string `json:"message"` // the outcome to report
	// Problem is set when the issue was created but not fully set up (not
	// added to the project, or without its Status), saying what failed.
	Problem string `json:"problem"`
}

// CreateIssue opens an issue in pinned project project as the profile
// that owns it, assigned to the profile user, adds it to the project with
// its Status, and lists it at once. Invalid input is an error and creates
// nothing.
func (s *Service) CreateIssue(ctx context.Context, project string, n NewIssue) (Created, error) {
	b, err := s.board(project)
	if err != nil {
		return Created{}, err
	}
	it, err := board.Create(ctx, s.app, b, board.IssueDraft{Repo: n.Repo, Title: n.Title, Body: n.Body, Status: n.Status})
	var partial *board.PartialError
	if err != nil && !errors.As(err, &partial) {
		return Created{}, hinted(err, b.Profile)
	}
	out := Created{Ref: it.Key(), URL: it.URL, Mine: board.Mine(it, b.Profile.User), Message: "Created " + it.Key() + " " + it.URL}
	if err != nil {
		out.Message, out.Problem = err.Error(), err.Error()
	}
	if it.ID != "" { // in the project
		s.edit(project, func(b board.Board) board.Board { return b.WithItem(it) })(true)
	}
	return out, nil
}
