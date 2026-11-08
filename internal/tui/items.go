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
	if m.composing {
		detail = m.viewComposer(inner)
	} else if it, ok := m.highlighted(); ok {
		detail = m.viewDetail(it, inner)
	}
	return lipgloss.JoinVertical(lipgloss.Left, list,
		pane.Width(width).Height(detailHeight).Render(detail))
}

// itemRows lays rows out in columns: number, title, repo, status. The
// title takes the space the other columns leave.
func itemRows(rows []app.Item, sel, width int) []string {
	var numW, repoW, statusW int
	for _, it := range rows {
		numW = max(numW, len(fmt.Sprintf("#%d", it.Number)))
		repoW = max(repoW, min(ansi.StringWidth(it.Repo), 20))
		statusW = max(statusW, min(ansi.StringWidth(it.Status), 14))
	}
	titleW := max(width-2-numW-repoW-statusW-6, 8)
	out := make([]string, 0, len(rows))
	for i, it := range rows {
		mark := "  "
		if i == sel {
			mark = "› "
		}
		line := mark + pad(fmt.Sprintf("#%d", it.Number), numW) + "  " + pad(it.Title, titleW) + "  " +
			pad(it.Repo, repoW) + "  " + ansi.Truncate(it.Status, statusW, "…")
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

// viewDetail describes it: title, key, state, status and comment count, project, repo,
// assignees, and linked branches and pull requests.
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
	lines := []string{
		heading.Render(it.Title),
		fmt.Sprintf("%s · %s · %s · %s", it.Key(), it.State, status, plural(it.Comments, "comment")),
		field("Project", []string{m.board.Ref() + " " + m.board.Project.Title}),
		field("Repo", []string{it.Repo}),
		field("Assignees", it.Assignees),
		field("Branch", it.Branches),
		field("PRs", prs),
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "…")
	}
	return strings.Join(lines, "\n")
}
