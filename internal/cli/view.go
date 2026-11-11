package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/display"
	"github.com/moonlink-cli/moonlink/internal/issue"
	"github.com/moonlink-cli/moonlink/internal/markdown"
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
			c, err := issue.Conversation(cmd.Context(), a, cfg, repo, number)
			if err != nil {
				return err
			}
			key := app.IssueRef{Repo: repo, Number: number}.Key()
			if c.Kind != kind {
				return fmt.Errorf("%s is %s, not %s", key, kindNoun(c.Kind), kindNoun(kind))
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, toViewed(key, c))
			}
			if width, ok := terminalWidth(out); ok {
				return printRendered(out, key, c, min(width, maxRenderWidth))
			}
			return printPlain(out, key, c)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the conversation as JSON")
	return cmd
}

// kindNoun names an item of kind k with its article: "an issue" or "a
// pull request".
func kindNoun(k app.ItemKind) string {
	if k == app.KindPullRequest {
		return "a pull request"
	}
	return "an issue"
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

// allEntries are the description, as an entry, then the entries in order.
func allEntries(c app.Conversation) []app.Entry {
	return append([]app.Entry{{Message: c.Description}}, c.Entries...)
}

// threadHeader is a review thread's header: its anchor, then "resolved"
// and "outdated" when it is.
func threadHeader(t app.ReviewThread) string {
	parts := []string{display.Clean(t.Anchor())}
	if t.Resolved {
		parts = append(parts, "resolved")
	}
	if t.Outdated {
		parts = append(parts, "outdated")
	}
	return strings.Join(parts, " · ")
}

// reactionIndent lines a rendered message's reactions up with its
// rendered body (glamour's margin).
const reactionIndent = "  "

// threadIndent is how far a review thread is indented under its review.
const threadIndent = "  "

// indent indents each non-empty line of s by threadIndent.
func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = threadIndent + l
		}
	}
	return strings.Join(lines, "\n")
}

// threads are the review threads under e: those it opened, if a review.
func threads(e app.Entry) []app.ReviewThread {
	if e.Review == nil {
		return nil
	}
	return e.Review.Threads
}

// plainBody is a message body as written, cleaned, without trailing
// newlines.
func plainBody(body string) string { return strings.TrimRight(display.CleanBlock(body), "\n") }

// printPlain prints the conversation as written: the item's key and title,
// its URL, then each entry's header over its raw Markdown (if any) and its
// reactions (if any), and under a review each thread it opened, in full,
// indented: its header, diff hunk, and each comment's header over its
// Markdown and reactions. Hidden messages print in full.
func printPlain(w io.Writer, key string, c app.Conversation) error {
	fmt.Fprintf(w, "%s %s\n%s\n", key, display.Clean(c.Title), c.URL)
	for i, e := range allEntries(c) {
		fmt.Fprintf(w, "\n%s\n", strings.Join(headerParts(e), " · "))
		body := plainBody(e.Body)
		if body == "" && i == 0 {
			body = "No description provided."
		}
		if body != "" {
			fmt.Fprintln(w, body)
		}
		if r := e.ReactionSummary(); r != "" {
			fmt.Fprintln(w, r)
		}
		for _, t := range threads(e) {
			fmt.Fprintf(w, "\n%s\n", indent(threadHeader(t)))
			if hunk := plainBody(t.DiffHunk); hunk != "" {
				fmt.Fprintln(w, indent(hunk))
			}
			for _, m := range t.Comments {
				fmt.Fprintf(w, "\n%s\n", indent(strings.Join(headerParts(app.Entry{Message: m}), " · ")))
				if body := plainBody(m.Body); body != "" {
					fmt.Fprintln(w, indent(body))
				}
				if r := m.ReactionSummary(); r != "" {
					fmt.Fprintln(w, indent(r))
				}
			}
		}
	}
	return nil
}

var (
	viewTitle  = lipgloss.NewStyle().Bold(true)
	viewHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#89b4fa")) // Catppuccin Mocha Blue
	viewMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6adc8"))            // Catppuccin Mocha Subtext0
	viewThread = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#cba6f7")) // Catppuccin Mocha Mauve

	// viewDiff colors a diff hunk's lines by their first byte: added,
	// deleted, and the hunk header; context lines are viewMuted.
	viewDiff = map[byte]lipgloss.Style{
		'+': lipgloss.NewStyle().Foreground(lipgloss.Color("#a6e3a1")), // Catppuccin Mocha Green
		'-': lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8")), // Catppuccin Mocha Red
		'@': lipgloss.NewStyle().Foreground(lipgloss.Color("#89dceb")), // Catppuccin Mocha Sky
	}

	// viewVerdicts color the verdicts; others are neutral (viewMuted).
	viewVerdicts = map[app.ReviewState]lipgloss.Style{
		app.ReviewApproved:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#a6e3a1")), // Catppuccin Mocha Green
		app.ReviewChangesRequested: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#f38ba8")), // Catppuccin Mocha Red
	}
)

// renderedHeader is the header line in color: a review's verdict in its
// own, the rest as viewHeader.
func renderedHeader(e app.Entry) string {
	parts := headerParts(e)
	if e.Review == nil {
		return viewHeader.Render(strings.Join(parts, " · "))
	}
	verdict, ok := viewVerdicts[e.Review.State]
	if !ok {
		verdict = viewMuted
	}
	return viewHeader.Render(parts[0]+" · ") + verdict.Render(parts[1]) + viewHeader.Render(" · "+strings.Join(parts[2:], " · "))
}

// renderedDiff is a diff hunk with its lines colored.
func renderedDiff(hunk string) string {
	lines := strings.Split(plainBody(hunk), "\n")
	for i, l := range lines {
		style := viewMuted
		if l != "" {
			if s, ok := viewDiff[l[0]]; ok {
				style = s
			}
		}
		lines[i] = style.Render(l)
	}
	return strings.Join(lines, "\n")
}

// printRendered prints the conversation for a terminal width cells wide,
// each body rendered as Markdown over its reactions (muted), and under a
// review each thread it opened in full, indented, its diff hunk colored.
// Hidden messages print in full.
func printRendered(w io.Writer, key string, c app.Conversation, width int) error {
	var b strings.Builder
	body := func(m app.Message, width int) (string, error) {
		r, err := markdown.Render(m.Body, width)
		if err != nil {
			return "", fmt.Errorf("render %s's message: %w", m.Author, err)
		}
		return r, nil
	}
	b.WriteString(viewTitle.Render(key+" "+display.Clean(c.Title)) + "\n" + viewMuted.Render(c.URL) + "\n")
	for i, e := range allEntries(c) {
		b.WriteString("\n" + renderedHeader(e) + "\n")
		switch {
		case strings.TrimSpace(e.Body) != "":
			r, err := body(e.Message, width)
			if err != nil {
				return err
			}
			b.WriteString(r + "\n")
		case i == 0:
			b.WriteString(viewMuted.Render("  No description provided.") + "\n")
		}
		if r := e.ReactionSummary(); r != "" {
			b.WriteString(reactionIndent + viewMuted.Render(r) + "\n")
		}
		for _, t := range threads(e) {
			b.WriteString("\n" + threadIndent + viewThread.Render(threadHeader(t)) + "\n")
			if strings.TrimSpace(t.DiffHunk) != "" {
				b.WriteString(indent(renderedDiff(t.DiffHunk)) + "\n")
			}
			for _, m := range t.Comments {
				b.WriteString("\n" + threadIndent + renderedHeader(app.Entry{Message: m}) + "\n")
				if strings.TrimSpace(m.Body) != "" {
					r, err := body(m, width-len(threadIndent))
					if err != nil {
						return err
					}
					b.WriteString(indent(r) + "\n")
				}
				if r := m.ReactionSummary(); r != "" {
					b.WriteString(threadIndent + reactionIndent + viewMuted.Render(r) + "\n")
				}
			}
		}
	}
	_, err := lipgloss.Fprint(w, b.String())
	return err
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

	Threads []viewedThread `json:"threads,omitempty"` // reviews only: the review threads it opened
}

// viewedReaction is how many people gave a message one reaction; content
// is GitHub's ReactionContent, e.g. THUMBS_UP or HEART.
type viewedReaction struct {
	Content string `json:"content"`
	Count   int    `json:"count"`
}

// viewedThread is a review thread in `pr view --json`. Line is 0 (absent)
// on a comment on a whole file, and StartLine unless it spans lines; an
// outdated thread's lines are where the code was. Comments[0] opened it.
type viewedThread struct {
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

func toViewedThread(t app.ReviewThread) viewedThread {
	v := viewedThread{ID: t.ID, Path: t.Path, Line: t.Line, StartLine: t.StartLine, DiffSide: t.Side,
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
	v := viewedConversation{Key: key, Kind: string(c.Kind), Title: c.Title, URL: c.URL,
		Description: toViewedMessage("", c.Description), Entries: []viewedMessage{}}
	for _, e := range c.Entries {
		if e.Review == nil {
			v.Entries = append(v.Entries, toViewedMessage("comment", e.Message))
			continue
		}
		r := toViewedMessage("review", e.Message)
		r.State = string(e.Review.State)
		for _, t := range e.Review.Threads {
			r.Threads = append(r.Threads, toViewedThread(t))
		}
		v.Entries = append(v.Entries, r)
	}
	return v
}
