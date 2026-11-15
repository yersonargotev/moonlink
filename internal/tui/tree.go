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

// The Issues tab is a tree: each issue nests under its parent issue when
// the parent is in the same list (the narrowed, scoped items),
// at any depth, in a different repository or not. An issue whose parent is
// not in the list is a root with a "↳ #<n>" hint naming its parent. Roots
// keep the list's order and children follow their parent in that order.
//
// A parent with children in the list shows ▾ (expanded) or ▸ (collapsed),
// and every issue with sub-issues its sub-issue progress. l/→ expands the
// highlighted parent; h/← collapses it, or, on an issue under a parent,
// collapses that parent and moves the highlight to it. Every parent starts
// expanded, and what is collapsed is kept, per project and issue, for the
// session only. The indent is two columns per level, capped at three
// levels in a terminal narrower than sidebarHidesBelow. Pull requests stay
// flat, and Today flat with the hint on every sub-issue (today.go).
//
// While a text filter is in use the tree shows each matching issue with
// its ancestors for context, the ancestors that do not match faint. The
// fold keys do nothing then and every parent shows expanded, so no match
// is hidden; clearing the filter brings back what was collapsed.

// narrowTreeDepth is the deepest level indented below sidebarHidesBelow.
const narrowTreeDepth = 3

// listRow is a row of an item tab with its place in the tree; on the PRs
// tab every row is a root.
type listRow struct {
	today.Row
	depth    int  // 0 for a root
	children bool // it has children in the list
	up       int  // index in the rows of its parent, or -1 for a root
	context  bool // shown, though it does not match the filter, for a match under it
}

// itemKey is k's key ("<owner>/<name>#<number>") folded to lower case,
// as GitHub compares repositories case-insensitively.
func itemKey(k interface{ Key() string }) string { return strings.ToLower(k.Key()) }

// foldKey names r's issue in Model.collapsed.
func foldKey(r today.Row) string { return r.Board.Ref() + " " + itemKey(r.Item) }

// collapsedRow reports whether r is a collapsed parent; while a filter is
// in use none is.
func (m Model) collapsedRow(r listRow) bool {
	return r.children && !m.filtered() && m.collapsed[foldKey(r.Row)]
}

// filtered reports whether a text filter is in use.
func (m Model) filtered() bool { return strings.TrimSpace(m.filter.Value()) != "" }

// tree orders b's items that q selects as the Issues tab's tree. Without a
// text filter it leaves out the descendants of collapsed parents. With one
// it ignores what is collapsed and keeps each match with its ancestors,
// marking the ancestors that do not match as context (see pruneToMatches).
// An issue that no root reaches (a cycle of parents, which GitHub does not
// allow) is shown as a root, so none disappears.
func (m Model) tree(b board.Board, q board.Query) []listRow {
	filtering := m.filtered()
	all := q
	all.Text = ""
	items := b.Select(all)
	rows := make([]today.Row, len(items))
	for i, it := range items {
		rows[i] = today.Row{Board: b, Item: it}
	}
	index := make(map[string]int, len(rows))
	for i, r := range rows {
		index[itemKey(r.Item)] = i
	}
	children := map[int][]int{}
	var roots []int
	for i, r := range rows {
		if p := r.Item.Parent; p != nil {
			if j, ok := index[itemKey(p)]; ok && j != i {
				children[j] = append(children[j], i)
				continue
			}
		}
		roots = append(roots, i)
	}
	out := make([]listRow, 0, len(rows))
	seen := make([]bool, len(rows))
	var walk func(i, depth, up int, hidden bool)
	walk = func(i, depth, up int, hidden bool) {
		seen[i] = true
		at := up
		if !hidden {
			at = len(out)
			out = append(out, listRow{Row: rows[i], depth: depth, children: len(children[i]) > 0, up: up})
		}
		hidden = hidden || (!filtering && m.collapsed[foldKey(rows[i])])
		for _, c := range children[i] {
			if !seen[c] {
				walk(c, depth+1, at, hidden)
			}
		}
	}
	for _, i := range roots {
		walk(i, 0, -1, false)
	}
	for i := range rows {
		if !seen[i] {
			walk(i, 0, -1, false)
		}
	}
	if filtering {
		return pruneToMatches(out, func(it app.Item) bool { return b.Selects(q, it) })
	}
	return out
}

// pruneToMatches keeps the rows of a whole tree (rows, every parent before
// its children) whose issue matches, or is an ancestor of one that does;
// an ancestor that does not match is context. A kept row has children when
// one of its children is kept.
func pruneToMatches(rows []listRow, matches func(app.Item) bool) []listRow {
	keep := make([]bool, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		keep[i] = keep[i] || matches(rows[i].Item)
		if keep[i] && rows[i].up >= 0 {
			keep[rows[i].up] = true
		}
	}
	at := make([]int, len(rows))
	var out []listRow
	for i, r := range rows {
		if !keep[i] {
			continue
		}
		if r.up >= 0 {
			r.up = at[r.up]
			out[r.up].children = true
		}
		r.children, r.context = false, !matches(r.Item)
		at[i] = len(out)
		out = append(out, r)
	}
	return out
}

// titleDeco is what a tree row draws around its title: the tree guides
// and fold marker, then the parent hint, before it; the sub-issue progress
// after it. A parent's title is bold and its progress green once every
// sub-issue is closed. A faint row (context for a filter's match) is muted
// whole.
type titleDeco struct {
	prefix, hint, progress  string
	parent, complete, faint bool
}

// treeDecos are rows' title decorations: none when no row nests or hints,
// so a flat list looks as before.
func (m Model) treeDecos(rows []listRow) []titleDeco {
	folds, decorated := false, false
	for _, r := range rows {
		folds = folds || r.children
		decorated = decorated || r.depth > 0 || r.Item.Parent != nil || r.Item.SubIssues.Total > 0
	}
	if !decorated {
		return nil
	}
	depthCap := -1
	if m.width < sidebarHidesBelow {
		depthCap = narrowTreeDepth
	}
	out := make([]titleDeco, len(rows))
	for i, r := range rows {
		depth := r.depth
		if depthCap >= 0 {
			depth = min(depth, depthCap)
		}
		d := titleDeco{prefix: treeGuides(rows, i, depth), parent: r.children, faint: r.context}
		if folds {
			switch {
			case m.collapsedRow(r):
				d.prefix += "▸ "
			case r.children:
				d.prefix += "▾ "
			case r.depth > 0:
				d.prefix += "─ "
			default:
				d.prefix += "  "
			}
		}
		if p := r.Item.Parent; p != nil && r.up < 0 {
			d.hint = parentHint(*p)
		}
		if s := r.Item.SubIssues; s.Total > 0 {
			d.progress, d.complete = s.String(), s.Completed == s.Total
		}
		out[i] = d
	}
	return out
}

// treeGuides draws the tree lines left of rows[i] for its last depth
// levels (depth is r.depth, or less when the tree is capped): "├─" or "└─"
// at its own level, as it has a later sibling or not, and "│ " or "  " at
// each ancestor's level, as that ancestor has a later sibling or not.
func treeGuides(rows []listRow, i, depth int) string {
	d := rows[i].depth
	var b strings.Builder
	for level := d - depth + 1; level <= d; level++ {
		more := false
		for _, r := range rows[i+1:] {
			if r.depth < level {
				break
			}
			if r.depth == level {
				more = true
				break
			}
		}
		switch {
		case level == d && more:
			b.WriteString("├─")
		case level == d:
			b.WriteString("└─")
		case more:
			b.WriteString("│ ")
		default:
			b.WriteString("  ")
		}
	}
	return b.String()
}

// parentHint is "↳ #<n>", naming a sub-issue's parent.
func parentHint(p app.IssueRef) string { return fmt.Sprintf("↳ #%d", p.Number) }

// listSide decides l/→ and h/← on the list's highlighted row. In the
// Issues tree l/→ expands a collapsed parent and h/← collapses an expanded
// one or, on an issue under a parent, collapses that parent and moves the
// highlight to it. With nothing to fold, l/→ crosses to the detail and h/←
// to the sidebar. While a filter is in use nothing folds, so that no match
// is hidden and clearing the filter restores the folds.
func (m Model) listSide(right bool) (sideMove, bool) {
	rows := m.listRows()
	if m.tab == tabIssues && !m.filtered() && len(rows) > 0 {
		r := rows[min(m.sel[m.tab], len(rows)-1)]
		collapsed := m.collapsedRow(r)
		switch {
		case right && collapsed:
			return sideMove{help: "expand", do: func(m *Model) { delete(m.collapsed, foldKey(r.Row)) }}, true
		case right:
		case r.children && !collapsed:
			return sideMove{help: "collapse", do: func(m *Model) { m.collapsed[foldKey(r.Row)] = true }}, true
		case r.up >= 0:
			return sideMove{help: "to parent", do: func(m *Model) {
				m.collapsed[foldKey(rows[r.up].Row)] = true
				m.sel[m.tab] = r.up
			}}, true
		}
	}
	if !right {
		return sideMove{help: "sidebar", do: func(m *Model) { m.focus = focusSidebar }}, true
	}
	if _, ok := m.highlighted(); ok {
		return sideMove{help: "detail", do: func(m *Model) { m.focus = focusDetail }}, true
	}
	return sideMove{}, false
}

// decorate is title with d around it, exactly w cells wide; the hint and
// progress are muted when styled. The decorations are kept while the title
// is truncated; when not even one cell of title would fit, the title and
// its prefix are truncated alone.
func decorate(title string, d titleDeco, w int, styled bool) string {
	hint, progress := d.hint, d.progress
	if hint != "" {
		hint += " "
	}
	if progress != "" {
		progress = " " + progress
	}
	room := w - ansi.StringWidth(d.prefix) - ansi.StringWidth(hint) - ansi.StringWidth(progress)
	if room < 1 {
		return pad(d.prefix+title, w)
	}
	title = ansi.Truncate(title, room, "…")
	fill := strings.Repeat(" ", room-ansi.StringWidth(title))
	prefix := d.prefix
	if styled {
		if g := strings.TrimRight(prefix, "▸▾ "); g != "" {
			prefix = muted.Render(g) + prefix[len(g):]
		}
		if d.hint != "" {
			hint = muted.Render(d.hint) + " "
		}
		if d.parent {
			title = heading.Render(title)
		}
		if d.progress != "" {
			style := muted
			if d.complete {
				style = theme.State("open")
			}
			progress = " " + style.Render(d.progress)
		}
	}
	return prefix + hint + title + progress + fill
}
