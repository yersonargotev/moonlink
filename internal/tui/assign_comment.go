package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/issue"
)

// composerHeight is the textarea's height inside the detail pane, leaving
// room for its heading and hint lines.
const composerHeight = detailHeight - 4

// assignedMsg reports the outcome of assigning the profile user to key,
// an item of project ref.
type assignedMsg struct {
	ref string
	key string
	res issue.Assignment
	err error
}

// commentedMsg reports the outcome of commenting on item of project ref.
type commentedMsg struct {
	ref  string
	item app.Item // with its comment count afterwards
	url  string
	err  error
}

func newComposer() textarea.Model {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Placeholder = "Write a comment…"
	ta.SetHeight(composerHeight)
	return ta
}

// assign assigns the owning profile's user to it through the domain layer.
func (m Model) assign(it app.Item) tea.Cmd {
	a, cfg, ref := m.app, m.cfg, m.boardRef()
	return func() tea.Msg {
		res, err := issue.Assign(context.Background(), a, cfg, it, "")
		return assignedMsg{ref: ref, key: it.Key(), res: res, err: err}
	}
}

func (m Model) comment(it app.Item, body string) tea.Cmd {
	a, cfg, ref := m.app, m.cfg, m.boardRef()
	return func() tea.Msg {
		updated, url, err := issue.Comment(context.Background(), a, cfg, it, body)
		return commentedMsg{ref: ref, item: updated, url: url, err: err}
	}
}

func (m Model) assigned(msg assignedMsg) Model {
	switch {
	case msg.err != nil:
		m.status = fmt.Sprintf("Could not assign %s: %v", msg.key, msg.err)
	case !msg.res.Changed:
		m.status = fmt.Sprintf("%s is already assigned to %s", msg.key, msg.res.User)
	default:
		assignees := msg.res.Item.Assignees
		m.editItem(msg.ref, msg.res.Item.ID, func(it *app.Item) { it.Assignees = assignees })
		m.status = fmt.Sprintf("Assigned %s to %s", msg.res.User, msg.key)
	}
	return m
}

// commented closes the composer on success. On failure it stays open with
// the text, so the comment can be retried or cancelled.
func (m Model) commented(msg commentedMsg) Model {
	m.sending = false
	if msg.err != nil {
		m.status = fmt.Sprintf("Could not comment on %s: %v", m.commentOn.Key(), msg.err)
		return m
	}
	m.composing = false
	m.composer.Blur()
	comments := msg.item.Comments
	m.editItem(msg.ref, msg.item.ID, func(it *app.Item) { it.Comments = comments })
	m.status = fmt.Sprintf("Commented on %s: %s", msg.item.Key(), msg.url)
	return m
}

// boardRef is the current board's project ref, or "" without one.
func (m Model) boardRef() string {
	if m.board == nil {
		return ""
	}
	return m.board.Ref()
}

// editItem shows a succeeded mutation on the item with project item ID id
// of project ref as a local edit, settled at once: it holds until a refresh
// started after now reflects it. set changes only the mutated fields, so it
// composes with other edits of the same item (a pending status change).
func (m *Model) editItem(ref, id string, set func(*app.Item)) {
	if ref == "" {
		return
	}
	e := m.addEdit(ref, func(b board.Board) board.Board {
		b.Items = slices.Clone(b.Items)
		for i := range b.Items {
			if b.Items[i].ID == id {
				set(&b.Items[i])
			}
		}
		return b
	})
	m.settleEdit(e, true)
}

func (m Model) openComposer(it app.Item) (tea.Model, tea.Cmd) {
	m.composing, m.commentOn = true, it
	m.composer.Reset()
	return m, m.composer.Focus()
}

// updateComposer sends keys to the comment textarea: ctrl+s submits, esc
// cancels, ctrl+c still quits. Keys are ignored while the comment is sent.
func (m Model) updateComposer(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	}
	if m.sending {
		return m, nil
	}
	switch msg.String() {
	case "esc":
		m.composing = false
		m.composer.Blur()
		m.status = "Comment discarded"
		return m, nil
	case "ctrl+s":
		m.sending = true
		m.status = "Commenting on " + m.commentOn.Key() + "…"
		return m, m.comment(m.commentOn, m.composer.Value())
	}
	var cmd tea.Cmd
	m.composer, cmd = m.composer.Update(msg)
	return m, cmd
}

// viewComposer fills the detail pane with the comment textarea.
func (m Model) viewComposer(width int) string {
	m.composer.SetWidth(width)
	return strings.Join([]string{
		heading.Render(ansi.Truncate("Comment on "+m.commentOn.Key(), width, "…")),
		m.composer.View(),
		muted.Render(ansi.Truncate("ctrl+s send · esc cancel", width, "…")),
	}, "\n")
}
