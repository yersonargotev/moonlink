package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/display"
	"github.com/moonlink-cli/moonlink/internal/issue"
	"github.com/moonlink-cli/moonlink/internal/markdown"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// The conversation view: enter on the focused detail pane opens the
// highlighted item's conversation (fetched through internal/issue, on
// demand and never cached) in one pane over the whole width, hiding the
// sidebar and the list. It shows the item's description, then its entries
// (comments and, on a pull request, reviews) in the order they were
// written, each under a header (author, a review's colored verdict,
// association, age, "edited") with its Markdown body rendered by
// internal/markdown at the pane's width. A cursor (›) moves between
// entries with j/k, keeping the entry in view; pgup/pgdn and the wheel
// scroll; r reloads; c opens the comment composer over the conversation,
// which reloads after the comment posts with the cursor on it; o and y
// open and copy the item's link; esc returns to the detail pane, with the
// same item highlighted. While it loads, the
// spinner shows in the status line (and in the pane until there is
// something to show); a failed load is an error there.

// conversation is the open conversation view's state (Model.conv).
type conversation struct {
	open    bool
	row     today.Row // the item, as highlighted when the view opened
	loading bool
	loaded  bool // conv holds a fetched conversation
	conv    app.Conversation
	cursor  int    // entry under the cursor: 0 is the description
	follow  bool   // scroll the cursor's entry into view on the next sync
	posted  string // URL of a comment just posted, for the next load to put the cursor on
	vp      viewport.Model

	// bodies are the entries' rendered bodies, for width and graphemes.
	bodies    [][]string
	width     int
	graphemes bool
	starts    []int // each entry's first content line, then the line count
}

// conversationMsg delivers a loaded conversation, or why it failed, for
// load generation gen.
type conversationMsg struct {
	gen  int
	conv app.Conversation
	err  error
}

// openConversation opens r's conversation and starts loading it.
func (m Model) openConversation(r today.Row) (Model, tea.Cmd) {
	m.conv = conversation{open: true, row: r, vp: viewport.New()}
	return m.loadConversation()
}

// loadConversation (re)loads the open conversation, unless a load runs.
func (m Model) loadConversation() (Model, tea.Cmd) {
	if m.conv.loading {
		return m, nil
	}
	return m.startConversationLoad()
}

// startConversationLoad loads the open conversation, superseding a load
// that runs.
func (m Model) startConversationLoad() (Model, tea.Cmd) {
	m.conv.loading = true
	m.convGen++
	it := m.conv.row.Item
	m.showInFlight("Loading the conversation of " + it.Key())
	a, cfg, gen := m.app, m.cfg, m.convGen
	return m, func() tea.Msg {
		c, err := issue.Conversation(context.Background(), a, cfg, it.Repo, it.Number)
		return conversationMsg{gen: gen, conv: c, err: err}
	}
}

// conversationLoaded takes a finished load of the open conversation; a
// load for a view since closed or reloaded is dropped. A failed reload
// keeps what was shown. A load after a post puts the cursor on the posted
// comment and keeps the post's outcome in the status line.
func (m Model) conversationLoaded(msg conversationMsg) Model {
	if !m.conv.open || msg.gen != m.convGen {
		return m
	}
	m.conv.loading = false
	posted := m.conv.posted
	m.conv.posted = ""
	key := m.conv.row.Item.Key()
	if msg.err != nil {
		m.showError("Could not " + msg.err.Error()) // "read the conversation of <item> (profile <name>): …"
		return m
	}
	m.conv.conv, m.conv.loaded, m.conv.bodies = msg.conv, true, nil
	m.conv.cursor = min(m.conv.cursor, len(msg.conv.Entries))
	if posted != "" {
		for i, e := range msg.conv.Entries {
			if e.URL == posted {
				m.conv.cursor, m.conv.follow = i+1, true
			}
		}
		m.showOutcome(fmt.Sprintf("Commented on %s: %s", key, posted))
		return m
	}
	m.showOutcome(fmt.Sprintf("Loaded the conversation of %s: %s", key, entryCounts(msg.conv)))
	return m
}

// entryCounts counts c's comments and, on a pull request, its reviews:
// "3 comments" or "1 comment, 2 reviews".
func entryCounts(c app.Conversation) string {
	reviews := 0
	for _, e := range c.Entries {
		if e.Review != nil {
			reviews++
		}
	}
	out := plural(len(c.Entries)-reviews, "comment")
	if c.Kind == app.KindPullRequest {
		out += ", " + plural(reviews, "review")
	}
	return out
}

// conversationCommented reloads the open conversation after a comment on
// its item posted, to show the comment under the cursor.
func (m Model) conversationCommented(msg commentedMsg) (Model, tea.Cmd) {
	if msg.err != nil || !m.conv.open || msg.item.ContentID != m.conv.row.Item.ContentID {
		return m, nil
	}
	m.conv.posted = msg.url
	return m.startConversationLoad()
}

// updateConversation handles keys while the conversation is open.
func (m Model) updateConversation(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := m.keys
	switch {
	case key.Matches(msg, k.Quit):
		return m, tea.Quit
	case key.Matches(msg, k.Help):
		m.help.ShowAll = !m.help.ShowAll
	case key.Matches(msg, k.Clear):
		m.conv = conversation{}
		m.focus = focusDetail
	case key.Matches(msg, k.Up):
		m.moveEntry(-1)
	case key.Matches(msg, k.Down):
		m.moveEntry(1)
	case key.Matches(msg, k.PageUp):
		m.conv.vp.ScrollUp(m.conversationPage())
	case key.Matches(msg, k.PageDown):
		m.conv.vp.ScrollDown(m.conversationPage())
	case key.Matches(msg, k.Refresh):
		return m.loadConversation()
	case key.Matches(msg, k.Comment):
		return m.openComposer(m.conv.row)
	case key.Matches(msg, k.Open):
		return m, m.open(m.conv.row.Item.URL)
	case key.Matches(msg, k.Copy):
		return m, m.copy(m.conv.row.Item.URL)
	}
	return m, nil
}

// scrollConversation scrolls the conversation by n lines (up when
// negative), for the mouse wheel.
func (m *Model) scrollConversation(n int) {
	if n < 0 {
		m.conv.vp.ScrollUp(-n)
	} else {
		m.conv.vp.ScrollDown(n)
	}
}

// moveEntry moves the cursor n entries, within the loaded ones.
func (m *Model) moveEntry(n int) {
	if !m.conv.loaded {
		return
	}
	m.conv.cursor = max(min(m.conv.cursor+n, len(m.conv.conv.Entries)), 0)
	m.conv.follow = true
}

// conversationPage is how far pgup/pgdn scroll: the lines visible above
// the "↓ N more" line.
func (m Model) conversationPage() int { return max(m.conv.vp.Height()-1, 1) }

// conversationWidth is the width of the conversation pane's content.
func (m Model) conversationWidth() int { return max(m.width-4, 10) }

// syncConversation lays the open conversation out in its viewport at the
// pane's size: bodies rendered again when the width changed, headers
// marking the cursor, and the cursor's entry scrolled into view after it
// moved. Update calls it after every message, like syncDetail.
func (m *Model) syncConversation() {
	c := &m.conv
	if !c.open {
		return
	}
	width := m.conversationWidth()
	c.vp.SetWidth(width)
	c.vp.SetHeight(max(m.bodyHeight()-3, 1)) // borders and the heading
	m.composer.SetHeight(composerHeight(m.bodyHeight()))
	if !c.loaded {
		return
	}
	entries := conversationEntries(c.conv)
	if c.bodies == nil || c.width != width || c.graphemes != m.graphemes {
		c.bodies, c.width, c.graphemes = make([][]string, len(entries)), width, m.graphemes
		for i, e := range entries {
			c.bodies[i] = m.renderBody(e.Body, width, i == 0)
		}
	}
	var lines []string
	c.starts = make([]int, 0, len(entries)+1)
	for i, e := range entries {
		if i > 0 {
			lines = append(lines, "")
		}
		c.starts = append(c.starts, len(lines))
		lines = append(lines, m.entryHeader(e, i == c.cursor, width))
		lines = append(lines, c.bodies[i]...)
	}
	c.starts = append(c.starts, len(lines)+1) // as if a blank line followed
	c.vp.SetContentLines(lines)
	if c.follow {
		c.follow = false
		// The entry's lines, without the blank after it, and the lines
		// shown above the "↓ N more" line.
		first, last, shown, off := c.starts[c.cursor], c.starts[c.cursor+1]-2, max(c.vp.Height()-1, 1), c.vp.YOffset()
		switch {
		case first < off:
			c.vp.SetYOffset(first)
		case last >= off+shown:
			c.vp.SetYOffset(min(first, last-shown+1))
		}
	}
}

// conversationEntries are the description, as an entry, then the entries.
func conversationEntries(c app.Conversation) []app.Entry {
	return append([]app.Entry{{Message: c.Description}}, c.Entries...)
}

// renderBody renders a message body at width; an empty description says
// so. Should glamour fail, the body shows as plain text.
func (m Model) renderBody(body string, width int, description bool) []string {
	if strings.TrimSpace(body) == "" {
		if description {
			return []string{muted.Render("  No description provided.")}
		}
		return nil
	}
	body = display.CleanBlock(body)
	if !m.graphemes {
		body = display.ForWcWidth(body)
	}
	out, err := markdown.Render(body, width)
	if err != nil {
		return strings.Split(ansi.Wrap(body, width, ""), "\n")
	}
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "")
	}
	return lines
}

var (
	entryAuthor = lipgloss.NewStyle().Bold(true).Foreground(mochaBlue)

	// verdictStyles color the verdicts; others are neutral (muted).
	verdictStyles = map[app.ReviewState]lipgloss.Style{
		app.ReviewApproved:         lipgloss.NewStyle().Bold(true).Foreground(mochaGreen),
		app.ReviewChangesRequested: lipgloss.NewStyle().Bold(true).Foreground(mochaRed),
	}
)

// entryHeader is an entry's header line: the cursor mark, the author, a
// review's verdict in its color, and muted after them the association
// (unless none), the age, and "edited". Under the cursor the line is
// highlighted like a list row.
func (m Model) entryHeader(e app.Entry, selected bool, width int) string {
	var rest []string
	if a := e.Association.Label(); a != "" {
		rest = append(rest, a)
	}
	rest = append(rest, age(m.app.Clock.Now(), e.CreatedAt))
	if e.Edited {
		rest = append(rest, "edited")
	}
	author, tail := m.text(e.Author), " · "+strings.Join(rest, " · ")
	verdict, styledVerdict := "", ""
	if e.Review != nil {
		label := e.Review.State.Label()
		style, ok := verdictStyles[e.Review.State]
		if !ok {
			style = muted
		}
		verdict, styledVerdict = " · "+label, muted.Render(" · ")+style.Render(label)
	}
	if selected {
		return activeRow.Width(width).Render(ansi.Truncate("› "+author+verdict+tail, width, "…"))
	}
	return ansi.Truncate("  "+entryAuthor.Render(author)+styledVerdict+muted.Render(tail), width, "…")
}

// viewConversation is the conversation pane, width by height: a heading
// with the item, then the loading line or the scrolled conversation; or
// the comment composer, while it is open.
func (m Model) viewConversation(width, height int) string {
	if m.composing {
		return focusedPane.Width(width).Height(height).Render(clipLines(m.viewComposer(width-4), height-2))
	}
	it := m.conv.row.Item
	head := "Conversation · " + m.text(it.Key()+" "+it.Title)
	lines := []string{heading.Render(ansi.Truncate(head, width-4, "…"))}
	switch {
	case m.conv.loaded:
		lines = append(lines, moreView(m.conv.vp))
	case m.conv.loading:
		lines = append(lines, m.glyph()+muted.Render("Loading"))
	default:
		lines = append(lines, muted.Render("Not loaded. Press r to retry."))
	}
	return focusedPane.Width(width).Height(height).Render(clipLines(strings.Join(lines, "\n"), height-2))
}

// conversationMouseHelp is the mouse line of the `?` help in the
// conversation.
const conversationMouseHelp = `Mouse: the wheel scrolls the conversation.
Shift-drag (Option-drag in some macOS terminals) selects text.`

// conversationKeys are the footer's keys in the conversation.
func (m Model) conversationKeys() []key.Binding {
	k := m.keys
	return []key.Binding{
		key.NewBinding(key.WithKeys("j", "k"), key.WithHelp("j/k", "entry")),
		key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "scroll")),
		hint(k.Refresh, "reload"), k.Comment, hint(k.Open, "open"), hint(k.Copy, "copy"), hint(k.Clear, "back"),
	}
}

// conversationHelp is the full help (`?`) in the conversation.
func (k keyMap) conversationHelp() [][]key.Binding {
	return [][]key.Binding{
		{hint(k.Up, "previous entry"), hint(k.Down, "next entry"), hint(k.PageUp, "page up"), hint(k.PageDown, "page down")},
		{hint(k.Refresh, "reload"), k.Comment, k.Open, hint(k.Copy, "copy link"), hint(k.Clear, "back to the detail")},
		{k.Help, k.Quit},
	}
}
