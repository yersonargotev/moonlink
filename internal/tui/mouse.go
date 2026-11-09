package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// mouseHelp is the mouse line of the `?` help.
const mouseHelp = `Mouse: click a tab, project, or row to select it;
the wheel moves through the pane under the pointer.
Shift-drag (Option-drag in some macOS terminals) selects text.`

// updateMouse handles a left click or a wheel turn. Clicking a tab opens
// it; clicking a sidebar project makes it current; clicking a list row
// highlights it; clicking a pane focuses it. The wheel moves the sidebar
// cursor or the list highlight under the pointer, or scrolls the detail
// without focusing it. While a form, picker,
// composer, filter, or the help is open, the mouse is ignored.
func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.composing || m.picker != nil || m.form != nil || m.linking != nil || m.filtering || m.help.ShowAll {
		return m, nil
	}
	mouse := msg.Mouse()
	top := lipgloss.Height(m.viewTabs())
	height := m.bodyHeight()
	x, y := mouse.X, mouse.Y-top // y is now relative to the panes
	if mouse.Y < top {
		if t, ok := tabAt(x); ok && isClick(msg) {
			m.tab = t
		}
		return m, nil
	}
	if y >= height {
		return m, nil
	}
	inSidebar := x < m.sidebarOnScreen()
	inList := !inSidebar && m.listTab() && y < listHeight(height)

	if _, ok := msg.(tea.MouseWheelMsg); ok {
		step := 0
		switch mouse.Button {
		case tea.MouseWheelUp:
			step = -1
		case tea.MouseWheelDown:
			step = 1
		}
		switch {
		case inSidebar:
			m.cursor = max(min(m.cursor+step, len(m.pins)-1), 0)
		case inList:
			m.sel[m.tab] = max(min(m.sel[m.tab]+step, len(m.rows())-1), 0)
		case m.listTab() && m.copying == nil:
			m.scrollDetail(step)
		}
		return m, nil
	}
	if !isClick(msg) {
		return m, nil
	}
	line := y - 1 // inside the top border
	switch {
	case inSidebar:
		m.focus = focusSidebar
		if i := m.pinAtLine(line); i >= 0 {
			m.cursor, m.current = i, i
			m.sel = [3]int{}
			m.syncBoard()
		}
	case inList:
		m.focus = focusList
		inner := m.listWidth() - 4
		c := m.listContent(inner)
		lines, start := m.window(c, listHeight(height), inner)
		if b := start + line - len(lines); line >= len(lines) && b < len(c.body) && c.rowOf[b] >= 0 {
			m.sel[m.tab] = c.rowOf[b]
		}
	case m.listTab():
		if _, ok := m.highlighted(); ok {
			m.focus = focusDetail
		}
	}
	return m, nil
}

func isClick(msg tea.MouseMsg) bool {
	c, ok := msg.(tea.MouseClickMsg)
	return ok && c.Button == tea.MouseLeft
}

// tabAt is the tab whose label covers column x of the tab bar (see
// viewTabs: a leading space, then each label padded to its title plus 4).
func tabAt(x int) (tab, bool) {
	left := 1
	for i, t := range tabs {
		w := len(t.title) + 4
		if x >= left && x < left+w {
			return tab(i), true
		}
		left += w
	}
	return 0, false
}

// pinAtLine is the pin on sidebar content line line (see sidebarLines),
// or -1 for headings and blank lines.
func (m Model) pinAtLine(line int) int {
	n := 1 // "Projects"
	for i, p := range m.pins {
		if i == 0 || !strings.EqualFold(p.Owner, m.pins[i-1].Owner) {
			n++ // owner heading
		}
		if n == line {
			return i
		}
		n++
	}
	return -1
}
