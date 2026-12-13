package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/theme"
	"github.com/yersonargotev/moonlink/internal/today"
)

// statusFloor is the narrowest the Status column shrinks to.
const statusFloor = 8

// listTab reports whether the current tab lists items: an item tab or
// Today. List tabs share the scope, the filter, j/k, detail, o, and s.
func (m Model) listTab() bool { return tabs[m.tab].kind != "" || m.tab == tabToday }

// query is the current narrowing, scope, and filter.
func (m Model) query() board.Query {
	return board.Query{All: m.all && m.scoped(), Text: m.filter.Value(), Repo: m.narrow}
}

// itemQuery is query for the current item tab's kind.
func (m Model) itemQuery() board.Query {
	q := m.query()
	q.Kind = tabs[m.tab].kind
	return q
}

// rows are the current list tab's rows: on an item tab, the board's items
// of the tab's kind in the current scope, matching the filter, in tree
// order on the Issues tab (see tree.go); on Today, the summary's rows,
// group after group.
func (m Model) rows() []today.Row {
	if m.tab == tabToday {
		return m.summary(m.query()).Rows()
	}
	lrows := m.listRows()
	rows := make([]today.Row, len(lrows))
	for i, r := range lrows {
		rows[i] = r.Row
	}
	return rows
}

// listRows are an item tab's rows with their place in the tree: on the
// Issues tab the tree, less what collapsed parents hide or, while a filter
// is in use, the matches and their ancestors (see tree.go); on the PRs tab
// the items, flat.
func (m Model) listRows() []listRow {
	q := m.itemQuery()
	if m.myWork && q.Kind != "" {
		rows := m.workRows(q)
		out := make([]listRow, len(rows))
		for i, r := range rows {
			out[i] = listRow{Row: r, up: -1}
		}
		return out
	}
	if m.board == nil || q.Kind == "" {
		return nil
	}
	if m.tab == tabIssues {
		return m.tree(*m.board, q)
	}
	items := m.board.Select(q)
	out := make([]listRow, len(items))
	for i, it := range items {
		out[i] = listRow{Row: m.inProject(today.Row{Board: *m.board, Item: it}), up: -1}
	}
	return out
}

// workRows are My work's rows for q: the open items of every profile's
// My work that q selects, each once (board.Snapshot.Work), flat, in
// profile order and then search order, each as inProject leaves it.
func (m Model) workRows(q board.Query) []today.Row {
	q.State = board.StateOpen
	var rows []today.Row
	for _, w := range m.replay.Snapshot().Work(func(board.Board) board.Query { return q }) {
		rows = append(rows, m.inProject(today.Row{Board: w.Board, Item: w.Item}))
	}
	return rows
}

// inProject is r, a row of a pinned repository's board or of My work, as
// the row of the pinned project that has its item, if one does, so the
// item shows and changes its project Status there. Other rows are left as
// they are.
func (m Model) inProject(r today.Row) today.Row {
	if r.Board.Repo == nil && r.Board.Ref() != "" { // already a project's row
		return r
	}
	if b, it, ok := m.replay.Snapshot().InProject(r.Board.Profile.Host, r.Item); ok {
		r.Board, r.Item = b, it
	}
	return r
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
	if m.query().All {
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

// listHead is a list tab's heading line: headLine of head followed by the
// narrowing (" › <repo>"), which is kept whole while head is truncated.
// When not even a few cells of head fit, head is dropped and the narrowing
// alone is truncated.
func (m Model) listHead(head, tag string, width int) string {
	const minHead = 8
	n := m.narrowing()
	if n == "" {
		return headLine(head, tag, width)
	}
	room := width - ansi.StringWidth(n) - len(tag) - 1
	if room < minHead {
		return headLine(strings.TrimPrefix(n, " "), tag, width)
	}
	return headLine(ansi.Truncate(head, room, "…")+n, tag, width)
}

// listContent is what a list tab's list pane shows: lines on top, then
// body scrolled so that body line selLine stays in view. rowOf maps each
// body line to its row in rows(), or -1 for a group heading.
type listContent struct {
	lines, body []string
	rowOf       []int
	selLine     int
}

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
	end := min(start+visible, len(c.body))
	firstRow := len(lines)
	lines = append(lines, c.body[min(start, end):end]...)
	if c.selLine >= start && c.selLine < end && c.rowOf[c.selLine] >= 0 {
		style := selectedRow
		if m.visibleFocus() == focusList {
			style = activeRow
		}
		i := firstRow + c.selLine - start
		lines[i] = style.Width(inner).Render(lines[i])
	}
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
		m.paneFor(focusDetail).Width(width).Height(m.detailHeight()).Render(clipLines(detail, m.detailHeight()-2)))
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
	if m.query().All || m.filtered() || total == 0 {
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
	rows := m.listRows()
	tag, total := "", 0
	switch {
	case m.myWork:
		q := m.itemQuery()
		shown := len(rows)
		q.Text = ""
		total = len(m.workRows(q))
		tag = m.tag(shown, total)
	case m.board != nil:
		q := m.itemQuery()
		shown := len(m.board.Select(q)) // folding hides rows, not items: they still count
		q.All, q.Text = true, ""
		total = len(m.board.Select(q))
		tag = m.tag(shown, total)
	}
	c := listContent{lines: []string{m.listHead(m.title(), tag, inner)}}
	switch {
	case m.loading:
		c.lines = append(c.lines, m.glyph()+muted.Render("Loading"))
	case m.loadErr != nil:
		c.lines = append(c.lines, ansi.Wrap("Error: "+m.text(m.loadErr.Error()), inner, ""))
	case len(rows) == 0:
		c.lines = append(c.lines, m.emptyLines(total, inner)...)
	default:
		items := make([]app.Item, len(rows))
		c.rowOf = make([]int, len(rows))
		for i, r := range rows {
			items[i] = m.shownItem(r.Item)
			c.rowOf[i] = i
		}
		c.selLine = min(m.sel[m.tab], len(rows)-1)
		var ref string
		var review, profile func(app.Item) string
		if m.myWork { // each row is read as its own profile
			of := map[string]board.Board{}
			for _, r := range rows {
				of[itemKey(r.Item)] = r.Board
			}
			review = func(it app.Item) string { return of[itemKey(it)].ReviewLabel(it) }
			profile = func(it app.Item) string { return m.text(of[itemKey(it)].Profile.Name) }
		} else {
			ref, review = m.board.Ref(), m.board.ReviewLabel
		}
		c.body = itemRows(items, m.treeDecos(rows), c.selLine, inner, m.app.Clock.Now(), review, profile,
			func(status string) app.StatusGroup { return today.GroupOf(m.cfg, ref, status) })
	}
	return c
}

// paint styles cell, value padded to its column, with style, leaving the
// padding unstyled.
func paint(style lipgloss.Style, cell string) string {
	trimmed := strings.TrimRight(cell, " ")
	return style.Render(trimmed) + cell[len(trimmed):]
}

// styleState styles a state cell in its theme.State color.
func styleState(cell, value string) string { return paint(theme.State(value), cell) }

// styleReview styles a review cell in its theme.Review color.
func styleReview(cell, value string) string { return paint(theme.Review(value), cell) }

// styleChecks styles a checks cell in its theme.Checks color.
func styleChecks(cell, value string) string { return paint(theme.Checks(app.ChecksCell(value)), cell) }

// itemRows lays rows out in columns: number, title, Labels (see
// labelsCell), repo, profile (when profile is not nil: the profile each
// row is read as), then (pull requests only) state, review, and checks
// (app.Item.ChecksCell), then status, then updated (each row's age at now,
// right-aligned and muted). The title takes the space the other columns
// leave; fitColumns hides Updated, then Profile, then Repo, then Checks,
// then Review, then State to keep it usable; Status shrinks to 8 cells
// first and Labels, only once nothing is left to hide, to their dots, but
// neither is hidden. Labels are hidden when no
// row has one, Repo when every row shares it, and Checks when no row has
// one.
// State, Review, Checks, and Status are colored (Status by group, its project Status group; nil
// leaves it plain); the highlighted row leaves cell colors to viewList.
// Review is each row's review label, as review returns it (the board's
// ReviewLabel). decos, when not nil, decorate each row's title (see
// decorate in tree.go).
func itemRows(rows []app.Item, decos []titleDeco, sel, width int, now time.Time, review, profile func(app.Item) string, group func(status string) app.StatusGroup) []string {
	type itemColumn struct {
		column
		cap   int // widest the column grows
		floor int // narrowest it shrinks to; 0 when it does not shrink
		value func(app.Item) string
		style func(cell, value string) string // styles an unselected row's cell; nil leaves it plain
		right bool                            // values are right-aligned in a column always cap wide
		// cell, when not nil, draws the cell exactly w wide in place of value,
		// styled for an unselected row.
		cell func(it app.Item, w int, styled bool) string
	}
	repos := make([]string, len(rows))
	for i, it := range rows {
		repos[i] = it.Repo
	}
	labelsFloor := 0 // the most dots a row's Labels need
	for _, it := range rows {
		labelsFloor = max(labelsFloor, len(it.Labels))
	}
	cols := []itemColumn{{column: column{last: true}, cap: labelsCap, floor: labelsFloor,
		value: func(it app.Item) string { return strings.TrimRight(labelsCell(it.Labels, labelsCap, false), " ") },
		cell:  func(it app.Item, w int, styled bool) string { return labelsCell(it.Labels, w, styled) }}}
	if !allSame(repos) {
		cols = append(cols, itemColumn{column: column{drop: 3}, cap: 20, value: func(it app.Item) string { return it.Repo }})
	}
	if profile != nil {
		cols = append(cols, itemColumn{column: column{drop: 2}, cap: 12, value: profile, style: func(cell, _ string) string { return paint(muted, cell) }})
	}
	if len(rows) > 0 && rows[0].Kind == app.KindPullRequest {
		cols = append(cols, itemColumn{column: column{drop: 6}, cap: 6, value: app.Item.StateLabel, style: styleState},
			itemColumn{column: column{drop: 5}, cap: len(app.ReviewRequested), value: review, style: styleReview},
			itemColumn{column: column{drop: 4}, cap: len(app.ChecksCellConflict), value: func(it app.Item) string { return string(it.ChecksCell()) }, style: styleChecks})
	}
	var styleStatus func(cell, value string) string
	if group != nil {
		styleStatus = func(cell, value string) string { return paint(theme.Status(group(value)), cell) }
	}
	cols = append(cols, itemColumn{cap: 14, floor: statusFloor, value: func(it app.Item) string { return it.Status }, style: styleStatus},
		itemColumn{column: column{drop: 1}, cap: 3, value: func(it app.Item) string { return age(now, it.UpdatedAt) },
			style: func(cell, value string) string { return strings.TrimSuffix(cell, value) + muted.Render(value) }, right: true})

	numW := 0
	for _, it := range rows {
		numW = max(numW, ansi.StringWidth(fmt.Sprintf("#%d", it.Number)))
		for c := range cols {
			cols[c].w = max(cols[c].w, min(ansi.StringWidth(cols[c].value(it)), cols[c].cap))
		}
	}
	for c := range cols {
		if cols[c].right && cols[c].w > 0 {
			cols[c].w = cols[c].cap
		}
	}
	fit := make([]column, len(cols))
	for c := range cols {
		cols[c].min = cols[c].w
		if cols[c].floor > 0 {
			cols[c].min = min(cols[c].floor, cols[c].w)
		}
		fit[c] = cols[c].column
	}
	widths, titleW := fitColumns(width-2-numW-2, fit)

	out := make([]string, 0, len(rows))
	for i, it := range rows {
		mark := "  "
		if i == sel {
			mark = "› "
		}
		title := pad(it.Title, titleW)
		if decos != nil {
			title = decorate(it.Title, decos[i], titleW, i != sel)
		}
		line := mark + pad(fmt.Sprintf("#%d", it.Number), numW) + "  " + title
		for c, col := range cols {
			if widths[c] < 0 {
				continue
			}
			if col.cell != nil {
				line += "  " + col.cell(it, widths[c], i != sel)
				continue
			}
			value := col.value(it)
			v := pad(value, widths[c])
			if col.right {
				value = ansi.Truncate(value, widths[c], "…")
				v = strings.Repeat(" ", widths[c]-ansi.StringWidth(value)) + value
			}
			if col.style != nil && i != sel {
				v = col.style(v, value)
			}
			line += "  " + v
		}
		line = ansi.Truncate(strings.TrimRight(line, " "), width, "…")
		if i != sel && decos != nil && decos[i].faint {
			line = lipgloss.NewStyle().Faint(true).Render(ansi.Strip(line))
		}
		out = append(out, line)
	}
	return out
}

// labelsCap is the widest the Labels column grows.
const labelsCap = 32

// labelsCell is a row's Labels exactly w cells wide: each as "● name",
// the dot in the Label's color (see labelDot) and the name muted when
// styled. The Labels that do not fit are left out whole, counted in a
// "+N"; when not even the first name fits, each Label is a dot alone.
func labelsCell(labels []app.Label, w int, styled bool) string {
	dot := func(l app.Label) string {
		if styled {
			return labelDot(l.Color).Render("●")
		}
		return "●"
	}
	mute := func(s string) string {
		if styled {
			return muted.Render(s)
		}
		return s
	}
	for k := len(labels); k > 0; k-- {
		parts := make([]string, 0, k+1)
		for _, l := range labels[:k] {
			parts = append(parts, dot(l)+" "+mute(l.Name))
		}
		if k < len(labels) {
			parts = append(parts, mute(fmt.Sprintf("+%d", len(labels)-k)))
		}
		if s := strings.Join(parts, " "); ansi.StringWidth(s) <= w {
			return pad(s, w)
		}
	}
	var dots strings.Builder
	for _, l := range labels {
		dots.WriteString(dot(l))
	}
	return pad(dots.String(), w)
}

// labelDot is the style of a Label's dot: its GitHub color, or muted when
// color is not a 6-digit hex.
func labelDot(color string) lipgloss.Style {
	if len(color) != 6 || strings.Trim(strings.ToLower(color), "0123456789abcdef") != "" {
		return muted
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#" + color))
}

// clipLines keeps s's first n lines, so a pane's content cannot grow the
// pane past its height.
func clipLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[:min(len(lines), max(n, 0))], "\n")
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
// count, project, repo, parent issue and sub-issue progress (when it has
// them), assignees, Labels, an open pull request's Checks and Conflict, and
// linked branches and pull requests. A pull request
// shows its author in place of linked pull requests. Every
// line is wrapped to width, a field's value under its value column. The
// smallest layout (see minWidth) leaves the value column at least 17 cells.
func (m Model) viewDetail(b board.Board, it app.Item, width int) []string {
	const labelW = 11
	b, it = m.shownBoard(b), m.shownItem(it)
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
	summary := []string{it.Key(), theme.State(it.StateLabel()).Render(it.StateLabel())}
	if r := b.ReviewLabel(it); r != "" {
		summary = append(summary, theme.Review(r).Render(r))
	}
	if c := it.ChecksCell(); c != "" {
		summary = append(summary, theme.Checks(c).Render(string(c)))
	}
	var lines []string
	for _, l := range wrap(it.Title, width) {
		lines = append(lines, heading.Render(l))
	}
	status := theme.Status(today.GroupOf(m.cfg, b.Ref(), it.Status)).Render(it.StatusLabel())
	if it.Status == "" {
		status = muted.Render(app.NoStatus)
	}
	if !it.InProject() { // a related pull request, or a pinned repository's item outside every pinned project
		status = muted.Render("not in project")
	}
	lines = append(lines, wrap(strings.Join(append(summary, status, plural(it.Comments, "comment")), " · "), width)...)
	var project []string
	if b.Repo == nil {
		project = []string{strings.TrimSpace(b.Ref() + " " + b.Project.Title)}
	}
	lines = append(lines, field("Project", project)...)
	if b.Repo == nil && b.Ref() == "" { // a My work item, read as the profile whose search found it
		lines = append(lines, field("Profile", []string{m.text(b.Profile.Name)})...)
	}
	lines = append(lines, field("Repo", []string{it.Repo})...)
	if p := it.Parent; p != nil {
		name := m.text(p.Key())
		if parent, err := b.Item(p.Key()); err == nil { // the parent is an item of the project
			name += " " + m.text(parent.Title)
		}
		lines = append(lines, field("Parent", []string{name})...)
	}
	if it.SubIssues.Total > 0 {
		lines = append(lines, field("Sub-issues", []string{it.SubIssues.String()})...)
	}
	lines = append(lines, field("Assignees", it.Assignees)...)
	labels := make([]string, len(it.Labels))
	for i, l := range it.Labels {
		labels[i] = labelDot(l.Color).Render("●") + " " + l.Name
	}
	lines = append(lines, field("Labels", labels)...)
	if it.OpenPullRequest() {
		checks := ""
		if it.Checks != "" {
			checks = theme.Checks(app.ChecksCell(it.Checks)).Render(string(it.Checks))
		}
		conflict := "no"
		if it.Conflict {
			conflict = theme.Checks(app.ChecksCellConflict).Render("yes")
		}
		lines = append(lines, field("Checks", []string{checks})...)
		lines = append(lines, field("Conflict", []string{conflict})...)
	}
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
	dh := m.detailHeight()
	m.detail.SetHeight(dh - 2)
	m.composer.SetHeight(composerHeight(dh))
	var lines []string
	of := ""
	if r, ok := m.highlighted(); ok && m.listTab() {
		lines = m.viewDetail(r.Board, r.Item, inner)
		of = r.Item.Key()
		if m.board != nil {
			of = m.board.Ref() + " " + of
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

// detailView is the visible part of the detail (see moreView).
func (m Model) detailView() string { return moreView(m.detail) }

// moreView is the visible part of vp. When lines are hidden below, the
// last line says how many.
func moreView(vp viewport.Model) string {
	lines := strings.Split(vp.View(), "\n")
	h := vp.Height()
	if hidden := vp.TotalLineCount() - vp.YOffset() - h; hidden > 0 && len(lines) >= h {
		lines = append(lines[:h-1], muted.Render(fmt.Sprintf("↓ %d more", hidden+1)))
	}
	return strings.Join(lines, "\n")
}

// age is how long before now updated was, rounded down to one unit: now,
// Nm, Nh, Nd, Nw, or Ny (365 days, at least 1 past 52 weeks). A time
// after now is "now"; the zero time is blank.
func age(now, updated time.Time) string {
	if updated.IsZero() {
		return ""
	}
	const day = 24 * time.Hour
	d := now.Sub(updated)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < day:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d < 7*day:
		return fmt.Sprintf("%dd", d/day)
	case d < 52*7*day:
		return fmt.Sprintf("%dw", d/(7*day))
	}
	return fmt.Sprintf("%dy", max(d/(365*day), 1))
}
