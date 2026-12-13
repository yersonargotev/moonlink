package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/display"
	"github.com/yersonargotev/moonlink/internal/today"
)

// User-sourced text (titles, repos, statuses, logins, branches, project
// names, error messages) goes through text before it is drawn, at render
// time only; the model keeps what GitHub returned.
//
// Widths: Lip Gloss and every width this package measures use grapheme
// width (👩‍💻 is 2 cells), while the Bubble Tea renderer uses grapheme
// width only once the terminal reports Unicode core mode 2027, and wcwidth
// (👩‍💻 is 4 cells) until then. Lip Gloss cannot be told the method, so
// until the report text rewrites the few clusters whose two widths differ
// (display.ForWcWidth) and every measurement agrees with the renderer's.

// reportsGraphemes reports whether msg is the terminal reporting Unicode
// core mode 2027, which makes the renderer measure by grapheme width (the
// same test Bubble Tea makes).
func reportsGraphemes(msg tea.ModeReportMsg) bool {
	return msg.Mode == ansi.ModeUnicodeCore &&
		(msg.Value == ansi.ModeReset || msg.Value == ansi.ModeSet || msg.Value == ansi.ModePermanentlySet)
}

// text is s as drawn: cleaned of controls and bidi characters, and fitted
// to the renderer's width method.
func (m Model) text(s string) string {
	s = display.Clean(s)
	if !m.graphemes {
		s = display.ForWcWidth(s)
	}
	return s
}

// texts is text over each of values, in a new slice.
func (m Model) texts(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = m.text(v)
	}
	return out
}

// shownItem is it with its user-sourced fields as drawn.
func (m Model) shownItem(it app.Item) app.Item {
	it.Title, it.Repo, it.Status, it.Author = m.text(it.Title), m.text(it.Repo), m.text(it.Status), m.text(it.Author)
	it.Assignees, it.Branches = m.texts(it.Assignees), m.texts(it.Branches)
	prs := make([]app.PullRef, len(it.PullRequests))
	for i, p := range it.PullRequests {
		p.Repo = m.text(p.Repo)
		prs[i] = p
	}
	it.PullRequests = prs
	labels := make([]app.Label, len(it.Labels))
	for i, l := range it.Labels {
		l.Name = m.text(l.Name)
		labels[i] = l
	}
	it.Labels = labels
	return it
}

// shownBoard is b with its project's owner and title as drawn.
func (m Model) shownBoard(b board.Board) board.Board {
	b.Project.Owner, b.Project.Title = m.text(b.Project.Owner), m.text(b.Project.Title)
	return b
}

// shownRows are rows with their items, boards, and markers as drawn.
func (m Model) shownRows(rows []today.Row) []today.Row {
	out := make([]today.Row, len(rows))
	for i, r := range rows {
		r.Item, r.Board, r.Marker = m.shownItem(r.Item), m.shownBoard(r.Board), m.text(r.Marker)
		out[i] = r
	}
	return out
}
