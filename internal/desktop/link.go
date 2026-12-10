package desktop

import (
	"context"
	"fmt"

	"github.com/yersonargotev/moonlink/internal/board"
)

// LinkRepo is a repository the link picker lists for a pinned project: one
// of its owner's, linked to the project or not.
type LinkRepo struct {
	Repo   string `json:"repo"` // "<owner>/<name>"
	Linked bool   `json:"linked"`
}

// Repositories is what the link picker of pinned project project lists,
// as in the TUI (L): the repositories linked to it, then the rest of its
// owner's, each group sorted. Links still in flight show as made. It reads
// the owner's repositories from GitHub as the owning profile.
func (s *Service) Repositories(ctx context.Context, project string) ([]LinkRepo, error) {
	b, err := s.board(project)
	if err != nil {
		return nil, err
	}
	repos, err := board.Repositories(ctx, s.app, b)
	if err != nil {
		return nil, hinted(err, b.Profile)
	}
	out := []LinkRepo{}
	for _, r := range b.Linked {
		out = append(out, LinkRepo{Repo: r, Linked: true})
	}
	for _, r := range repos {
		if !b.IsLinked(r) {
			out = append(out, LinkRepo{Repo: r})
		}
	}
	return out, nil
}

// Link links repo ("<owner>/<name>") to pinned project project as its
// owning profile, or unlinks it when link is false. The change shows at
// once; if GitHub refuses, it reverts.
func (s *Service) Link(ctx context.Context, project, repo string, link bool) (string, error) {
	b, err := s.board(project)
	if err != nil {
		return "", err
	}
	if repo, err = board.ParseRepo(repo); err != nil {
		return "", err
	}
	relink, verb, prep := board.Link, "link", " to "
	if !link {
		relink, verb, prep = board.Unlink, "unlink", " from "
	}
	settle := s.edit(project, func(b board.Board) board.Board { return b.WithLinked(repo, link) })
	_, err = relink(ctx, s.app, b, repo)
	settle(err == nil)
	if err != nil {
		return "", hinted(fmt.Errorf("could not %s %s%s%s: %w", verb, repo, prep, project, err), b.Profile)
	}
	if link {
		return "Linked " + repo + " to " + project, nil
	}
	return "Unlinked " + repo + " from " + project, nil
}
