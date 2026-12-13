package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/theme"
	"github.com/yersonargotev/moonlink/internal/today"
)

// summary is the Today summary of the snapshot's boards (local edits
// included, so a status change regroups at once) for q, as of the injected
// clock. q's narrowing applies to the current project's board only.
func (m Model) summary(q board.Query) today.Summary {
	return today.Build(m.cfg, m.replay.Snapshot(), m.app.Clock.Now(), func(b board.Board) board.Query {
		bq := q
		if m.current < 0 || !strings.EqualFold(b.Ref(), m.pins[m.current].Ref()) {
			bq.Repo = ""
		}
		return bq
	})
}

// todayContent is the Today tab's list: each group under a
// "<title> (<count>)" heading, one row per item (key, title, project,
// marker). Pins without a board yet show Loading (with the spinner) while a refresh runs;
// pins whose last refresh failed show their error; open items hidden for an
// unmapped Status show as one notice.
func (m Model) todayContent(inner int) listContent {
	s := m.summary(m.query())
	all := m.query()
	all.All, all.Text = true, ""
	head := "Today · since " + s.Since.Format("Mon Jan 2")
	total := m.summary(all).Count()
	lines := []string{m.listHead(head, m.tag(s.Count(), total), inner)}
	if m.refreshing && len(m.replay.Snapshot().Boards) < len(m.pins) {
		lines = append(lines, m.glyph()+muted.Render("Loading"))
	}
	for _, err := range m.failures(false) { // pinned repositories are not part of Today
		lines = append(lines, ansi.Truncate("Error: "+m.text(err.Error()), inner, "…"))
	}
	if notice := s.Notice(); notice != "" {
		lines = append(lines, muted.Render(ansi.Truncate(m.text(notice), inner, "…")))
	}

	if s.Count() == 0 && len(m.pins) > 0 && !(m.refreshing && len(m.replay.Snapshot().Boards) < len(m.pins)) {
		lines = append(lines, m.emptyLines(total, inner)...)
	}

	sel := min(m.sel[tabToday], max(s.Count()-1, 0))
	var groups []app.StatusGroup
	for _, g := range s.Groups {
		for range g.Rows {
			groups = append(groups, g.ID)
		}
	}
	rows := todayRows(m.shownRows(s.Rows()), groups, sel, inner) // laid out together so columns align across groups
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

// todayRows lays rows out in columns: key, title, project, checks (a
// pull request's app.Item.ChecksCell, in its theme.Checks color), and
// marker (colored by the row's group in groups, as theme.Status), a
// sub-issue's title after its "↳ #<n>" parent hint. sel is the highlighted
// row's index. The key and title are always shown; fitColumns hides the
// project, then the checks, then the marker, to keep the title usable. The
// project is hidden too when every row shares it, and the checks when no
// row has one.
func todayRows(rows []today.Row, groups []app.StatusGroup, sel, width int) []string {
	keyW, projW, checksW, markW := 0, 0, 0, 0
	projects := make([]string, len(rows))
	for i, r := range rows {
		keyW = max(keyW, min(ansi.StringWidth(r.Item.Key()), 24))
		projW = max(projW, min(ansi.StringWidth(r.Board.Ref()), 16))
		checksW = max(checksW, len(r.Item.ChecksCell()))
		markW = max(markW, min(ansi.StringWidth(r.Marker), 14))
		projects[i] = r.Board.Ref()
	}
	if allSame(projects) {
		projW = 0
	}
	widths, titleW := fitColumns(width-2-keyW-2, []column{{w: projW, min: projW, drop: 1}, {w: checksW, min: checksW, drop: 2}, {w: markW, min: markW, drop: 3}})
	out := make([]string, 0, len(rows))
	for i, r := range rows {
		mark := "  "
		if i == sel {
			mark = "› "
		}
		title := pad(r.Item.Title, titleW)
		if p := r.Item.Parent; p != nil {
			title = decorate(r.Item.Title, nil, titleDeco{hint: parentHint(*p)}, titleW, i != sel)
		}
		line := mark + pad(r.Item.Key(), keyW) + "  " + title
		if widths[0] >= 0 {
			line += "  " + pad(r.Board.Ref(), widths[0])
		}
		if widths[1] >= 0 {
			c := r.Item.ChecksCell()
			cell := pad(string(c), widths[1])
			if i != sel {
				cell = paint(theme.Checks(c), cell)
			}
			line += "  " + cell
		}
		if widths[2] >= 0 {
			marker := pad(r.Marker, widths[2])
			if i != sel {
				marker = paint(theme.Status(groups[i]), marker)
			}
			line += "  " + marker
		}
		line = ansi.Truncate(strings.TrimRight(line, " "), width, "…")
		out = append(out, line)
	}
	return out
}
