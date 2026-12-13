package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/display"
	"github.com/yersonargotev/moonlink/internal/issue"
	"github.com/yersonargotev/moonlink/internal/markdown"
	"github.com/yersonargotev/moonlink/internal/theme"
)

// maxRenderWidth caps the rendered Markdown's width on wide terminals, as
// gh does, so lines stay readable.
const maxRenderWidth = 120

// newViewCmd is `<kind> view <owner>/<repo>#<n> [--json]`: the item's
// conversation, rendered Markdown on a terminal and plain text otherwise.
// An item of another kind is an error, as in gh.
func newViewCmd(a *app.App, kind app.ItemKind, short string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "view <owner>/<repo>#<number>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, number, err := app.ParseItemRef(args[0])
			if err != nil {
				return err
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			c, err := issue.Conversation(cmd.Context(), a, cfg, repo, number, "")
			if err != nil {
				return err
			}
			key := app.IssueRef{Repo: repo, Number: number}.Key()
			if err := checkKind(key, c.Kind, kind, "view"); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, toViewed(key, c))
			}
			if width, ok := terminalWidth(out); ok {
				return printConversation(out, key, c, renderedFormat, min(width, maxRenderWidth))
			}
			return printConversation(out, key, c, plainFormat, 0)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the conversation as JSON")
	return cmd
}

// terminalWidth is the width of the terminal w writes to, if it is one.
func terminalWidth(w io.Writer) (int, bool) {
	f, ok := w.(interface{ Fd() uintptr })
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return 0, false
	}
	width, _, err := term.GetSize(int(f.Fd()))
	if err != nil || width <= 0 {
		return 80, true
	}
	return width, true
}

// headerParts are an entry's header fields: the author, a review's verdict
// (second), the association (unless none), when, "edited" when it was, and
// "hidden: <reason>" when GitHub hid it.
func headerParts(e app.Entry) []string {
	parts := []string{display.Clean(e.Author)}
	if e.Review != nil {
		parts = append(parts, e.Review.State.Label())
	}
	if a := e.Association.Label(); a != "" {
		parts = append(parts, a)
	}
	parts = append(parts, e.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"))
	if e.Edited {
		parts = append(parts, "edited")
	}
	if e.Hidden {
		parts = append(parts, e.HiddenLabel())
	}
	return parts
}

// reviewThreadHeader is a review thread's header: its anchor, then
// "resolved" and "outdated" when it is.
func reviewThreadHeader(t app.ReviewThread) string {
	parts := []string{display.Clean(t.Anchor())}
	if t.Resolved {
		parts = append(parts, "resolved")
	}
	if t.Outdated {
		parts = append(parts, "outdated")
	}
	return strings.Join(parts, " · ")
}

// indent indents each non-empty line of s by theme.ReviewThreadIndent.
func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = theme.ReviewThreadIndent + l
		}
	}
	return strings.Join(lines, "\n")
}

// plainBody is a message body as written, cleaned, without trailing
// newlines.
func plainBody(body string) string { return strings.TrimRight(display.CleanBlock(body), "\n") }

// conversationFormat is how printConversation writes each part of a
// conversation: plain or rendered.
type conversationFormat struct {
	title              func(key string, c app.Conversation) string
	header             func(app.Entry) string
	body               func(m app.Message, width int) (string, error) // m.Body is not blank
	noDescription      string
	reactions          func(summary string) string
	reviewThreadHeader func(app.ReviewThread) string
	diff               func(hunk string) string // hunk is not blank
}

// printConversation prints the conversation in format f for width cells:
// the item's title and URL, then each entry's header over its body (if
// any; the description says when it has none) and its reactions (if any),
// and under a review each review thread it opened, in full, indented: its
// header, diff hunk, and each comment like an entry. Hidden messages print
// in full.
func printConversation(w io.Writer, key string, c app.Conversation, f conversationFormat, width int) error {
	var b strings.Builder
	b.WriteString(f.title(key, c))
	message := func(e app.Entry, width int, description bool) (string, error) {
		out := "\n" + f.header(e) + "\n"
		switch {
		case strings.TrimSpace(e.Body) != "":
			body, err := f.body(e.Message, width)
			if err != nil {
				return "", err
			}
			out += body + "\n"
		case description:
			out += f.noDescription + "\n"
		}
		if r := e.ReactionSummary(); r != "" {
			out += f.reactions(r) + "\n"
		}
		return out, nil
	}
	for i, e := range c.DescriptionAndEntries() {
		s, err := message(e, width, i == 0)
		if err != nil {
			return err
		}
		b.WriteString(s)
		for _, t := range e.ReviewThreads() {
			b.WriteString("\n" + indent(f.reviewThreadHeader(t)) + "\n")
			if strings.TrimSpace(t.DiffHunk) != "" {
				b.WriteString(indent(f.diff(t.DiffHunk)) + "\n")
			}
			for _, m := range t.Comments {
				s, err := message(app.Entry{Message: m}, width-len(theme.ReviewThreadIndent), false)
				if err != nil {
					return err
				}
				b.WriteString(indent(s))
			}
		}
	}
	_, err := lipgloss.Fprint(w, b.String())
	return err
}

// plainFormat prints the conversation as written: raw Markdown and diff
// hunks.
var plainFormat = conversationFormat{
	title: func(key string, c app.Conversation) string {
		return key + " " + display.Clean(c.Title) + "\n" + c.URL + "\n" + labelsLine(c) + checksLines(c)
	},
	header:             func(e app.Entry) string { return strings.Join(headerParts(e), " · ") },
	body:               func(m app.Message, _ int) (string, error) { return plainBody(m.Body), nil },
	noDescription:      "No description provided.",
	reactions:          func(r string) string { return r },
	reviewThreadHeader: reviewThreadHeader,
	diff:               plainBody,
}

// labelsLine is the header line naming c's Labels, "" when it has none.
func labelsLine(c app.Conversation) string {
	if len(c.Labels) == 0 {
		return ""
	}
	names := make([]string, len(c.Labels))
	for i, l := range c.Labels {
		names[i] = display.Clean(l.Name)
	}
	return "Labels: " + strings.Join(names, ", ") + "\n"
}

// checksLines are the header lines of an open pull request's Checks ("—"
// when it has none) and Conflict ("yes" or "no"); "" for anything else.
func checksLines(c app.Conversation) string {
	if c.Kind != app.KindPullRequest || c.State != app.StateOpen {
		return ""
	}
	checks, conflict := string(c.Checks), "no"
	if checks == "" {
		checks = "—"
	}
	if c.Conflict {
		conflict = "yes"
	}
	return "Checks: " + checks + "\nConflict: " + conflict + "\n"
}

// reactionIndent lines a rendered message's reactions up with its
// rendered body (glamour's margin).
const reactionIndent = "  "

// renderedFormat prints the conversation for a terminal: each body
// rendered as Markdown, reactions muted, and diff hunks colored.
var renderedFormat = conversationFormat{
	title: func(key string, c app.Conversation) string {
		header := lipgloss.NewStyle().Bold(true).Render(key+" "+display.Clean(c.Title)) + "\n" + theme.Muted.Render(c.URL) + "\n"
		if l := labelsLine(c); l != "" {
			header += theme.Muted.Render(strings.TrimSuffix(l, "\n")) + "\n"
		}
		if l := checksLines(c); l != "" {
			header += theme.Muted.Render(strings.TrimSuffix(l, "\n")) + "\n"
		}
		return header
	},
	header: renderedHeader,
	body: func(m app.Message, width int) (string, error) {
		r, err := markdown.Render(display.CleanBlock(m.Body), width)
		if err != nil {
			return "", fmt.Errorf("render %s's message: %w", m.Author, err)
		}
		return r, nil
	},
	noDescription:      theme.Muted.Render("  No description provided."),
	reactions:          func(r string) string { return reactionIndent + theme.Muted.Render(r) },
	reviewThreadHeader: func(t app.ReviewThread) string { return theme.ReviewThread.Render(reviewThreadHeader(t)) },
	diff:               renderedDiff,
}

// renderedHeader is the header line in color: a review's verdict in its
// own, the rest as theme.Author.
func renderedHeader(e app.Entry) string {
	parts := headerParts(e)
	if e.Review == nil {
		return theme.Author.Render(strings.Join(parts, " · "))
	}
	return theme.Author.Render(parts[0]+" · ") + theme.Verdict(e.Review.State).Render(parts[1]) +
		theme.Author.Render(" · "+strings.Join(parts[2:], " · "))
}

// renderedDiff is a diff hunk with its lines colored.
func renderedDiff(hunk string) string {
	lines := strings.Split(plainBody(hunk), "\n")
	for i, l := range lines {
		lines[i] = theme.DiffLine(l).Render(l)
	}
	return strings.Join(lines, "\n")
}

// viewedConversation is the stable `<kind> view --json` schema. Entries
// are in the order they were written; each has a kind ("comment" or
// "review"), and a review its state (GitHub's PullRequestReviewState)
// and the review threads it opened, each whole.
type viewedConversation struct {
	Key         string          `json:"key"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	URL         string          `json:"url"`
	Labels      []string        `json:"labels"`   // Label names, in GitHub's order
	Checks      string          `json:"checks"`   // open pull requests: passing, failing, pending, or "" (none)
	Conflict    bool            `json:"conflict"` // open pull requests: GitHub reports a Conflict
	Description viewedMessage   `json:"description"`
	Entries     []viewedMessage `json:"entries"`
}

type viewedMessage struct {
	Kind        string    `json:"kind,omitempty"`  // entries only
	State       string    `json:"state,omitempty"` // reviews only: APPROVED, CHANGES_REQUESTED, COMMENTED, or DISMISSED
	ID          string    `json:"id"`
	Author      string    `json:"author"`
	Association string    `json:"association"` // GitHub's CommentAuthorAssociation, e.g. MEMBER or NONE
	CreatedAt   time.Time `json:"createdAt"`
	Edited      bool      `json:"edited"`
	Body        string    `json:"body"` // Markdown as written
	URL         string    `json:"url"`

	Hidden       bool             `json:"hidden"`                 // GitHub hid (minimized) it
	HiddenReason string           `json:"hiddenReason,omitempty"` // as GitHub reports it, lowercase: off-topic, spam, outdated, ...
	Reactions    []viewedReaction `json:"reactions"`              // those given at least once

	ReviewThreads []viewedReviewThread `json:"reviewThreads,omitempty"` // reviews only: the review threads it opened
}

// viewedReaction is how many people gave a message one reaction; content
// is GitHub's ReactionContent, e.g. THUMBS_UP or HEART.
type viewedReaction struct {
	Content string `json:"content"`
	Count   int    `json:"count"`
}

// viewedReviewThread is a review thread in `pr view --json`. Line is 0
// (absent) on a comment on a whole file, and StartLine unless it spans
// lines; an outdated one's lines are where the code was. Comments[0]
// opened it.
type viewedReviewThread struct {
	ID        string          `json:"id"`
	Path      string          `json:"path"`
	Line      int             `json:"line,omitempty"`
	StartLine int             `json:"startLine,omitempty"`
	DiffSide  string          `json:"diffSide"` // LEFT or RIGHT
	Resolved  bool            `json:"resolved"`
	Outdated  bool            `json:"outdated"`
	DiffHunk  string          `json:"diffHunk"`
	Comments  []viewedMessage `json:"comments"`
}

func toViewedReviewThread(t app.ReviewThread) viewedReviewThread {
	v := viewedReviewThread{ID: t.ID, Path: t.Path, Line: t.Line, StartLine: t.StartLine, DiffSide: t.Side,
		Resolved: t.Resolved, Outdated: t.Outdated, DiffHunk: t.DiffHunk, Comments: []viewedMessage{}}
	for _, m := range t.Comments {
		v.Comments = append(v.Comments, toViewedMessage("", m))
	}
	return v
}

func toViewedMessage(kind string, m app.Message) viewedMessage {
	v := viewedMessage{Kind: kind, ID: m.ID, Author: m.Author, Association: string(m.Association),
		CreatedAt: m.CreatedAt.UTC(), Edited: m.Edited, Body: m.Body, URL: m.URL,
		Hidden: m.Hidden, HiddenReason: m.HiddenReason, Reactions: []viewedReaction{}}
	for _, r := range m.Reactions {
		v.Reactions = append(v.Reactions, viewedReaction{Content: string(r.Content), Count: r.Count})
	}
	return v
}

func toViewed(key string, c app.Conversation) viewedConversation {
	labels := []string{}
	for _, l := range c.Labels {
		labels = append(labels, l.Name)
	}
	v := viewedConversation{Key: key, Kind: string(c.Kind), Title: c.Title, URL: c.URL, Labels: labels,
		Checks: string(c.Checks), Conflict: c.Conflict,
		Description: toViewedMessage("", c.Description), Entries: []viewedMessage{}}
	for _, e := range c.Entries {
		if e.Review == nil {
			v.Entries = append(v.Entries, toViewedMessage("comment", e.Message))
			continue
		}
		r := toViewedMessage("review", e.Message)
		r.State = string(e.Review.State)
		for _, t := range e.Review.ReviewThreads {
			r.ReviewThreads = append(r.ReviewThreads, toViewedReviewThread(t))
		}
		v.Entries = append(v.Entries, r)
	}
	return v
}
