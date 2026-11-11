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
// internal/markdown at the pane's width. Under each review sit the review
// threads it opened: a header (fold marker, path:line, resolved,
// outdated), the end of the diff hunk, and every comment. A cursor (›)
// moves between entries and review threads with j/k, keeping it in view;
// l/→ unfolds and h/← folds the review thread under it (resolved and
// outdated ones start folded; folds survive a reload); pgup/pgdn and the wheel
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
	stops   []stop          // where the cursor stops, in order: stops[0] is the description
	cursor  int             // index in stops
	folds   map[string]bool // folded or not, by fold ID, where l/h changed the default
	follow  bool            // scroll the cursor's stop into view on the next sync
	posted  string          // URL of a comment just posted, for the next load to put the cursor on
	vp      viewport.Model

	// bodies are the rendered message bodies, for width and graphemes.
	bodies    map[bodyKey][]string
	width     int
	graphemes bool
	starts    []int // each stop's first content line, then the line count
}

// stop is a place the cursor stops: an entry (the description is entry
// 0), or one of a review entry's review threads.
type stop struct {
	entry  int
	thread *app.ReviewThread // nil on the entry itself
}

// fold is how a stop folds: its fold ID (which outlives a reload), and
// whether it starts folded; ok is false when it does not fold. Resolved
// and outdated review threads fold, and start folded.
func (s stop) fold() (id string, byDefault, ok bool) {
	if s.thread == nil {
		return "", false, false
	}
	return s.thread.ID, s.thread.FoldedByDefault(), true
}

// folded reports whether stop s is folded now.
func (c *conversation) folded(s stop) bool {
	id, byDefault, ok := s.fold()
	if !ok {
		return false
	}
	if f, set := c.folds[id]; set {
		return f
	}
	return byDefault
}

// conversationStops are c's cursor stops: the description, then each
// entry followed by the review threads it opened.
func conversationStops(c app.Conversation) []stop {
	stops := []stop{{entry: 0}}
	for i, e := range c.Entries {
		stops = append(stops, stop{entry: i + 1})
		if e.Review != nil {
			for j := range e.Review.Threads {
				stops = append(stops, stop{entry: i + 1, thread: &e.Review.Threads[j]})
			}
		}
	}
	return stops
}

// bodyKey names a rendered body: stop's entry's, or (comment > 0) its
// thread's comment comment-1's.
type bodyKey struct{ stop, comment int }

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
	m.conv.stops = conversationStops(msg.conv)
	m.conv.cursor = min(m.conv.cursor, len(m.conv.stops)-1)
	if posted != "" {
		for i, s := range m.conv.stops {
			if s.thread == nil && s.entry > 0 && msg.conv.Entries[s.entry-1].URL == posted {
				m.conv.cursor, m.conv.follow = i, true
			}
		}
		m.showOutcome(fmt.Sprintf("Commented on %s: %s", key, posted))
		return m
	}
	m.showOutcome(fmt.Sprintf("Loaded the conversation of %s: %s", key, entryCounts(msg.conv)))
	return m
}

// entryCounts counts c's comments and, on a pull request, its reviews and
// review threads: "3 comments" or "1 comment, 2 reviews, 3 review threads".
func entryCounts(c app.Conversation) string {
	reviews, threads := 0, 0
	for _, e := range c.Entries {
		if e.Review != nil {
			reviews++
			threads += len(e.Review.Threads)
		}
	}
	out := plural(len(c.Entries)-reviews, "comment")
	if c.Kind == app.KindPullRequest {
		out += ", " + plural(reviews, "review") + ", " + plural(threads, "review thread")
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
	case key.Matches(msg, k.Right):
		m.foldStop(false)
	case key.Matches(msg, k.Left):
		m.foldStop(true)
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

// moveEntry moves the cursor n stops, within the loaded ones.
func (m *Model) moveEntry(n int) {
	if !m.conv.loaded {
		return
	}
	m.conv.cursor = max(min(m.conv.cursor+n, len(m.conv.stops)-1), 0)
	m.conv.follow = true
}

// canFold reports whether l/→ (fold false) or h/← (fold true) acts: the
// cursor is on a stop that folds and is not folded that way already.
func (m Model) canFold(fold bool) bool {
	c := &m.conv
	if !c.loaded {
		return false
	}
	s := c.stops[c.cursor]
	_, _, ok := s.fold()
	return ok && c.folded(s) != fold
}

// foldStop folds (fold) or unfolds the stop under the cursor, keeping it
// in view, if it folds.
func (m *Model) foldStop(fold bool) {
	if !m.canFold(fold) {
		return
	}
	c := &m.conv
	id, _, _ := c.stops[c.cursor].fold()
	if c.folds == nil {
		c.folds = map[string]bool{}
	}
	c.folds[id], c.follow = fold, true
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
		c.bodies, c.width, c.graphemes = map[bodyKey][]string{}, width, m.graphemes
	}
	// body is the rendered body of stop i's entry (comment 0) or of its
	// thread's comment comment-1, at w.
	body := func(i, comment int, msg app.Message, w int) []string {
		k := bodyKey{i, comment}
		if _, ok := c.bodies[k]; !ok {
			c.bodies[k] = m.renderBody(msg.Body, w, i == 0)
		}
		return c.bodies[k]
	}
	var lines []string
	c.starts = make([]int, 0, len(c.stops)+1)
	for i, s := range c.stops {
		if i > 0 {
			lines = append(lines, "")
		}
		c.starts = append(c.starts, len(lines))
		if s.thread == nil {
			lines = append(lines, m.entryHeader(entries[s.entry], i == c.cursor, width))
			lines = append(lines, body(i, 0, entries[s.entry].Message, width)...)
			continue
		}
		folded := c.folded(s)
		lines = append(lines, m.threadHeader(*s.thread, folded, i == c.cursor, width))
		if folded {
			continue
		}
		inner := width - len(threadIndent)
		for _, l := range m.diffLines(s.thread.DiffHunk, inner) {
			lines = append(lines, threadIndent+l)
		}
		for j, msg := range s.thread.Comments {
			lines = append(lines, threadIndent+m.entryHeader(app.Entry{Message: msg}, false, inner))
			for _, l := range body(i, j+1, msg, inner) {
				lines = append(lines, threadIndent+l)
			}
		}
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

// threadIndent indents a review thread's hunk and comments under its
// header.
const threadIndent = "  "

// diffContext is how many of a diff hunk's last lines a review thread
// shows under the hunk's header: the code just above and at the commented
// line, as GitHub's conversation shows it.
const diffContext = 4

var (
	threadStyle = lipgloss.NewStyle().Bold(true).Foreground(mochaMauve)

	// diffStyles color a diff hunk's lines by their first byte: added,
	// deleted, and the hunk's header; context lines are muted.
	diffStyles = map[byte]lipgloss.Style{
		'+': lipgloss.NewStyle().Foreground(mochaGreen),
		'-': lipgloss.NewStyle().Foreground(mochaRed),
		'@': lipgloss.NewStyle().Foreground(mochaSky),
	}
)

// threadHeader is a review thread's header line: the cursor mark, the
// fold marker (▾ unfolded, ▸ folded), the anchor, "resolved" and
// "outdated" when it is, and when folded how many comments it holds.
// Under the cursor the line is highlighted like a list row.
func (m Model) threadHeader(t app.ReviewThread, folded, selected bool, width int) string {
	marker, rest := "▾ ", []string{}
	if folded {
		marker = "▸ "
	}
	if t.Resolved {
		rest = append(rest, "resolved")
	}
	if t.Outdated {
		rest = append(rest, "outdated")
	}
	if folded {
		rest = append(rest, plural(len(t.Comments), "comment"))
	}
	anchor, tail := m.text(t.Anchor()), ""
	if len(rest) > 0 {
		tail = " · " + strings.Join(rest, " · ")
	}
	if selected {
		return activeRow.Width(width).Render(ansi.Truncate("› "+marker+anchor+tail, width, "…"))
	}
	return ansi.Truncate("  "+muted.Render(marker)+threadStyle.Render(anchor)+muted.Render(tail), width, "…")
}

// diffLines are the shown lines of a thread's diff hunk, width wide: its
// header, then its last diffContext lines, each colored, behind a bar.
func (m Model) diffLines(hunk string, width int) []string {
	all := strings.Split(strings.TrimRight(display.CleanBlock(hunk), "\n"), "\n")
	if len(all) == 1 && all[0] == "" {
		return nil
	}
	shown := all
	if len(all) > diffContext+1 {
		shown = append([]string{all[0]}, all[len(all)-diffContext:]...)
	}
	out := make([]string, len(shown))
	for i, l := range shown {
		style := muted
		if l != "" {
			if s, ok := diffStyles[l[0]]; ok {
				style = s
			}
		}
		out[i] = muted.Render("│ ") + style.Render(ansi.Truncate(m.text(l), width-2, "…"))
	}
	return out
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
	// l/→ or h/← where it acts, by its arrow alone, in place of pgup/pgdn
	// (still in the help) so that esc back fits 100 columns; the keys run
	// the same decision, so the footer cannot drift from them.
	scroll := key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "scroll"))
	switch {
	case m.canFold(false):
		scroll = key.NewBinding(key.WithKeys(k.Right.Keys()...), key.WithHelp("→", "unfold"))
	case m.canFold(true):
		scroll = key.NewBinding(key.WithKeys(k.Left.Keys()...), key.WithHelp("←", "fold"))
	}
	return []key.Binding{
		key.NewBinding(key.WithKeys("j", "k"), key.WithHelp("j/k", "entry")), scroll,
		hint(k.Refresh, "reload"), k.Comment, hint(k.Open, "open"), hint(k.Copy, "copy"), hint(k.Clear, "back"),
	}
}

// conversationHelp is the full help (`?`) in the conversation.
func (k keyMap) conversationHelp() [][]key.Binding {
	return [][]key.Binding{
		{hint(k.Up, "previous entry"), hint(k.Down, "next entry"), hint(k.Right, "unfold thread"), hint(k.Left, "fold thread"),
			hint(k.PageUp, "page up"), hint(k.PageDown, "page down")},
		{hint(k.Refresh, "reload"), k.Comment, k.Open, hint(k.Copy, "copy link"), hint(k.Clear, "back to the detail")},
		{k.Help, k.Quit},
	}
}
