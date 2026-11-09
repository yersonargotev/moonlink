package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// The Issues tab is a tree: each issue nests under its parent issue when
// the parent is in the same list (the narrowed, scoped, filtered items),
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

// narrowTreeDepth is the deepest level indented below sidebarHidesBelow.
const narrowTreeDepth = 3

// listRow is a row of an item tab with its place in the tree; on the PRs
// tab every row is a root.
type listRow struct {
	today.Row
	depth    int  // 0 for a root
	children bool // it has children in the list
	up       int  // index in the rows of its parent, or -1 for a root
}

// foldKey names r's issue in Model.collapsed.
func foldKey(r today.Row) string {
	return r.Board.Ref() + " " + strings.ToLower(r.Item.Key())
}

// collapsedRow reports whether r is a collapsed parent.
func (m Model) collapsedRow(r listRow) bool { return r.children && m.collapsed[foldKey(r.Row)] }

// tree orders rows as the Issues tab's tree, leaving out the descendants
// of collapsed parents. An issue that no root reaches (a cycle of parents,
// which GitHub does not allow) is shown as a root, so none disappears.
func (m Model) tree(rows []today.Row) []listRow {
	index := make(map[string]int, len(rows))
	for i, r := range rows {
		index[strings.ToLower(r.Item.Key())] = i
	}
	children := map[int][]int{}
	var roots []int
	for i, r := range rows {
		if p := r.Item.Parent; p != nil {
			if j, ok := index[strings.ToLower(p.Key())]; ok && j != i {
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
		hidden = hidden || m.collapsed[foldKey(rows[i])]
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
	return out
}

// titleDeco is what a tree row draws around its title: the indent and
// fold marker, then the parent hint, before it; the sub-issue progress
// after it.
type titleDeco struct{ prefix, hint, progress string }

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
		d := titleDeco{prefix: strings.Repeat("  ", depth)}
		if folds {
			switch {
			case m.collapsedRow(r):
				d.prefix += "▸ "
			case r.children:
				d.prefix += "▾ "
			default:
				d.prefix += "  "
			}
		}
		if p := r.Item.Parent; p != nil && r.up < 0 {
			d.hint = parentHint(*p)
		}
		if s := r.Item.SubIssues; s.Total > 0 {
			d.progress = s.String()
		}
		out[i] = d
	}
	return out
}

// parentHint is "↳ #<n>", naming a sub-issue's parent.
func parentHint(p app.IssueRef) string { return fmt.Sprintf("↳ #%d", p.Number) }

// foldItem handles l/→ (expand) and h/← (collapse) on the Issues list's
// highlighted row.
func (m *Model) foldItem(expand bool) {
	rows := m.listRows()
	if len(rows) == 0 {
		return
	}
	i := min(m.sel[m.tab], len(rows)-1)
	r := rows[i]
	switch {
	case expand:
		if r.children {
			delete(m.collapsed, foldKey(r.Row))
		}
	case r.children && !m.collapsedRow(r):
		m.collapsed[foldKey(r.Row)] = true
	case r.up >= 0:
		m.collapsed[foldKey(rows[r.up].Row)] = true
		m.sel[m.tab] = r.up
	}
}

// listFoldKey is the fold key that acts on the Issues list's highlighted
// row, if any.
func (m Model) listFoldKey() (key.Binding, bool) {
	if m.tab != tabIssues || m.focus != focusList {
		return key.Binding{}, false
	}
	rows := m.listRows()
	if len(rows) == 0 {
		return key.Binding{}, false
	}
	r := rows[min(m.sel[m.tab], len(rows)-1)]
	switch {
	case m.collapsedRow(r):
		return m.keys.Expand, true
	case r.children:
		return m.keys.Collapse, true
	case r.up >= 0:
		return hint(m.keys.Collapse, "collapse parent"), true
	}
	return key.Binding{}, false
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
	if styled {
		if d.hint != "" {
			hint = muted.Render(d.hint) + " "
		}
		if d.progress != "" {
			progress = " " + muted.Render(d.progress)
		}
	}
	return d.prefix + hint + title + progress + fill
}
