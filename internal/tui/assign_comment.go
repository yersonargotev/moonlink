package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/issue"
	"github.com/yersonargotev/moonlink/internal/today"
)

// composerHeight is the textarea's height inside a detail pane of height
// h, leaving room for the borders and the heading and hint lines.
func composerHeight(h int) int { return max(h-4, 1) }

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
	ta := newTextArea()
	ta.ShowLineNumbers = false
	ta.Placeholder = "Write a comment…"
	return ta
}

// assign assigns the acting profile's user to row r's item through the
// domain layer: the profile that owns its repository, else the profile its
// board is read as (for a My work item, the profile whose search found it).
func (m Model) assign(r today.Row) tea.Cmd {
	a, cfg, ref, it, fallbackProfile := m.app, m.cfg, r.Board.Ref(), r.Item, r.Board.Profile.Name
	return func() tea.Msg {
		res, err := issue.Assign(context.Background(), a, cfg, it, "", fallbackProfile)
		return assignedMsg{ref: ref, key: it.Key(), res: res, err: err}
	}
}

func (m Model) comment(r today.Row, body string) tea.Cmd {
	a, cfg, ref, it, fallbackProfile := m.app, m.cfg, r.Board.Ref(), r.Item, r.Board.Profile.Name
	return func() tea.Msg {
		updated, c, err := issue.Comment(context.Background(), a, cfg, it, body, fallbackProfile)
		return commentedMsg{ref: ref, item: updated, url: c.URL, err: err}
	}
}

func (m Model) assigned(msg assignedMsg) Model {
	m.assigning--
	switch {
	case msg.err != nil:
		m.showError(fmt.Sprintf("Could not assign %s: %v", msg.key, msg.err))
	case !msg.res.Changed:
		m.showOutcome(fmt.Sprintf("%s is already assigned to %s", msg.key, msg.res.User))
	default:
		assignees := msg.res.Item.Assignees
		m.editItem(msg.ref, msg.res.Item.ContentID, func(it *app.Item) { it.Assignees = assignees })
		m.showOutcome(fmt.Sprintf("Assigned %s to %s", msg.res.User, msg.key))
	}
	return m
}

// commented closes the composer on success. On failure it stays open with
// the text, so the comment can be retried or cancelled.
func (m Model) commented(msg commentedMsg) Model {
	m.sending = false
	if msg.err != nil {
		m.showError(fmt.Sprintf("Could not comment on %s: %v", m.commentOn.Item.Key(), msg.err))
		return m
	}
	m.composing = false
	m.composer.Blur()
	comments := msg.item.Comments
	m.editItem(msg.ref, msg.item.ContentID, func(it *app.Item) { it.Comments = comments })
	m.showOutcome(fmt.Sprintf("Commented on %s: %s", msg.item.Key(), msg.url))
	return m
}

// editItem shows a succeeded mutation on the item or related pull request
// with content ID id of project ref as a local edit, settled at once: it holds until a refresh
// started after now reflects it. set changes only the mutated fields, so it
// composes with other edits of the same item (a pending status change).
func (m *Model) editItem(ref, id string, set func(*app.Item)) {
	e := m.addEdit(ref, func(b board.Board) board.Board { return b.WithContent(id, set) })
	m.settleEdit(e, true)
}

func (m Model) openComposer(r today.Row) (tea.Model, tea.Cmd) {
	m.composing, m.commentOn = true, r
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
		m.showOutcome("Comment discarded")
		return m, nil
	case "ctrl+s":
		m.sending = true
		m.showInFlight("Commenting on " + m.commentOn.Item.Key())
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
		heading.Render(ansi.Truncate("Comment on "+m.text(m.commentOn.Item.Key()), width, "…")),
		m.composer.View(),
		muted.Render(ansi.Truncate("ctrl+s send · esc cancel", width, "…")),
	}, "\n")
}
