package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
)

// detailHeight is the height of the detail pane under an item list,
// borders included.
const detailHeight = 9

var selectedRow = lipgloss.NewStyle().Reverse(true)

// items are the rows of the current item tab: the board's items of the
// tab's kind in the current scope, matching the filter.
func (m Model) items() []app.Item {
	kind := tabs[m.tab].kind
	if m.board == nil || kind == "" {
		return nil
	}
	return m.board.Select(board.Query{Kind: kind, All: m.all, Text: m.filter.Value()})
}

// highlighted is the item under the list highlight, if any.
func (m Model) highlighted() (app.Item, bool) {
	rows := m.items()
	if len(rows) == 0 {
		return app.Item{}, false
	}
	return rows[min(m.sel[m.tab], len(rows)-1)], true
}

// viewItemTab renders an item tab: the list pane over the detail pane.
func (m Model) viewItemTab(width, height int) string {
	listHeight := max(height-detailHeight, 4)
	inner := width - 4
	rows := m.items()

	head := m.title()
	if m.board != nil {
		scope := "mine"
		if m.all {
			scope = "all"
		}
		total := len(m.board.Select(board.Query{Kind: tabs[m.tab].kind, All: true}))
		tag := fmt.Sprintf("[%s %d/%d]", scope, len(rows), total)
		head = ansi.Truncate(head, inner-len(tag)-1, "…")
		head += strings.Repeat(" ", max(inner-ansi.StringWidth(head)-len(tag), 1)) + tag
	}
	lines := []string{heading.Render(ansi.Truncate(head, inner, "…"))}
	if m.filtering || m.filter.Value() != "" {
		m.filter.SetWidth(inner - 3)
		lines = append(lines, m.filter.View())
	}

	switch {
	case m.loading:
		lines = append(lines, muted.Render("Loading…"))
	case m.loadErr != nil:
		lines = append(lines, ansi.Wrap("Error: "+m.loadErr.Error(), inner, ""))
	case len(rows) == 0:
		lines = append(lines, muted.Render(tabs[m.tab].empty))
	default:
		visible := max(listHeight-2-len(lines), 1)
		sel := min(m.sel[m.tab], len(rows)-1)
		start := max(sel-visible+1, 0)
		end := min(start+visible, len(rows))
		lines = append(lines, itemRows(rows[start:end], sel-start, inner)...)
	}
	list := m.paneFor(focusList).Width(width).Height(listHeight).Render(strings.Join(lines, "\n"))

	detail := muted.Render("No item selected")
	if m.picker != nil {
		detail = m.viewPicker(inner)
	} else if m.composing {
		detail = m.viewComposer(inner)
	} else if it, ok := m.highlighted(); ok {
		detail = m.viewDetail(it, inner)
	}
	return lipgloss.JoinVertical(lipgloss.Left, list,
		pane.Width(width).Height(detailHeight).Render(detail))
}

// stateStyles style pull request state labels so merged, open, draft, and
// closed rows are told apart at a glance.
var stateStyles = map[string]lipgloss.Style{
	"open":   lipgloss.NewStyle().Foreground(lipgloss.Green),
	"draft":  lipgloss.NewStyle().Faint(true).Italic(true),
	"merged": lipgloss.NewStyle().Foreground(lipgloss.Magenta),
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
// pull request shows its author in place of linked pull requests.
func (m Model) viewDetail(it app.Item, width int) string {
	status := it.Status
	if status == "" {
		status = "No status"
	}
	prs := make([]string, 0, len(it.PullRequests))
	for _, p := range it.PullRequests {
		prs = append(prs, p.Key())
	}
	field := func(name string, values []string) string {
		v := strings.Join(values, ", ")
		if v == "" {
			v = "—"
		}
		return muted.Render(pad(name, 11)) + v
	}
	summary := []string{it.Key(), it.StateLabel()}
	if r := it.ReviewLabel(); r != "" {
		summary = append(summary, r)
	}
	lines := []string{
		heading.Render(it.Title),
		strings.Join(append(summary, status, plural(it.Comments, "comment")), " · "),
		field("Project", []string{m.board.Ref() + " " + m.board.Project.Title}),
		field("Repo", []string{it.Repo}),
		field("Assignees", it.Assignees),
		field("Branch", it.Branches),
		field("PRs", prs),
	}
	if it.Kind == app.KindPullRequest { // a pull request has an author, not linked PRs
		lines[len(lines)-1] = field("Author", []string{it.Author})
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "…")
	}
	return strings.Join(lines, "\n")
}
