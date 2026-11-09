package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// detailHeight is the height of the detail pane under an item list,
// borders included.
const detailHeight = 9

var selectedRow = lipgloss.NewStyle().Reverse(true)

// listTab reports whether the current tab lists items: an item tab or
// Today. List tabs share the scope, the filter, j/k, detail, o, and s.
func (m Model) listTab() bool { return tabs[m.tab].kind != "" || m.tab == tabToday }

// query is the current scope and filter.
func (m Model) query() board.Query { return board.Query{All: m.all, Text: m.filter.Value()} }

// rows are the current list tab's rows: on an item tab, the board's items
// of the tab's kind in the current scope, matching the filter; on Today,
// the summary's rows, group after group.
func (m Model) rows() []today.Row {
	if m.tab == tabToday {
		return m.summary(m.query()).Rows()
	}
	kind := tabs[m.tab].kind
	if m.board == nil || kind == "" {
		return nil
	}
	q := m.query()
	q.Kind = kind
	items := m.board.Select(q)
	rows := make([]today.Row, len(items))
	for i, it := range items {
		rows[i] = today.Row{Board: *m.board, Item: it}
	}
	return rows
}

// highlighted is the row under the list highlight, if any.
func (m Model) highlighted() (today.Row, bool) {
	rows := m.rows()
	if len(rows) == 0 {
		return today.Row{}, false
	}
	return rows[min(m.sel[m.tab], len(rows)-1)], true
}

// tag is the list heading's "[<scope> <shown>/<total>]".
func (m Model) tag(shown, total int) string {
	scope := "mine"
	if m.all {
		scope = "all"
	}
	return fmt.Sprintf("[%s %d/%d]", scope, shown, total)
}

// headLine renders head left and tag right in width cells.
func headLine(head, tag string, width int) string {
	if tag != "" {
		head = ansi.Truncate(head, width-len(tag)-1, "…")
		head += strings.Repeat(" ", max(width-ansi.StringWidth(head)-len(tag), 1)) + tag
	}
	return heading.Render(ansi.Truncate(head, width, "…"))
}

// listContent is what a list tab's list pane shows: lines on top, then
// body scrolled so that body line selLine stays in view. rowOf maps each
// body line to its row in rows(), or -1 for a group heading.
type listContent struct {
	lines, body []string
	rowOf       []int
	selLine     int
}

// listHeight is the list pane's height, borders included, in a body of
// height rows; the detail pane takes the rest.
func listHeight(height int) int { return max(height-detailHeight, 4) }

// window returns c's top lines (the filter inserted under the heading
// while it is in use) and the first body line shown, in a list pane of
// height listHeight and inner width.
func (m Model) window(c listContent, listHeight, inner int) (lines []string, start int) {
	lines = c.lines
	if m.filtering || m.filter.Value() != "" {
		m.filter.SetWidth(inner - 3)
		lines = append(lines[:1:1], append([]string{m.filter.View()}, lines[1:]...)...)
	}
	visible := max(listHeight-2-len(lines), 1)
	return lines, max(c.selLine-visible+1, 0)
}

// viewList renders a list tab: the list pane over the detail pane.
func (m Model) viewList(width, height int, c listContent) string {
	lh := listHeight(height)
	inner := width - 4
	lines, start := m.window(c, lh, inner)
	visible := max(lh-2-len(lines), 1)
	lines = append(lines, c.body[min(start, len(c.body)):min(start+visible, len(c.body))]...)
	list := m.paneFor(focusList).Width(width).Height(lh).Render(strings.Join(lines, "\n"))

	detail := muted.Render("No item selected")
	if m.picker != nil {
		detail = m.viewPicker(inner)
	} else if m.copying != nil {
		detail = m.viewCopyMenu(inner)
	} else if m.composing {
		detail = m.viewComposer(inner)
	} else if _, ok := m.highlighted(); ok {
		detail = m.detailView()
	}
	return lipgloss.JoinVertical(lipgloss.Left, list,
		m.paneFor(focusDetail).Width(width).Height(detailHeight).Render(detail))
}

// listContent is the current list tab's content at inner width.
func (m Model) listContent(inner int) listContent {
	if m.tab == tabToday {
		return m.todayContent(inner)
	}
	return m.itemTabContent(inner)
}

// emptyLines explain an empty list tab: when the mine scope hides every
// one of total items, how to show them; otherwise the tab's empty text.
func (m Model) emptyLines(total, width int) []string {
	if m.all || m.filter.Value() != "" || total == 0 {
		return []string{muted.Render(tabs[m.tab].empty)}
	}
	hint := fmt.Sprintf("None of the %d %s are yours. Press m to show all.", total, tabs[m.tab].noun)
	if total == 1 {
		hint = fmt.Sprintf("The only %s is not yours. Press m to show it.", strings.TrimSuffix(tabs[m.tab].noun, "s"))
	}
	return strings.Split(muted.Render(ansi.Wrap(hint, width, "")), "\n")
}

// itemTabContent is an item tab's list: heading, then one row per item.
func (m Model) itemTabContent(inner int) listContent {
	rows := m.rows()
	tag, total := "", 0
	if m.board != nil {
		total = len(m.board.Select(board.Query{Kind: tabs[m.tab].kind, All: true}))
		tag = m.tag(len(rows), total)
	}
	c := listContent{lines: []string{headLine(m.title(), tag, inner)}}
	switch {
	case m.loading:
		c.lines = append(c.lines, muted.Render("Loading…"))
	case m.loadErr != nil:
		c.lines = append(c.lines, ansi.Wrap("Error: "+m.loadErr.Error(), inner, ""))
	case len(rows) == 0:
		c.lines = append(c.lines, m.emptyLines(total, inner)...)
	default:
		items := make([]app.Item, len(rows))
		c.rowOf = make([]int, len(rows))
		for i, r := range rows {
			items[i] = r.Item
			c.rowOf[i] = i
		}
		c.selLine = min(m.sel[m.tab], len(rows)-1)
		c.body = itemRows(items, c.selLine, inner)
	}
	return c
}

// stateStyles style pull request state labels so merged, open, draft, and
// closed rows are told apart at a glance.
var stateStyles = map[string]lipgloss.Style{
	"open":   lipgloss.NewStyle().Foreground(lipgloss.Green),
	"draft":  lipgloss.NewStyle().Faint(true).Italic(true),
	"merged": lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	"done":   lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	"closed": lipgloss.NewStyle().Foreground(lipgloss.Red),
}

// itemRows lays rows out in columns: number, title, repo, then (pull
// requests only) state and review, then status. The title takes the space
// the other columns leave. The highlighted row is plain reverse video.
func itemRows(rows []app.Item, sel, width int) []string {
	type column struct {
		w      int
		value  func(app.Item) string
		styled bool // values are styled by stateStyles
	}
	cols := []column{{w: 20, value: func(it app.Item) string { return it.Repo }}}
	if len(rows) > 0 && rows[0].Kind == app.KindPullRequest {
		cols = append(cols, column{w: 6, value: app.Item.StateLabel, styled: true}, column{w: 8, value: app.Item.ReviewLabel})
	}
	cols = append(cols, column{w: 14, value: func(it app.Item) string { return it.Status }})

	numW, fixed := 0, 2
	widths := make([]int, len(cols))
	for _, it := range rows {
		numW = max(numW, len(fmt.Sprintf("#%d", it.Number)))
		for c, col := range cols {
			widths[c] = max(widths[c], min(ansi.StringWidth(col.value(it)), col.w))
		}
	}
	for _, w := range widths {
		fixed += w + 2
	}
	titleW := max(width-fixed-numW-2, 8)

	out := make([]string, 0, len(rows))
	for i, it := range rows {
		mark := "  "
		if i == sel {
			mark = "› "
		}
		line := mark + pad(fmt.Sprintf("#%d", it.Number), numW) + "  " + pad(it.Title, titleW)
		for c, col := range cols {
			v := pad(col.value(it), widths[c])
			if style, ok := stateStyles[col.value(it)]; ok && col.styled && i != sel {
				trimmed := strings.TrimRight(v, " ")
				v = style.Render(trimmed) + v[len(trimmed):]
			}
			line += "  " + v
		}
		line = ansi.Truncate(strings.TrimRight(line, " "), width, "…")
		if i == sel {
			line = selectedRow.Render(line)
		}
		out = append(out, line)
	}
	return out
}

// pad truncates or pads s to exactly w cells.
func pad(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

// plural is "1 comment", "2 comments".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// viewDetail describes it: title, key, state, review, status and comment
// count, project, repo, assignees, and linked branches and pull requests. A
// pull request shows its author in place of linked pull requests. Every
// line is wrapped to width, a field's value under its value column (or
// under its label when the pane is too narrow for one).
func (m Model) viewDetail(b board.Board, it app.Item, width int) []string {
	const labelW = 11
	wrap := func(s string, w int) []string { return strings.Split(ansi.Wrap(s, max(w, 1), ""), "\n") }
	prs := make([]string, 0, len(it.PullRequests))
	for _, p := range it.PullRequests {
		prs = append(prs, p.Key())
	}
	field := func(name string, values []string) []string {
		v := strings.Join(values, ", ")
		if v == "" {
			v = "—"
		}
		if width-labelW < 8 { // too narrow for a value column: the value goes under the label
			return append([]string{muted.Render(name)}, wrap(v, width)...)
		}
		lines := wrap(v, width-labelW)
		for i := range lines {
			label := strings.Repeat(" ", labelW)
			if i == 0 {
				label = muted.Render(pad(name, labelW))
			}
			lines[i] = label + lines[i]
		}
		return lines
	}
	summary := []string{it.Key(), it.StateLabel()}
	if r := it.ReviewLabel(); r != "" {
		summary = append(summary, r)
	}
	var lines []string
	for _, l := range wrap(it.Title, width) {
		lines = append(lines, heading.Render(l))
	}
	lines = append(lines, wrap(strings.Join(append(summary, it.StatusLabel(), plural(it.Comments, "comment")), " · "), width)...)
	lines = append(lines, field("Project", []string{b.Ref() + " " + b.Project.Title})...)
	lines = append(lines, field("Repo", []string{it.Repo})...)
	lines = append(lines, field("Assignees", it.Assignees)...)
	lines = append(lines, field("Branch", it.Branches)...)
	if it.Kind == app.KindPullRequest { // a pull request has an author, not linked PRs
		return append(lines, field("Author", []string{it.Author})...)
	}
	return append(lines, field("PRs", prs)...)
}

// syncDetail loads the highlighted item's detail into the detail viewport,
// sized to the detail pane, and scrolls it to the top when the item or the
// current project changed. Update calls it after every message, so the
// viewport always matches what the pane shows.
func (m *Model) syncDetail() {
	inner := m.listWidth() - 4
	m.detail.SetWidth(inner)
	m.detail.SetHeight(detailHeight - 2)
	var lines []string
	of := ""
	if r, ok := m.highlighted(); ok && m.listTab() {
		lines = m.viewDetail(r.Board, r.Item, inner)
		of = r.Item.Key()
		if m.current >= 0 {
			of = m.pins[m.current].Ref() + " " + of
		}
	}
	m.detail.SetContentLines(lines)
	if of != m.detailOf {
		m.detailOf = of
		m.detail.GotoTop()
	}
}

// scrollDetail scrolls the detail by n lines (up when negative).
func (m *Model) scrollDetail(n int) {
	if n < 0 {
		m.detail.ScrollUp(-n)
	} else {
		m.detail.ScrollDown(n)
	}
}

// detailPage is how far pgup/pgdn scroll: the lines visible above the
// "↓ N more" line.
func (m Model) detailPage() int { return max(m.detail.Height()-1, 1) }

// detailView is the visible part of the detail. When lines are hidden
// below, the last line says how many.
func (m Model) detailView() string {
	lines := strings.Split(m.detail.View(), "\n")
	h := m.detail.Height()
	if hidden := m.detail.TotalLineCount() - m.detail.YOffset() - h; hidden > 0 && len(lines) >= h {
		lines = append(lines[:h-1], muted.Render(fmt.Sprintf("↓ %d more", hidden+1)))
	}
	return strings.Join(lines, "\n")
}
