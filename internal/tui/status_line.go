package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yersonargotev/moonlink/internal/theme"
)

// The left side of the status line holds one note of one of three kinds:
// work in flight (with the spinner glyph, see spinner.go), an outcome
// (successes and neutral notices), or an error. Outcomes clear after
// statusFor on the app clock; in-flight work and errors stay until the
// next note replaces them. Each note gets a new generation, so an expiry
// clears only the note it was scheduled for, even if a newer note has the
// same text. Update schedules the expiry whenever the model shows a new
// outcome.

// statusFor is how long an outcome stays in the status line.
const statusFor = 4 * time.Second

// noteKind is what a note reports, which decides how it shows and whether
// it expires.
type noteKind int

const (
	outcome  noteKind = iota // a success or neutral notice; expires
	inFlight                 // work in flight; shows the glyph
	failure                  // an error; shows the ✗ and stays
)

// note is the left status.
type note struct {
	text string
	kind noteKind
	gen  int
}

// statusExpiredMsg clears the status line if it still shows note gen.
type statusExpiredMsg struct{ gen int }

// crossStyle styles the ✗ before errors, red like closed items.
var crossStyle = theme.State("closed")

// cross is the red ✗ prefix of errors.
func cross() string { return crossStyle.Render("✗ ") }

// show replaces the status with a new note of kind.
func (m *Model) show(kind noteKind, text string) {
	m.status = note{text: text, kind: kind, gen: m.status.gen + 1}
}

// showOutcome shows a success or neutral notice, which expires.
func (m *Model) showOutcome(text string) { m.show(outcome, text) }

// showError shows an error, which stays until the next status.
func (m *Model) showError(text string) { m.show(failure, text) }

// showInFlight shows work in flight: it carries the glyph until another
// status replaces it.
func (m *Model) showInFlight(text string) { m.show(inFlight, text) }

// expireIfNew schedules the expiry of the status when it is an outcome
// shown since generation since.
func (m Model) expireIfNew(since int) tea.Cmd {
	if m.status.gen == since || m.status.kind != outcome || m.status.text == "" {
		return nil
	}
	clock, gen := m.app.Clock, m.status.gen
	return func() tea.Msg {
		<-clock.After(statusFor)
		return statusExpiredMsg{gen}
	}
}

// expired clears the status if it is still the note msg was scheduled for.
func (m *Model) expired(msg statusExpiredMsg) {
	if m.status.gen == msg.gen {
		m.status.text = ""
	}
}

// statusText is the left status as rendered: the glyph while it is in
// flight, the ✗ for an error.
func (m Model) statusText() string {
	text := m.text(m.status.text)
	switch {
	case text == "":
		return ""
	case m.status.kind == inFlight && m.busy():
		return m.glyph() + text
	case m.status.kind == failure:
		return cross() + text
	}
	return text
}
