package desktop

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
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
}

// RelatedPull is a pull request related to an issue.
type RelatedPull struct {
	Ref   string `json:"ref"`
	Title string `json:"title"` // "" when the snapshot does not hold it
	URL   string `json:"url"`
	State string `json:"state"` // "open", "draft", "merged", "closed", or "" when unknown
}

// Conversation reads the conversation of item ref ("<owner>/<repo>#<number>")
// of pinned project project from GitHub, as the profile that owns its
// repository, with the related pull requests from the last refreshed
// snapshot.
func (s *Service) Conversation(ctx context.Context, project, ref string) (Conversation, error) {
	repo, number, err := app.ParseItemRef(ref)
	if err != nil {
		return Conversation{}, err
	}
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return Conversation{}, err
	}
	c, err := issue.Conversation(ctx, s.app, cfg, repo, number)
	if err != nil {
		return Conversation{}, err
	}
	out := Conversation{Ref: ref, Title: c.Title, URL: c.URL, Description: message(c.Description),
		Entries: []Message{}, PullRequests: []RelatedPull{}}
	for _, e := range c.Entries {
		out.Entries = append(out.Entries, message(e.Message))
	}
	if b, ok := s.snapshot().Board(project); ok {
		if it, err := b.Item(ref); err == nil {
			for _, p := range it.PullRequests {
				out.PullRequests = append(out.PullRequests, relatedPull(slices.Concat(b.Items, b.Related), p))
			}
		}
	}
	return out, nil
}

func message(m app.Message) Message {
	out := Message{ID: m.ID, Author: m.Author, Association: m.Association.Label(), Edited: m.Edited,
		BodyHTML: m.BodyHTML, URL: m.URL, Hidden: m.Hidden, Reactions: m.ReactionSummary()}
	if !m.CreatedAt.IsZero() {
		out.CreatedAt = m.CreatedAt.UTC().Format(time.RFC3339)
	}
	if m.Hidden {
		out.HiddenLabel = m.HiddenLabel()
	}
	return out
}

// relatedPull is p with its title and state when items holds it.
func relatedPull(items []app.Item, p app.PullRef) RelatedPull {
	out := RelatedPull{Ref: p.Key(), URL: p.URL}
	for _, it := range items {
		if it.Number == p.Number && strings.EqualFold(it.Repo, p.Repo) {
			out.Title, out.State = it.Title, it.StateLabel()
			break
		}
	}
	return out
}
