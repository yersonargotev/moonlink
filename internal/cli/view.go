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
func newViewCmd(a *app.App, short string) *cobra.Command {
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
// (second), the association (unless none), when, and "edited" when it was.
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
	return parts
}

// allEntries are the description, as an entry, then the entries in order.
func allEntries(c app.Conversation) []app.Entry {
	return append([]app.Entry{{Message: c.Description}}, c.Entries...)
}

// printPlain prints the conversation as written: the item's key and title,
// its URL, then each entry's header over its raw Markdown (if any).
func printPlain(w io.Writer, key string, c app.Conversation) error {
	fmt.Fprintf(w, "%s %s\n%s\n", key, display.Clean(c.Title), c.URL)
	for i, e := range allEntries(c) {
		fmt.Fprintf(w, "\n%s\n", strings.Join(headerParts(e), " · "))
		body := strings.TrimRight(display.CleanBlock(e.Body), "\n")
		if body == "" && i == 0 {
			body = "No description provided."
		}
		if body != "" {
			fmt.Fprintln(w, body)
		}
	}
	return nil
}

var (
	viewTitle  = lipgloss.NewStyle().Bold(true)
	viewHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#89b4fa")) // Catppuccin Mocha Blue
	viewMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6adc8"))            // Catppuccin Mocha Subtext0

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

// printRendered prints the conversation for a terminal width cells wide,
// each body rendered as Markdown.
func printRendered(w io.Writer, key string, c app.Conversation, width int) error {
	var b strings.Builder
	b.WriteString(viewTitle.Render(key+" "+display.Clean(c.Title)) + "\n" + viewMuted.Render(c.URL) + "\n")
	for i, e := range allEntries(c) {
		b.WriteString("\n" + renderedHeader(e) + "\n")
		switch {
		case strings.TrimSpace(e.Body) != "":
			r, err := markdown.Render(e.Body, width)
			if err != nil {
				return fmt.Errorf("render %s's message: %w", e.Author, err)
			}
			b.WriteString(r + "\n")
		case i == 0:
			b.WriteString(viewMuted.Render("  No description provided.") + "\n")
		}
	}
	_, err := lipgloss.Fprint(w, b.String())
	return err
}

// viewedConversation is the stable `<kind> view --json` schema. Entries
// are in the order they were written; each has a kind ("comment" or
// "review"), and a review its state (GitHub's PullRequestReviewState).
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
}

func toViewedMessage(kind string, m app.Message) viewedMessage {
	return viewedMessage{Kind: kind, ID: m.ID, Author: m.Author, Association: string(m.Association),
		CreatedAt: m.CreatedAt.UTC(), Edited: m.Edited, Body: m.Body, URL: m.URL}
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
		v.Entries = append(v.Entries, r)
	}
	return v
}
