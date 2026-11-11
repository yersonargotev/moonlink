package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
)

var (
	// Catppuccin Mocha, with Blue as the accent.
	mochaBase     = lipgloss.Color("#1e1e2e")
	mochaText     = lipgloss.Color("#cdd6f4")
	mochaSubtext0 = lipgloss.Color("#a6adc8")
	mochaSurface0 = lipgloss.Color("#313244")
	mochaSurface1 = lipgloss.Color("#45475a")
	mochaSurface2 = lipgloss.Color("#585b70")
	mochaBlue     = lipgloss.Color("#89b4fa")
	mochaGreen    = lipgloss.Color("#a6e3a1")
	mochaMauve    = lipgloss.Color("#cba6f7")
	mochaRed      = lipgloss.Color("#f38ba8")
	mochaSky      = lipgloss.Color("#89dceb")

	pane        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(mochaSurface2).Padding(0, 1)
	focusedPane = pane.Border(lipgloss.ThickBorder()).BorderForeground(mochaBlue)
	selectedRow = lipgloss.NewStyle().Foreground(mochaText).Background(mochaSurface1)
	activeRow   = lipgloss.NewStyle().Foreground(mochaBase).Background(mochaBlue)
	activeTab   = activeRow.Bold(true)
	heading     = lipgloss.NewStyle().Bold(true)
	muted       = lipgloss.NewStyle().Foreground(mochaSubtext0)
	inactiveTab = muted
)

func newHelp() help.Model {
	h := help.New()
	key := lipgloss.NewStyle().Foreground(mochaBlue)
	h.Styles = help.Styles{
		ShortKey: key, ShortDesc: muted, ShortSeparator: muted,
		FullKey: key, FullDesc: muted, FullSeparator: muted, Ellipsis: muted,
	}
	return h
}

func newTextInput() textinput.Model {
	input := textinput.New()
	s := input.Styles()
	s.Focused.Prompt = lipgloss.NewStyle().Foreground(mochaBlue)
	s.Focused.Placeholder, s.Focused.Suggestion = muted, muted
	s.Blurred.Prompt, s.Blurred.Placeholder, s.Blurred.Suggestion = muted, muted, muted
	s.Blurred.Text = lipgloss.NewStyle()
	s.Cursor.Color = mochaBlue
	input.SetStyles(s)
	return input
}

func newTextArea() textarea.Model {
	input := textarea.New()
	s := input.Styles()
	s.Focused.CursorLine = lipgloss.NewStyle().Background(mochaSurface0)
	s.Focused.Prompt = lipgloss.NewStyle().Foreground(mochaBlue)
	s.Focused.Placeholder = muted
	s.Blurred.Prompt, s.Blurred.Placeholder = muted, muted
	s.Blurred.Text, s.Blurred.CursorLine = lipgloss.NewStyle(), lipgloss.NewStyle()
	s.Focused.Selection, s.Blurred.Selection = selectedRow, selectedRow
	s.Cursor.Color = mochaBlue
	input.SetStyles(s)
	return input
}
