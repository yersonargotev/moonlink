package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/issue"
)

// Conversation is what the detail Pane shows for an item: its
// description, then its entries in the order they were written, each as
// GitHub renders it, and the pull requests related to it.
type Conversation struct {
	Ref         string    `json:"ref"` // "<owner>/<repo>#<number>"
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Description Message   `json:"description"`
	Entries     []Message `json:"entries"`
	// PullRequests are the pull requests that close the issue, as the
	// project's snapshot knows them.
	PullRequests []RelatedPull `json:"pullRequests"`
}

// Message is the description or an entry of a conversation.
type Message struct {
	ID          string `json:"id"`
	Author      string `json:"author"`      // login; "ghost" for a deleted account
	Association string `json:"association"` // as shown to people ("member"), "" for none
	CreatedAt   string `json:"createdAt"`   // RFC 3339, "" when unknown
	Edited      bool   `json:"edited"`
	// BodyHTML is the body as GitHub renders it, unsanitized: the
	// frontend sanitizes it before showing it.
	BodyHTML string `json:"bodyHTML"`
	URL      string `json:"url"`
	// Hidden is set on a message GitHub hid (minimized); HiddenLabel then
	// names it, "hidden: <reason>" or "hidden", and is "" otherwise.
	Hidden      bool   `json:"hidden"`
	HiddenLabel string `json:"hiddenLabel"`
	Reactions   string `json:"reactions"` // "👍 3  🎉 1", or "" without any
	// Review is a review's verdict as shown to people ("approved",
	// "changes requested", "commented", "dismissed"), "" on anything but a
	// review; ReviewThreads are the review threads it opened, in order,
	// and empty on anything but a review.
	Review        string         `json:"review"`
	ReviewThreads []ReviewThread `json:"reviewThreads"`
}

// ReviewThread is a review thread: the comments anchored to one place in a
// pull request's diff, under the end of its diff hunk.
type ReviewThread struct {
	ID       string `json:"id"`
	Anchor   string `json:"anchor"` // "path:line", "path:start-end", or "path"
	Resolved bool   `json:"resolved"`
	Outdated bool   `json:"outdated"`
	// Folded is whether it starts folded: resolved and outdated ones do,
	// as in the TUI.
	Folded bool `json:"folded"`
	// Diff is the diff hunk's header, then its last lines up to the
	// commented line, as the TUI shows it.
	Diff     []string  `json:"diff"`
	Comments []Message `json:"comments"` // the first opened it; the rest are its replies
}

// diffContext is how many of a diff hunk's last lines a review thread
// shows under the hunk's header, as in the TUI (internal/tui/conversation.go).
const diffContext = 4

// RelatedPull is a pull request related to an issue.
type RelatedPull struct {
	Ref   string `json:"ref"`
	Title string `json:"title"` // "" when the snapshot does not hold it
	URL   string `json:"url"`
	State string `json:"state"` // "open", "draft", "merged", "closed", or "" when unknown
}

// Conversation reads the conversation of item ref ("<owner>/<repo>#<number>")
// of source from GitHub, as the Acting profile: the profile that owns its
// repository, else the profile source's list read it as. The related pull
// requests come from the last refreshed snapshot.
func (s *Service) Conversation(ctx context.Context, source Source, ref string) (Conversation, error) {
	repo, number, err := app.ParseItemRef(ref)
	if err != nil {
		return Conversation{}, err
	}
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return Conversation{}, err
	}
	var found *row
	if v, err := s.view(source); err == nil {
		if r, err := v.find(ref); err == nil {
			found = &r
		}
	}
	fallbackProfile := ""
	if found != nil {
		fallbackProfile = found.acting.Profile.Name
	}
	c, err := issue.Conversation(ctx, s.app, cfg, repo, number, fallbackProfile)
	if err != nil {
		return Conversation{}, err
	}
	out := Conversation{Ref: ref, Title: c.Title, URL: c.URL, Description: message(c.Description),
		Entries: []Message{}, PullRequests: []RelatedPull{}}
	for _, e := range c.Entries {
		m := message(e.Message)
		if e.Review != nil {
			m.Review = e.Review.State.Label()
			for _, t := range e.Review.ReviewThreads {
				m.ReviewThreads = append(m.ReviewThreads, reviewThread(t))
			}
		}
		out.Entries = append(out.Entries, m)
	}
	if found != nil {
		for _, p := range found.item.PullRequests {
			out.PullRequests = append(out.PullRequests, relatedPull(found.board, p))
		}
	}
	return out, nil
}

func message(m app.Message) Message {
	out := Message{ID: m.ID, Author: m.Author, Association: m.Association.Label(), Edited: m.Edited,
		BodyHTML: m.BodyHTML, URL: m.URL, Hidden: m.Hidden, Reactions: m.ReactionSummary(), ReviewThreads: []ReviewThread{}}
	if !m.CreatedAt.IsZero() {
		out.CreatedAt = m.CreatedAt.UTC().Format(time.RFC3339)
	}
	if m.Hidden {
		out.HiddenLabel = m.HiddenLabel()
	}
	return out
}

func reviewThread(t app.ReviewThread) ReviewThread {
	out := ReviewThread{ID: t.ID, Anchor: t.Anchor(), Resolved: t.Resolved, Outdated: t.Outdated, Folded: t.FoldedByDefault(),
		Diff: []string{}, Comments: []Message{}}
	if hunk := strings.TrimRight(t.DiffHunk, "\n"); hunk != "" {
		lines := strings.Split(hunk, "\n")
		if len(lines) > diffContext+1 {
			lines = append(lines[:1:1], lines[len(lines)-diffContext:]...)
		}
		out.Diff = lines
	}
	for _, c := range t.Comments {
		out.Comments = append(out.Comments, message(c))
	}
	return out
}

// relatedPull is p with its title and state when b holds it.
func relatedPull(b board.Board, p app.PullRef) RelatedPull {
	out := RelatedPull{Ref: p.Key(), URL: p.URL}
	if it, ok := b.Find(p.Key()); ok {
		out.Title, out.State = it.Title, it.StateLabel()
	}
	return out
}
