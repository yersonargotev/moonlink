package tui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The smallest terminal the UI lays out in; below it the screen only says
// so (see tooSmall).
const (
	minWidth  = 60
	minHeight = 16
)

// tooSmall reports whether the terminal is below minWidth x minHeight.
func (m Model) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

// updateTooSmall handles msg while the terminal is too small: resizes and
// quit go through, and every other key and mouse event is dropped, so
// nothing acts on an item the user cannot see.
func (m Model) updateTooSmall(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if key.Matches(msg, m.keys.Quit) {
			return m, tea.Quit, true
		}
		return m, nil, true
	case tea.MouseMsg, tea.PasteMsg:
		return m, nil, true
	}
	return m, nil, false
}

// viewTooSmall is the whole screen while the terminal is too small.
func (m Model) viewTooSmall() string {
	text := fmt.Sprintf("Terminal too small: %dx%d (need %dx%d)", m.width, m.height, minWidth, minHeight)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, ansi.Wrap(text, max(m.width, 1), " "))
}

// detailHeight is the height of the detail pane under an item list,
// borders included, in a body of height rows: 9, less in a short
// terminal, never under 5.
func detailHeight(body int) int { return max(5, min(9, body-12)) }

// detailHeight is the current detail pane's height.
func (m Model) detailHeight() int { return detailHeight(m.bodyHeight()) }

// listHeight is the list pane's height, borders included, in a body of
// height rows; the detail pane takes the rest.
func listHeight(body int) int { return body - detailHeight(body) }

// sidebarOnScreen is the sidebar's on-screen width: 0 while it is hidden, in a
// terminal narrower than sidebarHidesBelow with the focus elsewhere.
func (m Model) sidebarOnScreen() int {
	if m.width < sidebarHidesBelow && m.focus != focusSidebar {
		return 0
	}
	return sidebarWidth
}

// minTitleWidth is the narrowest title a list row keeps before it hides
// optional columns.
const minTitleWidth = 20

// column is an optional list column right of the title.
type column struct {
	w    int  // natural width: the widest value, up to the column's cap
	min  int  // width it may shrink to (truncated with …); w when it cannot shrink
	drop int  // order in which it is hidden when the row does not fit: 1 first, 0 never
	last bool // shrinks only once no column is left to hide
}

// fitColumns lays cols out right of the title in avail cells (what the
// row leaves after its fixed prefix), each column after a two-cell gap. It
// returns each column's width, -1 for a hidden one, and the title's width.
// A column of width 0 is hidden. Columns are hidden in drop order until a
// title of minTitleWidth fits; before each drop, shrinkable columns give
// up to w-min cells, and the last ones do once nothing is left to hide.
// If nothing fits, the title gets what is left.
func fitColumns(avail int, cols []column) (widths []int, title int) {
	hidden := make([]bool, len(cols))
	for i, c := range cols {
		hidden[i] = c.w == 0
	}
	widths = make([]int, len(cols))
	for {
		used := 0
		for i, c := range cols {
			widths[i] = -1
			if !hidden[i] {
				widths[i] = c.w
				used += c.w + 2
			}
		}
		deficit := minTitleWidth - (avail - used)
		shrink := func(last bool) {
			for i, c := range cols {
				if cut := min(deficit, widths[i]-c.min); !hidden[i] && c.last == last && cut > 0 {
					widths[i] -= cut
					deficit -= cut
					used -= cut
				}
			}
		}
		shrink(false)
		next := -1 // the shown column hidden next
		for i, c := range cols {
			if !hidden[i] && c.drop > 0 && (next < 0 || c.drop < cols[next].drop) {
				next = i
			}
		}
		if next < 0 {
			shrink(true)
		}
		if deficit <= 0 || next < 0 {
			return widths, max(avail-used, 1) // under minTitleWidth only when nothing is left to hide
		}
		hidden[next] = true
	}
}

// allSame reports whether every value is v[0] (or there are none).
func allSame(values []string) bool {
	for _, v := range values {
		if v != values[0] {
			return false
		}
	}
	return true
}
