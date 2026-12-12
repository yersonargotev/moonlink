package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
)

// The sidebar starts with My work, whenever there is a config: enter on
// it makes it current, so Issues and PRs list the open My work items of
// every profile (Model.workRows). Then it is a tree: owner headings (not selectable), the pinned
// projects under them, and under an expanded project its project
// repositories (board.ProjectRepos of its board in the snapshot), each with
// its item count. A project with at most one project repository has no
// children and no fold marker. Only the current project starts expanded.
// Then a Repositories section lists the pinned repositories under owner
// headings; enter on one makes it current, so Issues and PRs list its
// open items (its board in the snapshot), and Today is left as it is.
//
// j/k move the cursor (›) over projects and project repositories; l/→
// expands the highlighted project and h/← collapses it, or on a project
// repository climbs to its project. enter (or a click) on a project makes
// it current, expands it, and clears the narrowing; on a project
// repository it makes that project current narrowed to the repository
// so Issues and PRs show only that repository's items
// (Model.query), as do the project's rows in Today (other projects' rows
// stay whole), and the list heading reads "<project> › <repo>". The
// narrowing outlives refreshes until its repository has no items left or
// is the project's only one (revalidateNarrowing);
// `n` proposes it as the new issue's repository, and `y` on a project
// repository copies the repository's URL.

// nodeKind is what a sidebar node stands for.
type nodeKind int

const (
	nodeProject     nodeKind = iota // a pinned project; the zero node is the first pin's
	nodeProjectRepo                 // one of a pinned project's project repositories
	nodeRepo                        // a pinned repository
	nodeMyWork                      // My work, the first entry
)

// node is a selectable sidebar entry of some kind. count is a project's
// number of project repositories in the tree (0 when it has no children),
// or a project repository's number of items; it is not part of a node's
// identity (see is).
type node struct {
	kind  nodeKind
	pin   int    // index in Model.pins of the project, or of the project repository's project; -1 for nodeRepo and nodeMyWork
	repo  string // the project repository, for nodeProjectRepo, or the pinned repository, for nodeRepo
	count int
}

// projectNode is the node of pin i.
func projectNode(i int) node { return node{kind: nodeProject, pin: i} }

// is reports whether n and o are the same entry.
func (n node) is(o node) bool { return n.kind == o.kind && n.pin == o.pin && sameRepo(n.repo, o.repo) }

// sameRepo reports whether a and b name the same repository: GitHub
// compares "<owner>/<name>" case-insensitively.
func sameRepo(a, b string) bool { return strings.EqualFold(a, b) }

// projectRepos are the children of pin i in the tree: its project
// repositories, or none when it has at most one or no board yet.
func (m Model) projectRepos(i int) []board.ProjectRepo {
	b, ok := m.replay.Snapshot().Board(m.pins[i].Ref())
	if !ok {
		return nil
	}
	if repos := b.ProjectRepos(); len(repos) > 1 {
		return repos
	}
	return nil
}

// myWorkNode is the node of My work.
func myWorkNode() node { return node{kind: nodeMyWork, pin: -1} }

// nodes are the sidebar's selectable entries in display order: My work
// (when there is a config to search it with), the pinned projects with
// their expanded project repositories, then the pinned repositories.
func (m Model) nodes() []node {
	var out []node
	if m.canRefresh() {
		out = append(out, myWorkNode())
	}
	for i, p := range m.pins {
		repos := m.projectRepos(i)
		out = append(out, node{kind: nodeProject, pin: i, count: len(repos)})
		if m.expanded[p.Ref()] {
			for _, r := range repos {
				out = append(out, node{kind: nodeProjectRepo, pin: i, repo: r.Repo, count: r.Items})
			}
		}
	}
	for _, r := range m.repos {
		out = append(out, repoNode(r.Repo()))
	}
	return out
}

// repoNode is the node of pinned repository repo.
func repoNode(repo string) node { return node{kind: nodeRepo, pin: -1, repo: repo} }

// cursorIndex is the cursor's index in nodes: its node, else (a repository
// that is gone or folded away) its project.
func (m Model) cursorIndex(nodes []node) int {
	if i := slices.IndexFunc(nodes, m.cursor.is); i >= 0 {
		return i
	}
	if i := slices.IndexFunc(nodes, projectNode(m.cursor.pin).is); i >= 0 {
		return i
	}
	return 0
}

// cursorNode is the node under the sidebar cursor, or the zero node when
// the sidebar has none.
func (m Model) cursorNode() node {
	nodes := m.nodes()
	if len(nodes) == 0 {
		return node{}
	}
	return nodes[m.cursorIndex(nodes)]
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
// has one, or n's pinned repository, or My work; selecting a project also
// expands it.
func (m *Model) selectNode(n node) {
	m.cursor, m.current, m.narrow, m.currentRepo, m.myWork = n, n.pin, n.repo, "", false
	switch n.kind {
	case nodeMyWork:
		m.myWork = true
	case nodeProject:
		m.expanded[m.pins[n.pin].Ref()] = true
	case nodeRepo:
		m.narrow, m.currentRepo = "", n.repo
	}
	m.sel = [3]int{}
	m.syncBoard()
}

// isCurrent reports whether n is what the lists show: the current project,
// the project repository it is narrowed to, or the current pinned
// repository, or My work.
func (m Model) isCurrent(n node) bool {
	switch n.kind {
	case nodeMyWork:
		return m.myWork
	case nodeRepo:
		return sameRepo(n.repo, m.currentRepo) && m.currentRepo != ""
	case nodeProjectRepo:
		return n.pin == m.current && sameRepo(n.repo, m.narrow)
	}
	return n.pin == m.current
}

// revalidateNarrowing runs after a refresh: the narrowing is kept while
// its repository is still one of the current project's project
// repositories in the tree, and otherwise dropped, back to the whole
// project. So it is dropped too when the project has at most one project
// repository left, where narrowing would show the whole project anyway. A
// cursor on a project repository that is no longer in the tree moves to
// its project.
func (m *Model) revalidateNarrowing() {
	if m.narrow != "" && m.board != nil &&
		!slices.ContainsFunc(m.projectRepos(m.current), func(r board.ProjectRepo) bool { return sameRepo(r.Repo, m.narrow) }) {
		m.narrow, m.sel = "", [3]int{}
	}
	if m.cursor.kind == nodeProjectRepo && !slices.ContainsFunc(m.nodes(), m.cursor.is) {
		m.cursor = projectNode(m.cursor.pin)
	}
}

// sideMove is what l/→ or h/← does where it acts, and help, its
// description in the footer.
type sideMove struct {
	help string
	do   func(*Model)
}

// side decides what l/→ (right) or h/← does in the focused pane. Each
// first folds what is under the cursor and, with nothing to fold, crosses
// to the next pane: l/→ inwards (sidebar, list, detail), h/← back out.
func (m Model) side(right bool) (sideMove, bool) {
	switch {
	case m.focus == focusSidebar:
		return m.sidebarSide(right)
	case m.focus == focusList:
		return m.listSide(right)
	case !right:
		return sideMove{help: "list", do: func(m *Model) { m.focus = focusList }}, true
	}
	return sideMove{}, false
}

// moveSide handles l/→ (right) and h/←.
func (m *Model) moveSide(right bool) {
	if s, ok := m.side(right); ok {
		s.do(m)
	}
}

// sideKeys are the footer's l/→ and h/← where they act, named by their
// arrow alone to leave room for the item actions. The keys themselves run
// the same decision, so the footer cannot drift from what they do.
func (m Model) sideKeys() []key.Binding {
	var keys []key.Binding
	for _, right := range []bool{true, false} {
		if s, ok := m.side(right); ok {
			k, arrow := m.keys.Left, "←"
			if right {
				k, arrow = m.keys.Right, "→"
			}
			keys = append(keys, key.NewBinding(key.WithKeys(k.Keys()...), key.WithHelp(arrow, s.help)))
		}
	}
	return keys
}

// sidebarSide decides l/→ and h/← on the sidebar cursor. l/→ expands a
// collapsed project with children, and otherwise crosses to the list,
// selecting the node as enter does unless it is already what the lists
// show. h/← collapses an expanded project or, on a project repository,
// climbs to its project.
func (m Model) sidebarSide(right bool) (sideMove, bool) {
	nodes := m.nodes()
	if len(nodes) == 0 {
		return sideMove{}, false
	}
	n := nodes[m.cursorIndex(nodes)]
	folds := n.kind == nodeProject && n.count > 0
	ref := ""
	if folds {
		ref = m.pins[n.pin].Ref()
	}
	switch {
	case right && folds && !m.expanded[ref]:
		return sideMove{help: "expand", do: func(m *Model) { m.expanded[ref] = true }}, true
	case right:
		return sideMove{help: "list", do: func(m *Model) {
			if !m.isCurrent(n) || n.kind == nodeProject && m.narrow != "" {
				m.selectNode(n)
			}
			m.focus = focusList
		}}, true
	case n.kind == nodeProjectRepo:
		return sideMove{help: "up", do: func(m *Model) { m.cursor = projectNode(n.pin) }}, true
	case folds && m.expanded[ref]:
		return sideMove{help: "collapse", do: func(m *Model) { m.expanded[ref] = false }}, true
	}
	return sideMove{}, false
}

// sidebarLines are the sidebar's lines, truncated to width, and for each
// line its index in nodes(), or -1 for headings and help text. The first
// line is My work, when there is one, then a blank line. A project
// line is the cursor mark, the fold marker (▾ expanded,
// ▸ collapsed, blank without children), then "<title> #<number>". A
// project repository line is the cursor mark, a four-cell tree guide
// under the fold marker ("├── ", or "└── " for the project's last
// repository; muted unless the line is highlighted), then the repository
// (without its owner when that is the project's owner, whose heading is
// above) with its item count right-aligned. After the projects, a
// "Repositories" heading, then each pinned repository's owner heading and
// the repositories named without their owner, aligned with project
// titles. A background marks the current project and narrowed
// repository, or the current pinned repository, with blue for the
// focused cursor.
func (m Model) sidebarLines(width int) (lines []string, nodeOf []int) {
	add := func(s string, n int) {
		lines = append(lines, s)
		nodeOf = append(nodeOf, n)
	}
	projects := func() {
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
	}
	nodes := m.nodes()
	if len(nodes) == 0 || nodes[0].kind != nodeMyWork {
		projects()
	}
	cursor := m.cursorIndex(nodes)
	sidebarFocused := m.visibleFocus() == focusSidebar
	lastOwner := ""
	for i, n := range nodes {
		var p config.Pin
		if n.kind == nodeProject || n.kind == nodeProjectRepo {
			p = m.pins[n.pin]
		}
		prefix := "  "
		if i == cursor {
			prefix = "› "
		}
		var line string
		switch n.kind {
		case nodeMyWork:
			line = ansi.Truncate(prefix+"My work", width, "…")
		case nodeProject:
			if n.pin == 0 || !strings.EqualFold(p.Owner, m.pins[n.pin-1].Owner) {
				add(heading.Render(m.text(p.Owner)), -1)
			}
			fold := ' '
			if n.count > 0 {
				fold = '▸'
				if m.expanded[p.Ref()] {
					fold = '▾'
				}
			}
			label := strings.TrimSpace(fmt.Sprintf("%s #%d", m.text(p.Title), p.Number))
			line = ansi.Truncate(prefix+string(fold)+" "+label, width, "…")
		case nodeProjectRepo:
			name := n.repo
			if owner, rest, ok := strings.Cut(n.repo, "/"); ok && strings.EqualFold(owner, p.Owner) {
				name = rest // the owner heading above already names it
			}
			guide := "├──"
			if i == len(nodes)-1 || nodes[i+1].kind != nodeProjectRepo {
				guide = "└──"
			}
			tail := fmt.Sprintf(" %d", n.count)
			line = prefix + guide + " " + pad(m.text(name), max(width-6-len(tail), 1)) + tail
			if i != cursor && !m.isCurrent(n) {
				line = prefix + muted.Render(guide) + line[len(prefix)+len(guide):]
			}
		case nodeRepo:
			owner, name, _ := strings.Cut(n.repo, "/")
			if i == 0 || nodes[i-1].kind != nodeRepo {
				add("", -1)
				add(heading.Render("Repositories"), -1)
				lastOwner = ""
			}
			if lastOwner == "" || !strings.EqualFold(owner, lastOwner) {
				add(heading.Render(m.text(owner)), -1)
				lastOwner = owner
			}
			line = ansi.Truncate(prefix+"  "+m.text(name), width, "…")
		}
		current := m.isCurrent(n)
		switch {
		case i == cursor && sidebarFocused:
			line = activeRow.Bold(current).Width(width).Render(line)
		case current:
			line = selectedRow.Bold(true).Width(width).Render(line)
		}
		add(line, i)
		if n.kind == nodeMyWork {
			add("", -1)
			projects()
		}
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
