package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// summary is the Today summary of the snapshot's boards (local edits
// included, so a status change regroups at once) for q, as of the injected
// clock.
func (m Model) summary(q board.Query) today.Summary {
	return today.Build(m.cfg, m.snap.Boards, m.app.Clock.Now(), q)
}

// todayContent is the Today tab's list: each group under a
// "<title> (<count>)" heading, one row per item (key, title, project,
// marker). Pins without a board yet show Loading… while a refresh runs;
// pins whose last refresh failed show their error.
func (m Model) todayContent(inner int) listContent {
	s := m.summary(m.query())
	all := m.query()
	all.All, all.Text = true, ""
	head := "Today · since " + s.Since.Format("Mon Jan 2")
	total := m.summary(all).Count()
	lines := []string{headLine(head, m.tag(s.Count(), total), inner)}
	if m.refreshing && len(m.snap.Boards) < len(m.pins) {
		lines = append(lines, muted.Render("Loading…"))
	}
	for _, p := range m.cfg.Pinned {
		if err := m.failed[p.Ref()]; err != nil {
			lines = append(lines, ansi.Truncate("Error: "+err.Error(), inner, "…"))
		}
	}

	if s.Count() == 0 && len(m.pins) > 0 && !(m.refreshing && len(m.snap.Boards) < len(m.pins)) {
		lines = append(lines, m.emptyLines(total, inner)...)
	}

	sel := min(m.sel[tabToday], max(s.Count()-1, 0))
	rows := todayRows(s.Rows(), sel, inner) // laid out together so columns align across groups
	c := listContent{lines: lines}
	n := 0
	for _, g := range s.Groups {
		c.body = append(c.body, heading.Render(fmt.Sprintf("%s (%d)", g.Title, len(g.Rows))))
		c.rowOf = append(c.rowOf, -1)
		for range g.Rows {
			if sel == n {
				c.selLine = len(c.body)
			}
			c.body = append(c.body, rows[n])
			c.rowOf = append(c.rowOf, n)
			n++
		}
	}
	return c
}

// todayRows lays rows out in columns: key, title, project, and marker
// (styled like pull request states). sel is the highlighted row's index.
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
