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
func newViewCmd(a *app.App, noun string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "view <owner>/<repo>#<number>",
		Short: "Print the conversation of " + noun + ": its description, then its comments in the order they were written",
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

// header is a message's header line: author, association (unless none),
// when, and "edited" when it was.
func header(m app.Message) string {
	parts := []string{display.Clean(m.Author)}
	if a := m.Association.Label(); a != "" {
		parts = append(parts, a)
	}
	parts = append(parts, m.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"))
	if m.Edited {
		parts = append(parts, "edited")
	}
	return strings.Join(parts, " · ")
}

// messages are the description and the entries' messages, in order.
func messages(c app.Conversation) []app.Message {
	out := []app.Message{c.Description}
	for _, e := range c.Entries {
		out = append(out, e.Message)
	}
	return out
}

// printPlain prints the conversation as written: the item's key and title,
// its URL, then each message's header over its raw Markdown.
func printPlain(w io.Writer, key string, c app.Conversation) error {
	fmt.Fprintf(w, "%s %s\n%s\n", key, display.Clean(c.Title), c.URL)
	for _, m := range messages(c) {
		body := strings.TrimRight(display.CleanBlock(m.Body), "\n")
		if body == "" {
			body = "No description provided."
		}
		fmt.Fprintf(w, "\n%s\n%s\n", header(m), body)
	}
	return nil
}

var (
	viewTitle  = lipgloss.NewStyle().Bold(true)
	viewHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#89b4fa")) // Catppuccin Mocha Blue
	viewMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6adc8"))            // Catppuccin Mocha Subtext0
)

// printRendered prints the conversation for a terminal width cells wide,
// each body rendered as Markdown.
func printRendered(w io.Writer, key string, c app.Conversation, width int) error {
	var b strings.Builder
	b.WriteString(viewTitle.Render(key+" "+display.Clean(c.Title)) + "\n" + viewMuted.Render(c.URL) + "\n")
	for _, m := range messages(c) {
		body := viewMuted.Render("  No description provided.")
		if strings.TrimSpace(m.Body) != "" {
			r, err := markdown.Render(m.Body, width)
			if err != nil {
				return fmt.Errorf("render %s's message: %w", m.Author, err)
			}
			body = r
		}
		b.WriteString("\n" + viewHeader.Render(header(m)) + "\n" + body + "\n")
	}
	_, err := lipgloss.Fprint(w, b.String())
	return err
}

// viewedConversation is the stable `<kind> view --json` schema. Entries
// are in the order they were written; each has a kind ("comment").
type viewedConversation struct {
	Key         string          `json:"key"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	URL         string          `json:"url"`
	Description viewedMessage   `json:"description"`
	Entries     []viewedMessage `json:"entries"`
}

type viewedMessage struct {
	Kind        string    `json:"kind,omitempty"` // entries only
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
		v.Entries = append(v.Entries, toViewedMessage("comment", e.Message))
	}
	return v
}
