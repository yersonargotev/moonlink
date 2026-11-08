package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// todayBoards are every pinned project's board, loaded through
// board.LoadPinned when Today is first shown, and the pins that failed.
type todayBoards struct {
	boards []board.Board
	errs   []error
}

// summary is the Today summary of the loaded boards for q, as of the
// injected clock.
func (m Model) summary(q board.Query) today.Summary {
	return today.Build(m.cfg, m.today.boards, m.app.Clock.Now(), q)
}

// viewToday renders the Today tab: each group under a "<title> (<count>)"
// heading, one row per item (key, title, project, marker), over the detail
// pane of the highlighted row.
func (m Model) viewToday(width, height int) string {
	inner := width - 4
	title := "Today"
	tag := ""
	if m.today != nil {
		s := m.summary(m.query())
		all := m.query()
		all.All, all.Text = true, ""
		title += " · since " + s.Since.Format("Mon Jan 2")
		tag = m.tag(s.Count(), m.summary(all).Count())
	}
	lines := []string{headLine(title, tag, inner)}
	if m.today == nil {
		if m.todayLoading {
			lines = append(lines, muted.Render("Loading…"))
		} else {
			lines = append(lines, muted.Render(tabs[tabToday].empty))
		}
		return m.viewList(width, height, lines, nil, 0)
	}
	for _, err := range m.today.errs {
		lines = append(lines, ansi.Truncate("Error: "+err.Error(), inner, "…"))
	}

	s := m.summary(m.query())
	sel := min(m.sel[tabToday], max(s.Count()-1, 0))
	rows := todayRows(s.Rows(), sel, inner) // laid out together so columns align across groups
	var body []string
	selLine, n := 0, 0
	for _, g := range s.Groups {
		body = append(body, heading.Render(fmt.Sprintf("%s (%d)", g.Title, len(g.Rows))))
		for range g.Rows {
			if sel == n {
				selLine = len(body)
			}
			body = append(body, rows[n])
			n++
		}
	}
	return m.viewList(width, height, lines, body, selLine)
}

// todayRows lays rows out in columns: key, title, project, and marker
// (styled like pull request states). sel is the highlighted row's index in
// rows, possibly out of range.
func todayRows(rows []today.Row, sel, width int) []string {
	keyW, projW, markW := 0, 0, 0
	for _, r := range rows {
		keyW = max(keyW, min(len(r.Item.Key()), 24))
		projW = max(projW, min(len(r.Board.Ref()), 16))
		markW = max(markW, min(ansi.StringWidth(r.Marker), 14))
	}
	titleW := max(width-2-keyW-projW-markW-6, 8)
	out := make([]string, 0, len(rows))
	for i, r := range rows {
		mark := "  "
		if i == sel {
			mark = "› "
		}
		marker := pad(r.Marker, markW)
		if style, ok := stateStyles[r.Marker]; ok && i != sel {
			trimmed := strings.TrimRight(marker, " ")
			marker = style.Render(trimmed) + marker[len(trimmed):]
		}
		line := mark + pad(r.Item.Key(), keyW) + "  " + pad(r.Item.Title, titleW) + "  " + pad(r.Board.Ref(), projW) + "  " + marker
		line = ansi.Truncate(strings.TrimRight(line, " "), width, "…")
		if i == sel {
			line = selectedRow.Render(line)
		}
		out = append(out, line)
	}
	return out
}
