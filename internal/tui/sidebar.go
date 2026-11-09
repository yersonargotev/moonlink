package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/board"
)

// The sidebar is a tree: owner headings (not selectable), the pinned
// projects under them, and under an expanded project its project
// repositories (board.ProjectRepos of its board in the snapshot), each with
// its item count. A project with at most one project repository has no
// children and no fold marker. Only the current project starts expanded.
//
// j/k move the cursor (›) over projects and project repositories; l/→
// expands the highlighted project and h/← collapses it, or on a project
// repository climbs to its project. enter (or a click) on a project makes
// it current (●), expands it, and clears the narrowing; on a project
// repository it makes that project current narrowed to the repository
// (also ●), so every list shows only that repository's items (Model.query)
// and the list heading reads "<project> › <repo>". The narrowing outlives
// refreshes until its repository has no items left (revalidateNarrowing);
// `n` proposes it as the new issue's repository, and `y` on a project
// repository copies the repository's URL.

// node is a selectable sidebar entry: a pinned project, or one of its
// project repositories when repo is set.
type node struct {
	pin  int    // index in Model.pins
	repo string // "" for the project itself
}

// projectRepos are the children of pin i in the tree: its project
// repositories, or none when it has at most one or no board yet.
func (m Model) projectRepos(i int) []board.ProjectRepo {
	b, ok := m.snap.Board(m.pins[i].Ref())
	if !ok {
		return nil
	}
	if repos := b.ProjectRepos(); len(repos) > 1 {
		return repos
	}
	return nil
}

// nodes are the sidebar's selectable entries in display order.
func (m Model) nodes() []node {
	var out []node
	for i, p := range m.pins {
		out = append(out, node{pin: i})
		if m.expanded[p.Ref()] {
			for _, r := range m.projectRepos(i) {
				out = append(out, node{pin: i, repo: r.Repo})
			}
		}
	}
	return out
}

// cursorIndex is the cursor's index in nodes: its node, else (a repository
// that is gone or folded away) its project.
func (m Model) cursorIndex(nodes []node) int {
	for i, n := range nodes {
		if n == m.cursor {
			return i
		}
	}
	for i, n := range nodes {
		if n.pin == m.cursor.pin && n.repo == "" {
			return i
		}
	}
	return 0
}

// moveCursor moves the sidebar cursor by step nodes, stopping at the ends.
func (m *Model) moveCursor(step int) {
	nodes := m.nodes()
	if len(nodes) == 0 {
		return
	}
	m.cursor = nodes[max(min(m.cursorIndex(nodes)+step, len(nodes)-1), 0)]
}

// selectNode makes n's project current, narrowed to n's repository if it
// has one; selecting a project also expands it.
func (m *Model) selectNode(n node) {
	m.cursor, m.current, m.narrow = n, n.pin, n.repo
	if n.repo == "" {
		m.expanded[m.pins[n.pin].Ref()] = true
	}
	m.sel = [3]int{}
	m.syncBoard()
}

// revalidateNarrowing runs after a refresh: the narrowing is kept while
// its project repository still has items in the current board, and
// otherwise dropped, back to the whole project. A cursor on a project
// repository that is no longer in the tree moves to its project.
func (m *Model) revalidateNarrowing() {
	if m.narrow != "" && m.board != nil &&
		!slices.ContainsFunc(m.board.ProjectRepos(), func(r board.ProjectRepo) bool { return strings.EqualFold(r.Repo, m.narrow) }) {
		m.narrow, m.sel = "", [3]int{}
	}
	if m.cursor.repo != "" && !slices.Contains(m.nodes(), m.cursor) {
		m.cursor.repo = ""
	}
}

// fold handles l/→ (expand) and h/← (collapse, or climb from a project
// repository) on the sidebar cursor.
func (m *Model) fold(expand bool) {
	if len(m.pins) == 0 {
		return
	}
	n := m.cursor
	if n.repo != "" {
		if !expand {
			m.cursor = node{pin: n.pin}
		}
		return
	}
	if len(m.projectRepos(n.pin)) > 0 {
		m.expanded[m.pins[n.pin].Ref()] = expand
	}
}

// sidebarFoldKey is the fold key that acts on the sidebar cursor, if any.
func (m Model) sidebarFoldKey() (key.Binding, bool) {
	n := m.cursor
	switch {
	case len(m.pins) == 0:
		return key.Binding{}, false
	case n.repo != "":
		return hint(m.keys.Collapse, "up"), true
	case len(m.projectRepos(n.pin)) == 0:
		return key.Binding{}, false
	case m.expanded[m.pins[n.pin].Ref()]:
		return m.keys.Collapse, true
	}
	return m.keys.Expand, true
}

// sidebarLines are the sidebar's lines, truncated to width, and for each
// line its index in nodes(), or -1 for headings and help text. A project
// line is the cursor mark, the current mark, the fold marker (▾ expanded,
// ▸ collapsed, blank without children), then "<title> #<number>". A
// project repository line is the cursor mark, the narrowing mark, a
// four-cell indent (two past the project's title), then the repository
// (without its owner when that is the project's owner, whose heading is
// above) with its item count right-aligned.
func (m Model) sidebarLines(width int) (lines []string, nodeOf []int) {
	add := func(s string, n int) {
		lines = append(lines, s)
		nodeOf = append(nodeOf, n)
	}
	add(heading.Render("Projects"), -1)
	switch {
	case m.cfgErr != nil:
		add(muted.Render("Config error; run moonlink doctor"), -1)
	case m.noCfg:
		for _, l := range []string{muted.Render("No config file."), muted.Render("Create it with:"), "moonlink init"} {
			add(l, -1)
		}
	case len(m.pins) == 0:
		for _, l := range []string{muted.Render("No pinned projects."), muted.Render("Pin one with:"), "moonlink project pin", "  <owner>/<number>"} {
			add(l, -1)
		}
	}
	marks := func(n node) []rune {
		mark := []rune("  ")
		if n == m.cursor {
			mark[0] = '›'
		}
		if n.pin == m.current && (n.repo == "" || n.repo == m.narrow) {
			mark[1] = '●'
		}
		return mark
	}
	for i, n := range m.nodes() {
		p := m.pins[n.pin]
		if n.repo == "" {
			if n.pin == 0 || !strings.EqualFold(p.Owner, m.pins[n.pin-1].Owner) {
				add(heading.Render(m.text(p.Owner)), -1)
			}
			fold := ' '
			if len(m.projectRepos(n.pin)) > 0 {
				fold = '▸'
				if m.expanded[p.Ref()] {
					fold = '▾'
				}
			}
			label := strings.TrimSpace(fmt.Sprintf("%s #%d", m.text(p.Title), p.Number))
			add(ansi.Truncate(string(marks(n))+string(fold)+" "+label, width, "…"), i)
			continue
		}
		count := 0
		for _, r := range m.projectRepos(n.pin) {
			if r.Repo == n.repo {
				count = r.Items
			}
		}
		name := n.repo
		if owner, rest, ok := strings.Cut(n.repo, "/"); ok && strings.EqualFold(owner, p.Owner) {
			name = rest // the owner heading above already names it
		}
		prefix, tail := string(marks(n))+"    ", fmt.Sprintf(" %d", count)
		add(prefix+pad(m.text(name), max(width-len([]rune(prefix))-len(tail), 1))+tail, i)
	}
	return lines, nodeOf
}

// nodeAt is the node on sidebar content line line, if any.
func (m Model) nodeAt(line int) (node, bool) {
	_, nodeOf := m.sidebarLines(sidebarWidth - 4)
	if line < 0 || line >= len(nodeOf) || nodeOf[line] < 0 {
		return node{}, false
	}
	return m.nodes()[nodeOf[line]], true
}

// sidebarText drops sidebarLines' node indexes.
func sidebarText(lines []string, _ []int) []string { return lines }
