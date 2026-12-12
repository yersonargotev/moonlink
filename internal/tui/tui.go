// Package tui is MoonLink's terminal UI: the root Bubble Tea model.
//
// Tests build it through the composition root with fakes and drive it with
// teatest: tui.New(fake.NewApp(t)). See internal/tui/tui_test.go.
//
// Layout: a sidebar of My work, then a tree of pinned projects (from
// config) grouped by owner, each expandable into its project repositories,
// then the pinned repositories (sidebar.go), and the tab list. l/→ and h/← move the focus between them (see below). The focused pane has a
// thick blue border. Below 100 columns the sidebar shows only while focused, and below
// 60x16 the screen says the terminal is too small (see layout.go). In the
// list, enter focuses the highlighted item's detail pane, where j/k and
// pgup/pgdn scroll the detail, enter opens the item's conversation over
// the whole screen (conversation.go), and esc returns to the list. In
// the sidebar, j/k move the cursor (›), l/h fold the tree, and enter makes
// the highlighted pin the current project (shown with a row background), or
// narrows it to the highlighted project repository, or makes the
// highlighted pinned repository current, and moves the focus to the list.
// On start the first pin in sidebar order is the current project or, with
// none pinned, My work: its Issues and PRs tabs list the open My work items
// of every profile, each with the profile it was read as, always in the
// mine scope (no `m`), and offer no `n` or `L`.
//
// Boards come from a board.Snapshot of every pinned project and pinned
// repository, and every profile's My work: the cached one
// at startup, then a background refresh (at startup, on `r`, and every
// config.RefreshInterval via app.Clock). A request while a refresh runs is
// coalesced into it. The status line shows "Refreshing" (with the spinner;
// see spinner.go), "Updated hh:mm",
// or the last failure; a failed project keeps its stale board.
//
// Item tabs (tabs with a kind; see items.go) list the board's items of that
// kind through board.Select (on the PRs tab, the related pull requests
// too: those that close the project's issues or are open in its
// repositories without being project items), with a mine/all scope (`m`; starting from the
// config's default_scope), a live text filter
// (`/`, `esc` clears), a highlight moved by j/k in the list, a detail pane
// below (enter focuses it; j/k and pgup/pgdn then scroll it), `o` to open
// the highlighted item through app.System, and `s` to change its project
// Status through a picker (see status.go). A pinned repository's lists show
// its open items (at most board.RepoLimit per kind; the heading says "100
// of 1.2k" when cut); an item that is also in a pinned project shows as
// that project's item, with its Status. The Issues tab nests sub-issues
// under their parent issue, and l/h expand and collapse parents (tree.go).
//
// l/→ and h/← fold what is under the cursor and, with nothing to fold,
// move the focus one pane inwards (sidebar, list, detail) or back out
// (Model.side); tab and shift+tab cycle the tabs.
//
// `y` copies links (copy.go): a menu for the highlighted item, or the
// highlighted project's URL in the sidebar.
//
// `n` opens the new issue form (create.go) for the current project, and `L`
// the picker that links repositories to it (link.go).
//
// The mouse works too (mouse.go): clicking a tab, a sidebar project, or a
// list row selects it and focuses its pane; the wheel moves the cursor or
// highlight under the pointer, or scrolls the detail.
//
// `a` assigns the profile user to the highlighted item (on an item tab or
// Today) and `c` writes a comment on it (assign_comment.go); both go
// through internal/issue, as the profile that owns the item's repository,
// else the profile the row is read as (for My work, the one whose search
// found it).
package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/today"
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
	noun  string // what the tab lists, for the "none are yours" hint
	kind  app.ItemKind
}{
	tabIssues: {"Issues", "No issues", "issues", app.KindIssue},
	tabPRs:    {"PRs", "No pull requests", "pull requests", app.KindPullRequest},
	tabToday:  {"Today", "Nothing for today", "items", ""},
}

type focus int

const (
	focusSidebar focus = iota
	focusList
	focusDetail // the highlighted item's detail, under the list
)

const (
	sidebarWidth      = 28  // the sidebar's width, borders included, while shown
	sidebarHidesBelow = 100 // terminal width under which the sidebar shows only while focused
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
	status note // last action's status, shown above the help line (status_line.go)

	frame         int  // spinner frame (spinner.go)
	spinning      bool // a spinner tick is pending
	assigning     int  // assigns in flight
	settingStatus int  // Status changes in flight
	relinking     int  // repository links and unlinks in flight

	cfg         config.Config
	pins        []config.Pin        // grouped by owner
	cfgErr      error               // config present but unreadable or invalid
	noCfg       bool                // no config file yet
	cursor      node                // highlighted sidebar node (sidebar.go)
	current     int                 // index in pins of the current project, or -1
	narrow      string              // project repository the current project is narrowed to, or ""
	repos       []config.PinnedRepo // pinned repositories, grouped by owner
	currentRepo string              // the current pinned repository ("<owner>/<name>"), or "" (then current is -1)
	myWork      bool                // My work is current (then current is -1 and currentRepo "")
	expanded    map[string]bool     // pin refs expanded in the sidebar tree

	collapsed map[string]bool // issues collapsed in the Issues tree, by foldKey (tree.go)

	graphemes bool // the terminal reported mode 2027, so the renderer measures by grapheme width (text.go)
	hasColor  bool // the renderer's profile supports color

	replay     board.Replay     // boards as fetched (cached, then refreshed) with the local edits replayed; its Snapshot is what the views show
	refreshing bool             // a refresh is running; requests meanwhile coalesce into it
	failed     map[string]error // per pin ref, from the last refresh
	refreshErr error            // the last refresh's failure, until one succeeds
	updated    time.Time        // when the last refresh finished

	board   *board.Board // current project's board from snap, if any
	loading bool         // no board for the current project yet, and a refresh is running
	loadErr error        // no board for the current project, and why its last load failed

	all       bool            // whole project instead of the profile user's items
	filter    textinput.Model // its value filters item tabs
	filtering bool            // keys go to the filter
	sel       [3]int          // highlighted row per tab

	detail   viewport.Model // highlighted item's detail, scrolled by key and wheel (items.go)
	detailOf string         // current project and item reference the detail's scroll belongs to

	picker  *statusPicker // open Status picker; keys go to it
	copying *copyMenu     // open copy menu; keys go to it (copy.go)
	form    *createForm   // new issue form, while open (create.go)
	linking *linkPicker   // repository picker, while open (link.go)

	conv    conversation // the conversation view, while open (conversation.go)
	convGen int          // generation of the last conversation load started

	composer  textarea.Model // comment being written (assign_comment.go)
	composing bool           // keys go to the composer
	commentOn today.Row      // row whose item the composer comments on
	sending   bool           // the comment is being posted
}

// New builds the root model from the wired app, reading pinned projects
// from the config. A missing config just means no pins.
func New(a *app.App) Model {
	m := Model{app: a, keys: defaultKeyMap(), help: newHelp(), width: 80, height: 24, current: -1, expanded: map[string]bool{}, collapsed: map[string]bool{}}
	m.filter = newTextInput()
	m.filter.Prompt = "/ "
	m.composer = newComposer()
	m.detail = viewport.New()
	cfg, err := config.Load(a.System)
	var notFound *config.NotFoundError
	switch {
	case errors.As(err, &notFound):
		m.noCfg = true
	case err != nil:
		m.cfgErr = err
	default:
		m.cfg = cfg
		m.pins = cfg.PinsByOwner()
		m.repos = cfg.ReposByOwner()
		m.all = cfg.AllByDefault()
	}
	m.replay = board.NewReplay(board.LoadCache(a.System))
	if m.canRefresh() { // Init starts the refresh
		m.refreshing = true
		m.replay.StartRefresh()
		m.spinning = true // Init schedules the tick: it cannot change the model to call spinIfBusy
	}
	switch {
	case len(m.pins) > 0:
		m.current = 0 // the first pin in sidebar order, so work shows at once
		m.expanded[m.pins[0].Ref()] = true
		m.syncBoard()
	case m.canRefresh():
		m.selectNode(myWorkNode()) // with nothing pinned, the user's own items
	}
	m.syncDetail()
	return m
}

func (m Model) Init() tea.Cmd {
	if !m.refreshing {
		return nil
	}
	return tea.Batch(m.refresh(), m.tick(), m.spinTick())
}

// refreshMsg delivers a refreshed snapshot.
type refreshMsg struct {
	gen     int
	snap    board.Snapshot
	failed  map[string]error
	saveErr error
}

// tickMsg is the automatic refresh timer firing.
type tickMsg struct{}

// openedMsg reports the outcome of opening url in the browser.
type openedMsg struct {
	url string
	err error
}

// canRefresh reports whether there is a config to refresh from: a refresh
// runs with or without pinned projects, but not without a valid config.
func (m Model) canRefresh() bool { return !m.noCfg && m.cfgErr == nil }

// startRefresh starts a refresh unless one is running (or there is no
// config to refresh from).
func (m *Model) startRefresh() tea.Cmd {
	if m.refreshing || !m.canRefresh() {
		return nil
	}
	m.refreshing = true
	m.replay.StartRefresh()
	m.syncBoard()
	return m.refresh()
}

// refresh loads every pinned board (none when nothing is pinned) and
// caches the result.
func (m Model) refresh() tea.Cmd {
	a, cfg, prev, gen := m.app, m.cfg, m.replay.Base(), m.replay.Generation()
	return func() tea.Msg {
		s, failed := board.Refresh(context.Background(), a, cfg, prev, board.Everything)
		return refreshMsg{gen: gen, snap: s, failed: failed, saveErr: board.SaveCache(a.System, s)}
	}
}

// tick fires once the refresh interval elapses on the app clock.
func (m Model) tick() tea.Cmd {
	clock, d := m.app.Clock, m.cfg.RefreshInterval()
	return func() tea.Msg {
		<-clock.After(d)
		return tickMsg{}
	}
}

// syncBoard points m.board at the current project's or pinned
// repository's board in the snapshot. My work has no board: its lists come
// from every profile's My work (workRows); until one is in the snapshot it
// is loading, or failed with its first profile's error.
func (m *Model) syncBoard() {
	m.board, m.loading, m.loadErr = nil, false, nil
	var ref string
	var b board.Board
	var ok bool
	switch {
	case m.myWork:
		if len(m.replay.Snapshot().MyWork) == 0 {
			m.loading = m.refreshing
			for _, p := range m.cfg.Profiles {
				if err := m.failed[board.MyWorkKey(p)]; err != nil && m.loadErr == nil {
					m.loadErr = err
				}
			}
		}
		return
	case m.currentRepo != "":
		ref = m.currentRepo
		b, ok = m.replay.Snapshot().RepoBoard(ref)
	case m.current >= 0:
		ref = m.pins[m.current].Ref()
		b, ok = m.replay.Snapshot().Board(ref)
	default:
		return
	}
	if ok {
		m.board = &b
		return
	}
	m.loading, m.loadErr = m.refreshing, m.failed[ref]
}

// applyRefresh takes a finished refresh's snapshot and outcome.
func (m *Model) applyRefresh(msg refreshMsg) {
	m.refreshing = false
	m.failed = msg.failed
	m.replay.Refreshed(msg.gen, msg.snap)
	m.updated = m.app.Clock.Now()
	errs := m.failures(true)
	m.refreshErr = nil
	switch {
	case len(errs) > 1:
		m.refreshErr = fmt.Errorf("%w (and %d more)", errs[0], len(errs)-1)
	case len(errs) == 1:
		m.refreshErr = errs[0]
	case msg.saveErr != nil:
		m.refreshErr = fmt.Errorf("save cache: %w", msg.saveErr)
	}
	m.syncBoard()
	m.revalidateNarrowing()
}

func (m Model) open(url string) tea.Cmd {
	sys := m.app.System
	return func() tea.Msg { return openedMsg{url: url, err: sys.OpenBrowser(url)} }
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	since := m.status.gen
	next, cmd := m.update(msg)
	m = next.(Model)
	m.syncDetail()
	m.syncConversation()
	if expire := m.expireIfNew(since); expire != nil {
		cmd = tea.Batch(cmd, expire)
	}
	if spinCmd := m.spinIfBusy(); spinCmd != nil {
		cmd = tea.Batch(cmd, spinCmd)
	}
	return m, cmd
}

// update handles msg; Update wraps it to keep the detail viewport in sync.
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.tooSmall() {
		if next, cmd, handled := m.updateTooSmall(msg); handled {
			return next, cmd
		}
	}
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		m.hasColor = msg.Convert(mochaBase) != nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
	case tea.ModeReportMsg:
		if reportsGraphemes(msg) {
			m.graphemes = true
		}
	case refreshMsg:
		m.applyRefresh(msg)
	case tickMsg:
		return m, tea.Batch(m.startRefresh(), m.tick())
	case spinMsg:
		return m.spun()
	case createdMsg:
		return m.created(msg), nil
	case reposMsg:
		m = m.gotRepos(msg)
	case linkedMsg:
		m = m.linked(msg)
	case openedMsg:
		if msg.err != nil {
			m.showError(fmt.Sprintf("Could not open %s: %v", msg.url, msg.err))
		} else {
			m.showOutcome("Opened " + msg.url)
		}
	case statusSetMsg:
		m.statusSet(msg)
	case copiedMsg:
		return m.copied(msg)
	case copyStatusMsg:
		m.showOutcome(msg.status)
	case statusExpiredMsg:
		m.expired(msg)
	case assignedMsg:
		m = m.assigned(msg)
	case commentedMsg:
		return m.commented(msg).conversationCommented(msg)
	case conversationMsg:
		m = m.conversationLoaded(msg)
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		return m.updateMouse(msg.(tea.MouseMsg))
	case tea.PasteMsg:
		if m.composing && !m.sending {
			var cmd tea.Cmd
			m.composer, cmd = m.composer.Update(msg)
			return m, cmd
		}
		if m.linking != nil && m.linking.confirm == "" {
			p := *m.linking
			var cmd tea.Cmd
			p.filter, cmd = p.filter.Update(msg)
			p.cursor = 0
			m.linking = &p
			return m, cmd
		}
	case tea.KeyPressMsg:
		if m.composing {
			return m.updateComposer(msg)
		}
		if m.conv.open {
			return m.updateConversation(msg)
		}
		if m.picker != nil {
			return m.updatePicker(msg)
		}
		if m.copying != nil {
			return m.updateCopyMenu(msg)
		}
		if m.form != nil {
			return m.updateCreate(msg)
		}
		if m.linking != nil {
			return m.updateLinkPicker(msg)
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
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Refresh):
		return m, m.startRefresh()
	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
	case key.Matches(msg, m.keys.Issues):
		m.showTab(tabIssues)
	case key.Matches(msg, m.keys.PRs):
		m.showTab(tabPRs)
	case key.Matches(msg, m.keys.Today):
		m.showTab(tabToday)
	case key.Matches(msg, m.keys.NextTab):
		m.showTab((m.tab + 1) % tab(len(tabs)))
	case key.Matches(msg, m.keys.PrevTab):
		m.showTab((m.tab + tab(len(tabs)) - 1) % tab(len(tabs)))
	case key.Matches(msg, m.keys.Right):
		m.moveSide(true)
	case key.Matches(msg, m.keys.Left):
		m.moveSide(false)
	case inSidebar && key.Matches(msg, m.keys.Up):
		m.moveCursor(-1)
	case inSidebar && key.Matches(msg, m.keys.Down):
		m.moveCursor(1)
	case inSidebar && key.Matches(msg, m.keys.Select) && len(m.nodes()) > 0:
		m.selectNode(m.cursor)
		m.focus = focusList
	case m.focus == focusList && key.Matches(msg, m.keys.Select):
		if _, ok := m.highlighted(); ok {
			m.focus = focusDetail
		}
	case m.focus == focusDetail && key.Matches(msg, m.keys.Select):
		if r, ok := m.highlighted(); ok {
			return m.openConversation(r)
		}
	case m.focus == focusDetail && key.Matches(msg, m.keys.Clear):
		m.focus = focusList
	case m.focus == focusDetail && key.Matches(msg, m.keys.Up):
		m.scrollDetail(-1)
	case m.focus == focusDetail && key.Matches(msg, m.keys.Down):
		m.scrollDetail(1)
	case m.focus == focusDetail && key.Matches(msg, m.keys.PageUp):
		m.scrollDetail(-m.detailPage())
	case m.focus == focusDetail && key.Matches(msg, m.keys.PageDown):
		m.scrollDetail(m.detailPage())
	case !inSidebar && key.Matches(msg, m.keys.Up):
		m.sel[m.tab] = max(m.sel[m.tab]-1, 0)
	case !inSidebar && key.Matches(msg, m.keys.Down):
		m.sel[m.tab] = max(min(m.sel[m.tab]+1, len(m.rows())-1), 0)
	case listTab && m.scoped() && key.Matches(msg, m.keys.Scope):
		m.all = !m.all
		m.sel[m.tab] = 0
	case listTab && key.Matches(msg, m.keys.Filter):
		m.filtering = true
		return m, m.filter.Focus()
	case key.Matches(msg, m.keys.Clear):
		m.clearFilter()
	case !m.myWork && key.Matches(msg, m.keys.New):
		return m.openCreate()
	case key.Matches(msg, m.keys.Link):
		return m.openLinkPicker()
	case key.Matches(msg, m.keys.Open):
		if r, ok := m.highlighted(); ok {
			return m, m.open(r.Item.URL)
		}
	case inSidebar && key.Matches(msg, m.keys.Copy):
		return m.copyProject()
	case key.Matches(msg, m.keys.Copy):
		return m.openCopyMenu(), nil
	case key.Matches(msg, m.keys.Status):
		if r, ok := m.highlighted(); ok {
			if !r.Item.InProject() {
				m.showOutcome(r.Item.Key() + " is not in " + notInWhat(r.Board) + ", so it has no Status")
				return m, nil
			}
			return m.openStatusPicker(r.Board, r.Item), nil
		}
	case key.Matches(msg, m.keys.Assign):
		if r, ok := m.highlighted(); ok {
			m.assigning++
			m.showInFlight("Assigning " + r.Item.Key())
			return m, m.assign(r)
		}
	case key.Matches(msg, m.keys.Comment):
		if r, ok := m.highlighted(); ok {
			return m.openComposer(r)
		}
	}
	return m, nil
}

// showTab opens tab t. The detail belongs to the item it shows, so leaving
// its tab returns the focus to the list.
func (m *Model) showTab(t tab) {
	if t != m.tab && m.focus == focusDetail {
		m.focus = focusList
	}
	m.tab = t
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

// footer is the status line (if any) over the help line.
func (m Model) footer() string {
	footer := m.helpLine()
	if status := m.statusLine(); status != "" {
		footer = ansi.Truncate(status, m.width, "…") + "\n" + footer
	}
	return footer
}

// helpLine is the footer's keys in one line of the terminal's width: the
// tail whole when it fits, the keys before it truncated with "…". (help
// truncates too, but overflows when even its ellipsis does not fit.)
func (m Model) helpLine() string {
	keys, tail := m.footerKeys()
	line := m.help.ShortHelpView(keys)
	if len(tail) == 0 {
		return ansi.Truncate(line, m.width, "…")
	}
	end := m.help.ShortHelpView(tail)
	sep := m.help.Styles.ShortSeparator.Render(m.help.ShortSeparator)
	if room := m.width - ansi.StringWidth(end) - ansi.StringWidth(sep); line != "" && room > 0 {
		end = ansi.Truncate(line, room, "…") + sep + end
	}
	return ansi.Truncate(end, m.width, "…")
}

// bodyHeight is the height of the panes between the tab bar and the footer.
func (m Model) bodyHeight() int {
	return max(m.height-lipgloss.Height(m.viewTabs())-lipgloss.Height(m.footer()), 3)
}

// listWidth is the width of the list and detail panes, right of the sidebar.
func (m Model) listWidth() int { return max(m.width-m.sidebarOnScreen(), 10) }

func (m Model) View() tea.View {
	tabBar := m.viewTabs()
	footer := m.footer()
	bodyHeight := m.bodyHeight()

	var body string
	switch {
	case m.tooSmall():
	case m.help.ShowAll:
		mouse := mouseHelp
		if m.conv.open {
			mouse = conversationMouseHelp
		}
		overlay := pane.BorderForeground(mochaBlue).Render(heading.Render("Keys") + "\n\n" + m.help.FullHelpView(m.fullHelp()) +
			"\n\n" + muted.Render(mouse))
		body = lipgloss.Place(m.width, bodyHeight, lipgloss.Center, lipgloss.Center, overlay)
	case m.conv.open:
		body = m.viewConversation(m.width, bodyHeight)
	default:
		listWidth := m.listWidth()
		var sidebar string
		if m.sidebarOnScreen() > 0 {
			lines, _ := m.sidebarLines(sidebarWidth - 4)
			sidebar = m.paneFor(focusSidebar).Width(sidebarWidth).Height(bodyHeight).
				Render(strings.Join(lines, "\n"))
		}
		var main string
		switch {
		case m.form != nil:
			main = m.viewCreate(listWidth, bodyHeight)
		case m.linking != nil:
			main = m.viewLinkPicker(listWidth, bodyHeight)
		case m.listTab():
			main = m.viewList(listWidth, bodyHeight, m.listContent(listWidth-4))
		default:
			main = m.paneFor(focusList).Width(listWidth).Height(bodyHeight).
				Render(heading.Render(ansi.Truncate(m.title(), listWidth-4, "…")) + "\n" + muted.Render(tabs[m.tab].empty))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, main)
	}

	screen := lipgloss.JoinVertical(lipgloss.Left, tabBar, body, footer)
	if m.tooSmall() {
		screen = m.viewTooSmall()
	}
	v := tea.NewView(screen)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.hasColor {
		v.BackgroundColor, v.ForegroundColor = mochaBase, mochaText
	}
	return v
}

// statusLine is the last action's outcome on the left and the refresh state
// on the right, which gets at most half the width when both are shown.
func (m Model) statusLine() string {
	var state string
	switch {
	case m.refreshing:
		state = m.glyph() + "Refreshing"
	case m.refreshErr != nil:
		state = cross() + "Refresh failed: " + m.text(m.refreshErr.Error())
	case !m.updated.IsZero():
		state = "Updated " + m.updated.Format("15:04")
	}
	status := m.statusText()
	if status == "" || state == "" {
		return status + state
	}
	state = ansi.Truncate(state, m.width/2, "…")
	left := ansi.Truncate(status, max(m.width-ansi.StringWidth(state)-1, 0), "…")
	return left + strings.Repeat(" ", max(m.width-ansi.StringWidth(left)-ansi.StringWidth(state), 1)) + state
}

// title is the list heading: the tab and the current project, or the
// current pinned repository followed, on an item tab whose kind has more
// open items than its board holds, by how many GitHub returned of how
// many are open ("100 of 1.2k"); an issue created since is listed but not
// counted.
func (m Model) title() string {
	title := tabs[m.tab].title
	switch {
	case m.myWork:
		title += " · My work"
	case m.currentRepo != "":
		title += " · " + m.text(m.currentRepo)
		if b, ok := m.replay.Base().RepoBoard(m.currentRepo); ok && tabs[m.tab].kind != "" {
			kind := tabs[m.tab].kind
			if total, held := b.Repo.Total(kind), len(b.Select(board.Query{Kind: kind, All: true})); total > held {
				title += fmt.Sprintf(" · %d of %s", held, count(total))
			}
		}
	case m.current >= 0:
		p := m.pins[m.current]
		title += " · " + m.text(p.Ref()+" "+p.Title)
	}
	return title
}

// scoped reports whether the mine/all scope (`m`) applies to the current
// tab: everywhere but My work's item tabs, which are always mine.
func (m Model) scoped() bool { return !m.myWork || tabs[m.tab].kind == "" }

// count is n for a heading: as is below 1000, else in thousands with one
// decimal, rounded down ("1.2k", "12k" from 10,000 on).
func count(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 10000:
		return strings.TrimSuffix(fmt.Sprintf("%d.%d", n/1000, n%1000/100), ".0") + "k"
	}
	return fmt.Sprintf("%dk", n/1000)
}

// notInWhat names what a row of b whose item is not in a project is not
// in: b's project, or on a pinned repository's board or My work any pinned
// project.
func notInWhat(b board.Board) string {
	if b.Repo != nil || b.Ref() == "" {
		return "a pinned project"
	}
	return "project " + b.Ref()
}

// narrowing is " › <repo>" while the lists are narrowed to a project
// repository, else "".
func (m Model) narrowing() string {
	if m.narrow == "" {
		return ""
	}
	return " › " + m.text(m.narrow)
}

func (m Model) paneFor(f focus) lipgloss.Style {
	if m.visibleFocus() == f {
		return focusedPane
	}
	return pane
}

// visibleFocus accounts for forms and menus that intercept keys.
func (m Model) visibleFocus() focus {
	switch {
	case m.form != nil || m.linking != nil:
		return focusList
	case m.picker != nil || m.copying != nil || m.composing:
		return focusDetail
	default:
		return m.focus
	}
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

// failures are the errors of the pinned projects that failed to load, in
// pin order, then of the My work searches that failed, in profile order,
// then with repos those of the pinned repositories. Errors with the same
// text count once: every project of a
// profile whose token lacks a scope fails with the same
// project.ProfileError.
func (m Model) failures(repos bool) []error {
	var errs []error
	seen := map[string]bool{}
	refs := make([]string, 0, len(m.cfg.Pinned)+len(m.cfg.Profiles)+len(m.cfg.PinnedRepos))
	for _, p := range m.cfg.Pinned {
		refs = append(refs, p.Ref())
	}
	for _, p := range m.cfg.Profiles {
		refs = append(refs, board.MyWorkKey(p))
	}
	if repos {
		for _, r := range m.cfg.PinnedRepos {
			refs = append(refs, r.Repo())
		}
	}
	for _, ref := range refs {
		if err := m.failed[ref]; err != nil && !seen[err.Error()] {
			seen[err.Error()] = true
			errs = append(errs, err)
		}
	}
	return errs
}
