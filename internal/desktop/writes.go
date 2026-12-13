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

// statusField is b's Status field: its options, in order, and the Today
// group each maps to, leaving out the ones that map to none.
func statusField(cfg config.Config, b board.Board) StatusField {
	out := StatusField{Options: []string{}, Groups: map[string]string{}}
	for _, o := range b.Status.Options {
		out.Options = append(out.Options, o.Name)
		if g := today.GroupOf(cfg, b.Ref(), o.Name); g != "" {
			out.Groups[o.Name] = string(g)
		}
	}
	return out
}

// contentWrite makes write, which does what to item or related pull
// request ref of source as the Acting profile (fallbackProfile when no
// profile owns its repository), and shows the fields its returned set
// changes through the replay on every board that has it (none when set is
// nil: nothing changed). A failure is "could not <what> <ref>: <error>".
func (s *Service) contentWrite(ctx context.Context, source Source, ref, what string,
	write func(cfg config.Config, it app.Item, fallbackProfile string) (set func(*app.Item), outcome string, err error)) (string, error) {
	v, err := s.view(source)
	if err != nil {
		return "", err
	}
	r, err := v.find(ref)
	if err != nil {
		return "", err
	}
	set, outcome, err := write(v.cfg, r.item, r.acting.Profile.Name)
	if err != nil {
		return "", hinted(fmt.Errorf("could not %s %s: %w", what, r.item.Key(), err), v.actingProfile(r))
	}
	if set != nil {
		s.editContent(r.item.ContentID, set)
	}
	return outcome, nil
}

// Assign assigns the Acting profile's user to item ref of source. Someone
// already assigned is left alone.
func (s *Service) Assign(ctx context.Context, source Source, ref string) (string, error) {
	return s.contentWrite(ctx, source, ref, "assign", func(cfg config.Config, it app.Item, fallbackProfile string) (func(*app.Item), string, error) {
		res, err := issue.Assign(ctx, s.app, cfg, it, "", fallbackProfile)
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

// Comment posts body on item ref of source as the Acting profile's user.
// A blank body is refused.
func (s *Service) Comment(ctx context.Context, source Source, ref, body string) (string, error) {
	return s.contentWrite(ctx, source, ref, "comment on", func(cfg config.Config, it app.Item, fallbackProfile string) (func(*app.Item), string, error) {
		updated, c, err := issue.Comment(ctx, s.app, cfg, it, body, fallbackProfile)
		if err != nil {
			return nil, "", err
		}
		comments := updated.Comments
		return func(it *app.Item) { it.Comments = comments }, fmt.Sprintf("Commented on %s: %s", it.Key(), c.URL), nil
	})
}

// NewIssue is what the new issue form submits: a repository the source
// can create in (IssueList.Repositories), a title, an optional body, and an
// optional Status option name (a pinned project's only).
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

// CreateIssue opens an issue from source, assigned to the profile user of
// the profile it is created as, and lists it at once. In a pinned project
// it is created as the profile that owns the project, in one of its
// repositories, and added to the project with its Status. In a pinned
// repository it is created there whatever n.Repo says, as the profile
// that reads the repository, outside every project, so a Status is
// refused. My work has nowhere to create one. Invalid input is an error
// and creates nothing.
func (s *Service) CreateIssue(ctx context.Context, source Source, n NewIssue) (Created, error) {
	if source.Kind == SourceMyWork {
		return Created{}, errNoProject
	}
	v, err := s.view(source)
	if err != nil {
		return Created{}, err
	}
	draft := board.IssueDraft{Repo: n.Repo, Title: n.Title, Body: n.Body, Status: n.Status}
	var it app.Item
	prof := v.b.Profile
	if source.Kind == SourceRepo {
		draft.Repo = v.b.Ref()
		it, prof, err = board.CreateInRepo(ctx, s.app, v.cfg, draft)
	} else {
		it, err = board.Create(ctx, s.app, v.b, draft)
	}
	var partial *board.PartialError
	if err != nil && !errors.As(err, &partial) {
		return Created{}, hinted(err, prof)
	}
	out := Created{Ref: it.Key(), URL: it.URL, Mine: board.Mine(it, v.b.Profile.User), Message: "Created " + it.Key() + " " + it.URL}
	if err != nil {
		out.Message, out.Problem = err.Error(), err.Error()
	}
	if it.ID != "" || source.Kind == SourceRepo { // in the project, or in the pinned repository
		s.edit(v.b.Ref(), func(b board.Board) board.Board { return b.WithItem(it) })(true)
	}
	return out, nil
}
