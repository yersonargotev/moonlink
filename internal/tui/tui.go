// Package tui is MoonLink's terminal UI: the root Bubble Tea model.
//
// Tests build it through the composition root with fakes and drive it with
// teatest: tui.New(fake.NewApp(t)). See internal/tui/tui_test.go.
//
// Layout: a sidebar of pinned projects (from config) grouped by owner, and
// the tab list. `tab` moves focus between them; the focused pane has a thick
// border. In the sidebar, j/k move the cursor (›) and enter makes the
// highlighted pin the current project (●), which the tabs show.
package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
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

type focus int

const (
	focusSidebar focus = iota
	focusList
)

const sidebarWidth = 28

var (
	pane        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	focusedPane = pane.Border(lipgloss.ThickBorder())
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
	focus  focus
	width  int
	height int

	pins    []config.Pin // grouped by owner
	cfgErr  error        // config present but unreadable or invalid
	cursor  int          // highlighted pin
	current int          // index in pins of the current project, or -1
}

// New builds the root model from the wired app, reading pinned projects
// from the config. A missing config just means no pins.
func New(a *app.App) Model {
	m := Model{app: a, keys: defaultKeyMap(), help: help.New(), width: 80, height: 24, current: -1}
	cfg, err := config.Load(a.System)
	var notFound *config.NotFoundError
	switch {
	case errors.As(err, &notFound):
	case err != nil:
		m.cfgErr = err
	default:
		m.pins = slices.Clone(cfg.Pinned)
		slices.SortStableFunc(m.pins, func(x, y config.Pin) int {
			return cmp.Compare(strings.ToLower(x.Owner), strings.ToLower(y.Owner))
		})
	}
	return m
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
	case tea.KeyPressMsg:
		inSidebar := m.focus == focusSidebar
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
		case key.Matches(msg, m.keys.Focus):
			m.focus = 1 - m.focus
		case inSidebar && key.Matches(msg, m.keys.Up):
			m.cursor = max(m.cursor-1, 0)
		case inSidebar && key.Matches(msg, m.keys.Down):
			m.cursor = max(min(m.cursor+1, len(m.pins)-1), 0)
		case inSidebar && key.Matches(msg, m.keys.Select) && len(m.pins) > 0:
			m.current = m.cursor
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
		listWidth := max(m.width-sidebarWidth, 10)
		sidebar := m.paneFor(focusSidebar).Width(sidebarWidth).Height(bodyHeight).
			Render(m.viewSidebar(sidebarWidth - 4))
		title := tabs[m.tab].title
		if m.current >= 0 {
			p := m.pins[m.current]
			title += " · " + p.Ref() + " " + p.Title
		}
		list := m.paneFor(focusList).Width(listWidth).Height(bodyHeight).
			Render(heading.Render(ansi.Truncate(title, listWidth-4, "…")) + "\n" + muted.Render(tabs[m.tab].empty))
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, list)
	}

	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, tabBar, body, footer))
	v.AltScreen = true
	return v
}

func (m Model) paneFor(f focus) lipgloss.Style {
	if m.focus == f {
		return focusedPane
	}
	return pane
}

// viewSidebar renders the pins under owner headings, one line per pin:
// cursor mark, current mark, then "<title> #<number>", truncated to width.
func (m Model) viewSidebar(width int) string {
	lines := []string{heading.Render("Projects")}
	switch {
	case m.cfgErr != nil:
		lines = append(lines, muted.Render("Config error; run moonlink doctor"))
	case len(m.pins) == 0:
		lines = append(lines, muted.Render("No pinned projects"))
	}
	for i, p := range m.pins {
		if i == 0 || !strings.EqualFold(p.Owner, m.pins[i-1].Owner) {
			lines = append(lines, heading.Render(p.Owner))
		}
		mark := []rune("   ")
		if i == m.cursor {
			mark[0] = '›'
		}
		if i == m.current {
			mark[1] = '●'
		}
		label := strings.TrimSpace(fmt.Sprintf("%s #%d", p.Title, p.Number))
		lines = append(lines, ansi.Truncate(string(mark)+label, width, "…"))
	}
	return strings.Join(lines, "\n")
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
