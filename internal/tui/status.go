package tui

import (
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
)

// statusPicker is the open Status picker (`s`): the project's Status
// options for one item, shown in place of the detail pane. It carries its
// own board so any view (an item tab, Today) can open it for an item of any
// loaded project.
type statusPicker struct {
	board  board.Board
	item   app.Item
	cursor int
}

// statusSetMsg reports the outcome of setting item (as it was before) to
// opt on project ref.
type statusSetMsg struct {
	ref  string
	item app.Item
	opt  app.StatusOption
	err  error
}

// openStatusPicker opens the picker for it on b, highlighting its current
// Status.
func (m Model) openStatusPicker(b board.Board, it app.Item) Model {
	if b.Status.ID == "" || len(b.Status.Options) == 0 {
		m.status = "Project " + b.Ref() + " has no Status field"
		return m
	}
	cursor := max(slices.IndexFunc(b.Status.Options, func(o app.StatusOption) bool {
		return strings.EqualFold(o.Name, it.Status)
	}), 0)
	m.picker = &statusPicker{board: b, item: it, cursor: cursor}
	return m
}

// updatePicker handles keys while the picker is open: j/k move, enter sets
// the highlighted Status, esc closes, ctrl+c still quits.
func (m Model) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := *m.picker
	opts := p.board.Status.Options
	switch {
	case msg.String() == "ctrl+c":
		return m, tea.Quit
	case key.Matches(msg, m.keys.Clear):
		m.picker = nil
	case key.Matches(msg, m.keys.Up):
		p.cursor = max(p.cursor-1, 0)
		m.picker = &p
	case key.Matches(msg, m.keys.Down):
		p.cursor = min(p.cursor+1, len(opts)-1)
		m.picker = &p
	case key.Matches(msg, m.keys.Select):
		m.picker = nil
		opt := opts[p.cursor]
		if strings.EqualFold(opt.Name, p.item.Status) {
			return m, nil
		}
		return m.setStatus(p.board, p.item, opt)
	}
	return m, nil
}

// setStatus shows it with opt at once and sets it on GitHub; statusSetMsg
// confirms or reverts.
func (m Model) setStatus(b board.Board, it app.Item, opt app.StatusOption) (Model, tea.Cmd) {
	m.applyStatus(b.Ref(), it.ID, opt)
	m.status = "Setting " + it.Key() + " to " + opt.Name + "…"
	a := m.app
	return m, func() tea.Msg {
		err := board.SetStatus(context.Background(), a, b, it, opt)
		return statusSetMsg{ref: b.Ref(), item: it, opt: opt, err: err}
	}
}

func (m *Model) statusSet(msg statusSetMsg) {
	if msg.err != nil {
		m.applyStatus(msg.ref, msg.item.ID, app.StatusOption{ID: msg.item.StatusOptionID, Name: msg.item.Status})
		m.status = "Error: " + msg.err.Error()
		return
	}
	m.status = "Set " + msg.item.Key() + " to " + msg.opt.Name
}

// applyStatus shows item itemID of project ref with opt in every loaded
// board of that project: the current board and Today's, which regroups.
func (m *Model) applyStatus(ref, itemID string, opt app.StatusOption) {
	if m.board != nil && m.board.Ref() == ref {
		b := m.board.WithStatus(itemID, opt)
		m.board = &b
	}
	if m.today != nil {
		t := todayBoards{boards: slices.Clone(m.today.boards), errs: m.today.errs}
		for i, b := range t.boards {
			if b.Ref() == ref {
				t.boards[i] = b.WithStatus(itemID, opt)
			}
		}
		m.today = &t
	}
}

// viewPicker renders the picker's options, scrolled to keep the cursor in
// view, marking the item's current Status.
func (m Model) viewPicker(width int) string {
	p := m.picker
	lines := []string{heading.Render(ansi.Truncate("Set status · "+p.item.Key()+" "+p.item.Title, width, "…"))}
	opts := p.board.Status.Options
	visible := detailHeight - 3
	start := max(p.cursor-visible+1, 0)
	for i := start; i < min(start+visible, len(opts)); i++ {
		o := opts[i]
		line := "  " + o.Name
		if i == p.cursor {
			line = selectedRow.Render("› " + o.Name)
		}
		if strings.EqualFold(o.Name, p.item.Status) {
			line += muted.Render(" (current)")
		}
		lines = append(lines, ansi.Truncate(line, width, "…"))
	}
	return strings.Join(lines, "\n")
}
