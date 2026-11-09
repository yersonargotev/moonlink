package tui

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// The spinner: one glyph for the whole model, shown before the text of
// work in flight (loading, refreshing, assigning, commenting, setting a
// Status, creating). Its frames advance on app.Clock, one tick at a time:
// Update schedules a tick whenever work runs and none is pending, and a
// tick that finds no work left schedules no other, so an idle model has at
// most that last tick pending and its frame never moves. With a single
// tick in flight at any time, the animation cannot double, so no
// generation is needed to tell ticks apart.

var dots = spinner.Dot

// spinMsg is the spinner's tick.
type spinMsg struct{}

// busy reports whether any work the spinner shows is running.
func (m Model) busy() bool {
	return m.refreshing || m.sending || m.assigning > 0 || m.settingStatus > 0 || m.relinking > 0 ||
		(m.form != nil && m.form.submitting) || (m.linking != nil && m.linking.loading)
}

// spinIfBusy schedules a tick when work runs and none is pending.
func (m *Model) spinIfBusy() tea.Cmd {
	if m.spinning || !m.busy() {
		return nil
	}
	m.spinning = true
	return m.spinTick()
}

// spinTick fires once a frame's time elapses on the app clock.
func (m Model) spinTick() tea.Cmd {
	clock := m.app.Clock
	return func() tea.Msg {
		<-clock.After(dots.FPS)
		return spinMsg{}
	}
}

// spun advances the frame while work runs; otherwise the spinner stops,
// back at its first frame for the next work.
func (m Model) spun() (Model, tea.Cmd) {
	if !m.busy() {
		m.spinning, m.frame = false, 0
		return m, nil
	}
	m.frame = (m.frame + 1) % len(dots.Frames)
	return m, m.spinTick()
}

// glyph is the current frame in the muted style. Dot frames end in a
// space, which separates the glyph from the text after it.
func (m Model) glyph() string { return muted.Render(dots.Frames[m.frame]) }

// showInFlight puts text in the status line as work in flight: it carries
// the glyph until another status replaces it.
func (m *Model) showInFlight(text string) { m.status, m.inFlight = text, text }

// statusText is the left status with the glyph while it is in flight.
func (m Model) statusText() string {
	if m.status != "" && m.status == m.inFlight && m.busy() {
		return m.glyph() + m.text(m.status)
	}
	return m.text(m.status)
}
