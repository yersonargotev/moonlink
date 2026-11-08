// Package tui is MoonLink's terminal UI: the root Bubble Tea model.
//
// Tests build it through the composition root with fakes and drive it with
// teatest: tui.New(fake.NewApp(t)). See internal/tui/tui_test.go.
//
// Layout: a sidebar of pinned projects (from config) grouped by owner, and
// the tab list. `tab` moves focus between them; the focused pane has a thick
// border. In the sidebar, j/k move the cursor (›) and enter makes the
// highlighted pin the current project (●) and loads its board.
//
// Item tabs (tabs with a kind; see items.go) list the board's items of that
// kind through board.Select, with a mine/all scope (`m`), a live text filter
// (`/`, `esc` clears), a highlight moved by j/k in the list, a detail pane
// below, `o` to open the highlighted item through app.System, and `s` to
// change its project Status through a picker (see status.go).
//
// `n` opens the new issue form (create.go) for the current project.
//
// `a` assigns the profile user to the highlighted item and `c` writes a
// comment on it (assign_comment.go); both go through internal/issue.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/config"
)

type tab int

const (
	tabIssues tab = iota
	tabPRs
	tabToday
)

// tabs describes each tab. A tab with a kind is an item tab: it lists the
// current board's items of that kind.
var tabs = []struct {
	title string
	empty string
	kind  app.ItemKind
}{
	tabIssues: {"Issues", "No issues", app.KindIssue},
	tabPRs:    {"PRs", "No pull requests", app.KindPullRequest},
	tabToday:  {"Today", "Nothing for today", ""},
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
	status string // last action's outcome, shown above the help line

	cfg     config.Config
	pins    []config.Pin // grouped by owner
	cfgErr  error        // config present but unreadable or invalid
	cursor  int          // highlighted pin
	current int          // index in pins of the current project, or -1

	board   *board.Board // current project's board, once loaded
	loading bool
	loadErr error

	today        *todayBoards // every pinned board, loaded on first visit to Today
	todayLoading bool

	all       bool            // whole project instead of the profile user's items
	filter    textinput.Model // its value filters item tabs
	filtering bool            // keys go to the filter
	sel       [3]int          // highlighted row per tab

	picker *statusPicker // open Status picker; keys go to it
	form   *createForm   // new issue form, while open (create.go)

	composer  textarea.Model // comment being written (assign_comment.go)
	composing bool           // keys go to the composer
	commentOn app.Item       // item the composer comments on
	sending   bool           // the comment is being posted
}

// New builds the root model from the wired app, reading pinned projects
// from the config. A missing config just means no pins.
func New(a *app.App) Model {
	m := Model{app: a, keys: defaultKeyMap(), help: help.New(), width: 80, height: 24, current: -1}
	m.filter = textinput.New()
	m.filter.Prompt = "/ "
	m.composer = newComposer()
	cfg, err := config.Load(a.System)
	var notFound *config.NotFoundError
	switch {
	case errors.As(err, &notFound):
	case err != nil:
		m.cfgErr = err
	default:
		m.cfg = cfg
		m.pins = cfg.PinsByOwner()
	}
	return m
}

func (m Model) Init() tea.Cmd { return nil }

// boardMsg delivers the board loaded for project ref.
type boardMsg struct {
	ref   string
	board board.Board
	err   error
}

// todayMsg delivers every pinned board and the pins that failed to load.
type todayMsg todayBoards

// openedMsg reports the outcome of opening url in the browser.
type openedMsg struct {
	url string
	err error
}

func (m Model) loadBoard(ref string) tea.Cmd {
	a, cfg := m.app, m.cfg
	return func() tea.Msg {
		b, err := board.Load(context.Background(), a, cfg, ref)
		return boardMsg{ref: ref, board: b, err: err}
	}
}

func (m Model) loadToday() tea.Cmd {
	a, cfg := m.app, m.cfg
	return func() tea.Msg {
		boards, errs := board.LoadPinned(context.Background(), a, cfg)
		return todayMsg{boards: boards, errs: errs}
	}
}

func (m Model) open(url string) tea.Cmd {
	sys := m.app.System
	return func() tea.Msg { return openedMsg{url: url, err: sys.OpenBrowser(url)} }
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
	case boardMsg:
		if m.current >= 0 && m.pins[m.current].Ref() == msg.ref {
			m.loading = false
			m.board, m.loadErr = nil, msg.err
			if msg.err == nil {
				m.board = &msg.board
			}
		}
	case todayMsg:
		m.todayLoading = false
		t := todayBoards(msg)
		m.today = &t
	case createdMsg:
		return m.created(msg), nil
	case openedMsg:
		m.status = "Opened " + msg.url
		if msg.err != nil {
			m.status = fmt.Sprintf("Could not open %s: %v", msg.url, msg.err)
		}
	case statusSetMsg:
		m.statusSet(msg)
	case assignedMsg:
		m = m.assigned(msg)
	case commentedMsg:
		m = m.commented(msg)
	case tea.PasteMsg:
		if m.composing && !m.sending {
			var cmd tea.Cmd
			m.composer, cmd = m.composer.Update(msg)
			return m, cmd
		}
	case tea.KeyPressMsg:
		if m.composing {
			return m.updateComposer(msg)
		}
		if m.picker != nil {
			return m.updatePicker(msg)
		}
		if m.form != nil {
			return m.updateCreate(msg)
		}
		if m.filtering {
			return m.updateFilter(msg)
		}
		return m.updateKey(msg)
	}
	return m, nil
}

func (m Model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	inSidebar := m.focus == focusSidebar
	listTab := m.listTab()
	itemTab := tabs[m.tab].kind != ""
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
		if m.today == nil && !m.todayLoading {
			m.todayLoading = true
			return m, m.loadToday()
		}
	case key.Matches(msg, m.keys.Focus):
		m.focus = 1 - m.focus
	case inSidebar && key.Matches(msg, m.keys.Up):
		m.cursor = max(m.cursor-1, 0)
	case inSidebar && key.Matches(msg, m.keys.Down):
		m.cursor = max(min(m.cursor+1, len(m.pins)-1), 0)
	case inSidebar && key.Matches(msg, m.keys.Select) && len(m.pins) > 0:
		m.current = m.cursor
		m.board, m.loadErr, m.loading = nil, nil, true
		m.sel = [3]int{}
		return m, m.loadBoard(m.pins[m.current].Ref())
	case !inSidebar && key.Matches(msg, m.keys.Up):
		m.sel[m.tab] = max(m.sel[m.tab]-1, 0)
	case !inSidebar && key.Matches(msg, m.keys.Down):
		m.sel[m.tab] = max(min(m.sel[m.tab]+1, len(m.rows())-1), 0)
	case listTab && key.Matches(msg, m.keys.Scope):
		m.all = !m.all
		m.sel[m.tab] = 0
	case listTab && key.Matches(msg, m.keys.Filter):
		m.filtering = true
		return m, m.filter.Focus()
	case key.Matches(msg, m.keys.Clear):
		m.clearFilter()
	case key.Matches(msg, m.keys.New):
		return m.openCreate()
	case key.Matches(msg, m.keys.Open):
		if r, ok := m.highlighted(); ok {
			return m, m.open(r.Item.URL)
		}
	case key.Matches(msg, m.keys.Status):
		if r, ok := m.highlighted(); ok {
			return m.openStatusPicker(r.Board, r.Item), nil
		}
	case itemTab && key.Matches(msg, m.keys.Assign):
		if r, ok := m.highlighted(); ok {
			m.status = "Assigning " + r.Item.Key() + "…"
			return m, m.assign(r.Item)
		}
	case itemTab && key.Matches(msg, m.keys.Comment):
		if r, ok := m.highlighted(); ok {
			return m.openComposer(r.Item)
		}
	}
	return m, nil
}

// updateFilter sends keys to the filter input: esc clears it, enter keeps
// it and returns keys to the list, ctrl+c still quits.
func (m Model) updateFilter(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.clearFilter()
		return m, nil
	case "enter":
		m.filtering = false
		m.filter.Blur()
		return m, nil
	}
	before := m.filter.Value()
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	if m.filter.Value() != before {
		m.sel[m.tab] = 0
	}
	return m, cmd
}

func (m *Model) clearFilter() {
	m.filtering = false
	m.filter.Blur()
	m.filter.SetValue("")
	m.sel[m.tab] = 0
}

func (m Model) View() tea.View {
	tabBar := m.viewTabs()
	footer := m.help.View(m.keys)
	if m.help.ShowAll {
		footer = m.help.ShortHelpView([]key.Binding{m.keys.Help, m.keys.Quit})
	}
	if m.status != "" {
		footer = ansi.Truncate(m.status, m.width, "…") + "\n" + footer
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
		var main string
		switch {
		case m.form != nil:
			main = m.viewCreate(listWidth, bodyHeight)
		case m.tab == tabToday:
			main = m.viewToday(listWidth, bodyHeight)
		case tabs[m.tab].kind != "":
			main = m.viewItemTab(listWidth, bodyHeight)
		default:
			main = m.paneFor(focusList).Width(listWidth).Height(bodyHeight).
				Render(heading.Render(ansi.Truncate(m.title(), listWidth-4, "…")) + "\n" + muted.Render(tabs[m.tab].empty))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, main)
	}

	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, tabBar, body, footer))
	v.AltScreen = true
	return v
}

// title is the list heading: the tab and the current project.
func (m Model) title() string {
	title := tabs[m.tab].title
	if m.current >= 0 {
		p := m.pins[m.current]
		title += " · " + p.Ref() + " " + p.Title
	}
	return title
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
