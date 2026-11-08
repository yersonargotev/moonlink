// Package tui is MoonLink's terminal UI: the root Bubble Tea model.
//
// Tests build it through the composition root with fakes and drive it with
// teatest: tui.New(fake.NewApp(t)). See internal/tui/tui_test.go.
package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
)

type tab int

const (
	tabIssues tab = iota
	tabPRs
	tabToday
)

var tabs = []struct {
	title string
	empty string
}{
	tabIssues: {"Issues", "No issues"},
	tabPRs:    {"PRs", "No pull requests"},
	tabToday:  {"Today", "Nothing for today"},
}

const sidebarWidth = 28

var (
	pane        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	activeTab   = lipgloss.NewStyle().Bold(true).Reverse(true)
	inactiveTab = lipgloss.NewStyle().Faint(true)
	heading     = lipgloss.NewStyle().Bold(true)
	muted       = lipgloss.NewStyle().Faint(true)
)

// Model is the root TUI model.
type Model struct {
	app    *app.App
	keys   keyMap
	help   help.Model
	tab    tab
	width  int
	height int
}

// New builds the root model from the wired app.
func New(a *app.App) Model {
	return Model{app: a, keys: defaultKeyMap(), help: help.New(), width: 80, height: 24}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
		case key.Matches(msg, m.keys.Issues):
			m.tab = tabIssues
		case key.Matches(msg, m.keys.PRs):
			m.tab = tabPRs
		case key.Matches(msg, m.keys.Today):
			m.tab = tabToday
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	tabBar := m.viewTabs()
	footer := m.help.View(m.keys)
	if m.help.ShowAll {
		footer = m.help.ShortHelpView([]key.Binding{m.keys.Help, m.keys.Quit})
	}
	bodyHeight := max(m.height-lipgloss.Height(tabBar)-lipgloss.Height(footer), 3)

	var body string
	if m.help.ShowAll {
		overlay := pane.Render(heading.Render("Keys") + "\n\n" + m.help.FullHelpView(m.keys.FullHelp()))
		body = lipgloss.Place(m.width, bodyHeight, lipgloss.Center, lipgloss.Center, overlay)
	} else {
		sidebar := pane.Width(sidebarWidth).Height(bodyHeight).
			Render(heading.Render("Projects") + "\n" + muted.Render("No pinned projects"))
		list := pane.Width(max(m.width-sidebarWidth, 10)).Height(bodyHeight).
			Render(heading.Render(tabs[m.tab].title) + "\n" + muted.Render(tabs[m.tab].empty))
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, list)
	}

	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, tabBar, body, footer))
	v.AltScreen = true
	return v
}

func (m Model) viewTabs() string {
	var b strings.Builder
	b.WriteString(" ")
	for i, t := range tabs {
		label := " " + t.title + " "
		if tab(i) == m.tab {
			b.WriteString(activeTab.Render("[" + label + "]"))
		} else {
			b.WriteString(inactiveTab.Render(" " + label + " "))
		}
	}
	return b.String()
}
