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
// outdated), the end of the diff hunk, and every comment. Under each
// message's body sit its reactions. A message GitHub hid is one folded
// "hidden: <reason>" line. A cursor (›) moves between entries, review
// threads, and hidden thread comments with j/k, keeping it in view; l/→
// unfolds and h/← folds the review thread or hidden message under it
// (resolved and outdated threads and hidden messages start folded; folds
// survive a reload); pgup/pgdn and the wheel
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
	spans     []span // each stop's first and last content line
}

// span is the lines a stop takes, first to last.
type span struct{ first, last int }

// stop is a place the cursor stops: an entry (the description is entry
// 0), one of a review entry's review threads, or a hidden comment in one.
type stop struct {
	entry   int
	thread  *app.ReviewThread // the review thread, or the hidden comment's; nil on an entry
	comment int               // on a hidden thread comment: 1 + its index in thread.Comments; else 0
	hidden  *app.Message      // the stop's message, when GitHub hid it
}

// fold is how a stop folds: its fold ID (which outlives a reload), and
// whether it starts folded; ok is false when it does not fold. Hidden
// messages, and resolved and outdated review threads, start folded;
// other review threads fold too.
func (s stop) fold() (id string, byDefault, ok bool) {
	switch {
	case s.hidden != nil:
		return s.hidden.ID, true, true
	case s.thread != nil:
		return s.thread.ID, s.thread.FoldedByDefault(), true
	}
	return "", false, false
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

// visible reports whether stop i shows: all do but a hidden thread
// comment in a folded thread.
func (c *conversation) visible(i int) bool {
	s := c.stops[i]
	return s.comment == 0 || !c.folded(stop{entry: s.entry, thread: s.thread})
}

// conversationStops are c's cursor stops: the description, then each
// entry followed by the review threads it opened, each followed by its
// hidden comments.
func conversationStops(c app.Conversation) []stop {
	hiddenIn := func(m *app.Message) *app.Message {
		if m.Hidden {
			return m
		}
		return nil
	}
	stops := []stop{{entry: 0}}
	for i := range c.Entries {
		e := &c.Entries[i]
		stops = append(stops, stop{entry: i + 1, hidden: hiddenIn(&e.Message)})
		if e.Review == nil {
			continue
		}
		for j := range e.Review.Threads {
			t := &e.Review.Threads[j]
			stops = append(stops, stop{entry: i + 1, thread: t})
			for k := range t.Comments {
				if t.Comments[k].Hidden {
					stops = append(stops, stop{entry: i + 1, thread: t, comment: k + 1, hidden: &t.Comments[k]})
				}
			}
		}
	}
	return stops
}

// bodyKey names a rendered body: entry's (thread ""), or the comment
// comment of its review thread thread.
type bodyKey struct {
	entry   int
	thread  string
	comment int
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
	m.conv.stops = conversationStops(msg.conv)
	m.conv.cursor = min(m.conv.cursor, len(m.conv.stops)-1)
	for !m.conv.visible(m.conv.cursor) { // a reload may move it into a folded thread
		m.conv.cursor--
	}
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

// moveEntry moves the cursor n visible stops (back when negative),
// within the loaded ones.
func (m *Model) moveEntry(n int) {
	c := &m.conv
	if !c.loaded {
		return
	}
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		next := c.cursor + step
		for next >= 0 && next < len(c.stops) && !c.visible(next) {
			next += step
		}
		if next < 0 || next >= len(c.stops) {
			break
		}
		c.cursor = next
	}
	c.follow = true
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
	// message is msg's lines at w: its header (marking the cursor when
	// selected), rendered body, and reactions; or, folded, its one
	// "hidden" line. Its body is k's.
	message := func(e app.Entry, k bodyKey, selected, folded bool, w int) []string {
		if folded {
			return []string{m.hiddenLine(e.Message, selected, w)}
		}
		if _, ok := c.bodies[k]; !ok {
			c.bodies[k] = m.renderBody(e.Body, w, k == bodyKey{})
		}
		out := append([]string{m.entryHeader(e, selected, w)}, c.bodies[k]...)
		if r := e.ReactionSummary(); r != "" {
			out = append(out, ansi.Truncate("  "+muted.Render(m.text(r)), w, "…"))
		}
		return out
	}
	// comments are thread t's comments from index from, up to the next
	// hidden one (a stop of its own), indented under the thread.
	inner := width - len(threadIndent)
	comments := func(entry int, t *app.ReviewThread, from int) []string {
		var out []string
		for j := from; j < len(t.Comments) && !t.Comments[j].Hidden; j++ {
			for _, l := range message(app.Entry{Message: t.Comments[j]}, bodyKey{entry, t.ID, j}, false, false, inner) {
				out = append(out, threadIndent+l)
			}
		}
		return out
	}
	var lines []string
	c.spans = make([]span, len(c.stops))
	for i, s := range c.stops {
		if !c.visible(i) {
			continue
		}
		if i > 0 && s.comment == 0 {
			lines = append(lines, "")
		}
		first, selected, folded := len(lines), i == c.cursor, c.folded(s)
		switch {
		case s.thread == nil:
			lines = append(lines, message(entries[s.entry], bodyKey{entry: s.entry}, selected, folded, width)...)
		case s.comment == 0:
			lines = append(lines, m.threadHeader(*s.thread, folded, selected, width))
			if folded {
				break
			}
			for _, l := range m.diffLines(s.thread.DiffHunk, inner) {
				lines = append(lines, threadIndent+l)
			}
			lines = append(lines, comments(s.entry, s.thread, 0)...)
		default:
			j := s.comment - 1
			for _, l := range message(app.Entry{Message: *s.hidden}, bodyKey{s.entry, s.thread.ID, j}, selected, folded, inner) {
				lines = append(lines, threadIndent+l)
			}
			lines = append(lines, comments(s.entry, s.thread, j+1)...)
		}
		c.spans[i] = span{first, len(lines) - 1}
	}
	c.vp.SetContentLines(lines)
	if c.follow {
		c.follow = false
		// The stop's lines, and the lines shown above the "↓ N more" line.
		sp := c.spans[c.cursor]
		first, last, shown, off := sp.first, sp.last, max(c.vp.Height()-1, 1), c.vp.YOffset()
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

// entryHeader is an entry's header line: the cursor mark, an unfolded
// hidden message's fold marker (▾), the author, a review's verdict in its
// color, and muted after them the association (unless none), the age,
// "edited", and "hidden: <reason>". Under the cursor the line is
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
	marker := ""
	if e.Hidden {
		marker = "▾ "
		rest = append(rest, m.text(e.HiddenLabel()))
	}
	author, tail := marker+m.text(e.Author), " · "+strings.Join(rest, " · ")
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
	return ansi.Truncate("  "+muted.Render(marker)+entryAuthor.Render(m.text(e.Author))+styledVerdict+muted.Render(tail), width, "…")
}

// hiddenLine is a folded hidden message's one line: the cursor mark, the
// fold marker (▸), "hidden: <reason>", and its author. Under the cursor
// the line is highlighted like a list row.
func (m Model) hiddenLine(msg app.Message, selected bool, width int) string {
	text := "▸ " + m.text(msg.HiddenLabel()) + " · " + m.text(msg.Author)
	if selected {
		return activeRow.Width(width).Render(ansi.Truncate("› "+text, width, "…"))
	}
	return ansi.Truncate("  "+muted.Render(text), width, "…")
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
		{hint(k.Up, "previous entry"), hint(k.Down, "next entry"), hint(k.Right, "unfold"), hint(k.Left, "fold"),
			hint(k.PageUp, "page up"), hint(k.PageDown, "page down")},
		{hint(k.Refresh, "reload"), k.Comment, k.Open, hint(k.Copy, "copy link"), hint(k.Clear, "back to the detail")},
		{k.Help, k.Quit},
	}
}
