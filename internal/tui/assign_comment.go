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
	"github.com/moonlink-cli/moonlink/internal/issue"
)

// composerHeight is the textarea's height inside the detail pane, leaving
// room for its heading and hint lines.
const composerHeight = detailHeight - 4

// assignedMsg reports the outcome of assigning the profile user to key.
type assignedMsg struct {
	key string
	res issue.Assignment
	err error
}

// commentedMsg reports the outcome of commenting on item.
type commentedMsg struct {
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
	a, cfg := m.app, m.cfg
	return func() tea.Msg {
		res, err := issue.Assign(context.Background(), a, cfg, it, "")
		return assignedMsg{key: it.Key(), res: res, err: err}
	}
}

func (m Model) comment(it app.Item, body string) tea.Cmd {
	a, cfg := m.app, m.cfg
	return func() tea.Msg {
		updated, url, err := issue.Comment(context.Background(), a, cfg, it, body)
		return commentedMsg{item: updated, url: url, err: err}
	}
}

func (m Model) assigned(msg assignedMsg) Model {
	switch {
	case msg.err != nil:
		m.status = fmt.Sprintf("Could not assign %s: %v", msg.key, msg.err)
	case !msg.res.Changed:
		m.status = fmt.Sprintf("%s is already assigned to %s", msg.key, msg.res.User)
	default:
		m.replaceItem(msg.res.Item)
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
	m.replaceItem(msg.item)
	m.status = fmt.Sprintf("Commented on %s: %s", msg.item.Key(), msg.url)
	return m
}

// replaceItem swaps the board's copy of it (matched by project item ID)
// for it, so the list and detail reflect a mutation.
func (m *Model) replaceItem(it app.Item) {
	if m.board == nil {
		return
	}
	b := *m.board
	b.Items = slices.Clone(b.Items)
	for i := range b.Items {
		if b.Items[i].ID == it.ID {
			b.Items[i] = it
		}
	}
	m.board = &b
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
