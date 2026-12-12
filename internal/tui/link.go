package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/board"
)

// linkPicker is the repository picker `L` opens over the main pane for the
// current project: the repositories already linked, then the rest of the
// project owner's, filtered by what is typed. enter links the highlighted repository,
// or asks to unlink it when it is linked (y confirms); esc closes.
type linkPicker struct {
	board   board.Board // the project, as it was when the picker opened
	repos   []string    // owner's repositories, from board.Repositories
	loading bool
	err     error
	filter  textinput.Model
	cursor  int    // index in shown()
	confirm string // linked repository waiting for y to unlink it
}

// reposMsg delivers the owner's repositories for the picker of project ref.
type reposMsg struct {
	ref   string
	repos []string
	err   error
}

// linkedMsg reports the outcome of linking (or unlinking) repo on project
// ref.
type linkedMsg struct {
	edit int // the local edit showing the change
	ref  string
	repo string
	link bool
	err  error
}

func (m Model) openLinkPicker() (tea.Model, tea.Cmd) {
	if m.board == nil || m.board.Repo != nil {
		m.showOutcome("Select a project first")
		return m, nil
	}
	p := &linkPicker{board: *m.board, loading: true, filter: newTextInput()}
	p.filter.Prompt = "/ "
	p.filter.Placeholder = "filter repositories"
	m.linking = p
	a, b := m.app, *m.board
	return m, tea.Batch(p.filter.Focus(), func() tea.Msg {
		repos, err := board.Repositories(context.Background(), a, b)
		return reposMsg{ref: b.Ref(), repos: repos, err: err}
	})
}

func (m Model) gotRepos(msg reposMsg) Model {
	if m.linking == nil || m.linking.board.Ref() != msg.ref {
		return m
	}
	p := *m.linking
	p.loading, p.repos, p.err = false, msg.repos, msg.err
	m.linking = &p
	return m
}

// linkBoard is the picker's project as the views show it now, so the marks
// include links still in flight.
func (m Model) linkBoard() board.Board {
	if b, ok := m.replay.Snapshot().Board(m.linking.board.Ref()); ok {
		return b
	}
	return m.linking.board
}

// shown is the picker's repositories matching the filter: the linked ones
// first, then the rest of the owner's, each group sorted (as Linked and
// board.Repositories are).
func (m Model) shown() []string {
	b := m.linkBoard()
	repos := slices.Clone(b.Linked)
	for _, r := range m.linking.repos {
		if !b.IsLinked(r) {
			repos = append(repos, r)
		}
	}
	text := strings.ToLower(strings.TrimSpace(m.linking.filter.Value()))
	return slices.DeleteFunc(repos, func(r string) bool { return !strings.Contains(strings.ToLower(r), text) })
}

// updateLinkPicker handles keys while the picker is open: typing filters,
// ↑/↓ move, enter links or asks to unlink, esc closes, ctrl+c still quits.
func (m Model) updateLinkPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := *m.linking
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if p.confirm != "" {
		switch msg.String() {
		case "y":
			m.linking = nil
			return m.relink(p.board, p.confirm, false)
		case "n", "esc":
			p.confirm = ""
			m.linking = &p
		}
		return m, nil
	}
	shown := m.shown()
	switch msg.String() {
	case "esc":
		m.linking = nil
		return m, nil
	case "up", "ctrl+p":
		p.cursor = max(p.cursor-1, 0)
	case "down", "ctrl+n":
		p.cursor = max(min(p.cursor+1, len(shown)-1), 0)
	case "enter":
		if p.cursor >= len(shown) {
			return m, nil
		}
		repo := shown[p.cursor]
		if m.linkBoard().IsLinked(repo) {
			p.confirm = repo
			m.linking = &p
			return m, nil
		}
		m.linking = nil
		return m.relink(p.board, repo, true)
	default:
		before := p.filter.Value()
		var cmd tea.Cmd
		p.filter, cmd = p.filter.Update(msg)
		if p.filter.Value() != before {
			p.cursor = 0
		}
		m.linking = &p
		return m, cmd
	}
	m.linking = &p
	return m, nil
}

// relink shows repo linked (or unlinked) on b at once and makes the change
// on GitHub; linkedMsg confirms or reverts.
func (m Model) relink(b board.Board, repo string, link bool) (Model, tea.Cmd) {
	id := m.addEdit(b.Ref(), func(b board.Board) board.Board { return b.WithLinked(repo, link) })
	m.relinking++
	verb, prep := "Linking ", " to "
	if !link {
		verb, prep = "Unlinking ", " from "
	}
	m.showInFlight(verb + repo + prep + b.Ref())
	a := m.app
	return m, func() tea.Msg {
		relink := board.Link
		if !link {
			relink = board.Unlink
		}
		_, err := relink(context.Background(), a, b, repo)
		return linkedMsg{edit: id, ref: b.Ref(), repo: repo, link: link, err: err}
	}
}

func (m Model) linked(msg linkedMsg) Model {
	m.relinking--
	m.settleEdit(msg.edit, msg.err == nil) // a failure drops the edit, reverting it
	switch {
	case msg.err != nil && msg.link:
		m.showError(fmt.Sprintf("Could not link %s to %s: %v", msg.repo, msg.ref, msg.err))
	case msg.err != nil:
		m.showError(fmt.Sprintf("Could not unlink %s from %s: %v", msg.repo, msg.ref, msg.err))
	case msg.link:
		m.showOutcome("Linked " + msg.repo + " to " + msg.ref)
	default:
		m.showOutcome("Unlinked " + msg.repo + " from " + msg.ref)
	}
	return m
}

// viewLinkPicker renders the picker in the main pane, scrolled to keep the
// cursor in view.
func (m Model) viewLinkPicker(width, height int) string {
	p := m.linking
	inner := width - 4
	b := m.linkBoard()
	p.filter.SetWidth(inner - 4)
	lines := []string{
		heading.Render(ansi.Truncate("Link repositories · "+m.text(b.Ref()+" "+b.Project.Title), inner, "…")),
		p.filter.View(),
		"",
	}
	hint := "type to filter · ↑/↓ move · enter link/unlink · esc close"
	shown := m.shown()
	switch {
	case p.confirm != "":
		lines = append(lines, "Unlink "+m.text(p.confirm)+" from "+m.text(b.Ref())+"?")
		hint = "y unlink · n keep"
	case p.loading:
		lines = append(lines, m.glyph()+muted.Render("Loading repositories"))
	case p.err != nil:
		lines = append(lines, strings.Split(ansi.Wrap("Error: "+m.text(p.err.Error()), inner, ""), "\n")...)
	case len(shown) == 0:
		lines = append(lines, muted.Render("No matching repositories"))
	default:
		visible := max(height-2-len(lines)-2, 1) // borders, then the blank line and hint below
		start := max(p.cursor-visible+1, 0)
		for i := start; i < min(start+visible, len(shown)); i++ {
			name := m.text(shown[i])
			line := "  " + name
			if i == p.cursor {
				line = activeRow.Render("› " + name)
			}
			if b.IsLinked(shown[i]) {
				line += muted.Render(" (linked)")
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, "", muted.Render(hint))
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, inner, "…")
	}
	return focusedPane.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}
