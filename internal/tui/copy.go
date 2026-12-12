package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
)

// Copying (`y`): on a list tab, `y` opens the copy menu for the highlighted
// item, shown in place of the detail pane: the item's URL (`y` again, so
// `yy` is the fast path), its item reference, its repo, its project, and
// (issues) up to nine linked pull requests. Options without a value are
// left out. In the sidebar, `y` copies the highlighted project's URL (or
// the highlighted project repository's) at once.
//
// The value goes to the OS clipboard through app.System when the session is
// local; over SSH, or when that fails, it goes to the terminal as OSC 52
// (also wrapped for tmux passthrough inside tmux). OSC 52 cannot confirm
// delivery, so its status message says the value was sent, not copied.
// Its success message is an outcome, which expires (status_line.go).

// copyMenu is the open copy menu for one item.
type copyMenu struct {
	item    app.Item
	options []board.CopyTarget
}

// copiedMsg reports a native clipboard copy of value.
type copiedMsg struct {
	value string
	err   error
}

// openCopyMenu opens the copy menu for the highlighted item, if any.
func (m Model) openCopyMenu() Model {
	if r, ok := m.highlighted(); ok {
		m.copying = &copyMenu{item: r.Item, options: r.Board.CopyTargets(r.Item)}
	}
	return m
}

// copyProject copies the URL of the project under the sidebar cursor, or
// of the project repository under it (taken from one of its items' URLs),
// or of the pinned repository under it (on its profile's host).
func (m Model) copyProject() (Model, tea.Cmd) {
	n := m.cursorNode()
	switch {
	case n.kind == nodeRepo:
		owner, _, _ := strings.Cut(n.repo, "/")
		saved := ""
		if i := slices.IndexFunc(m.repos, func(r config.PinnedRepo) bool { return sameRepo(r.Repo(), n.repo) }); i >= 0 {
			saved = m.repos[i].Profile
		}
		host := config.DefaultHost
		if p, ok := m.cfg.RepoProfile(owner, saved); ok {
			host = p.Host
		}
		return m, m.copy("https://" + host + "/" + n.repo)
	case n.kind == nodeMyWork || len(m.pins) == 0: // My work has no link of its own
		return m, nil
	}
	ref := m.pins[m.cursor.pin].Ref()
	b, ok := m.replay.Snapshot().Board(ref)
	if !ok || b.Project.URL == "" {
		m.showOutcome("Project " + ref + " is not loaded yet")
		return m, nil
	}
	if m.cursor.kind == nodeProjectRepo {
		repo := m.cursor.repo
		for _, it := range b.Items {
			if u := board.RepoURL(it); u != "" && sameRepo(it.Repo, repo) {
				return m, m.copy(u)
			}
		}
		m.showOutcome("No URL known for " + repo)
		return m, nil
	}
	return m, m.copy(b.Project.URL)
}

// updateCopyMenu handles keys while the copy menu is open: an option's key
// copies it, esc closes, ctrl+c still quits.
func (m Model) updateCopyMenu(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k := msg.String(); k {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.copying = nil
	default:
		for _, o := range m.copying.options {
			if o.Key == k {
				m.copying = nil
				return m, m.copy(o.Value)
			}
		}
	}
	return m, nil
}

// remote reports whether MoonLink runs over SSH, where the OS clipboard is
// the remote machine's.
func (m Model) remote() bool {
	sys := m.app.System
	return sys.Getenv("SSH_TTY") != "" || sys.Getenv("SSH_CONNECTION") != ""
}

// copy puts value on the clipboard: natively when local (copiedMsg
// reports back), otherwise through the terminal.
func (m Model) copy(value string) tea.Cmd {
	if m.remote() {
		return m.sendToTerminal(value)
	}
	sys := m.app.System
	return func() tea.Msg { return copiedMsg{value: value, err: sys.CopyToClipboard(value)} }
}

// sendToTerminal sends value as OSC 52, also wrapped for tmux inside tmux,
// and reports it as sent.
func (m Model) sendToTerminal(value string) tea.Cmd {
	cmds := []tea.Cmd{tea.SetClipboard(value)}
	if m.app.System.Getenv("TMUX") != "" {
		cmds = append(cmds, tea.Raw(ansi.TmuxPassthrough(ansi.SetSystemClipboard(value))))
	}
	status := "Sent " + value + " to the terminal clipboard"
	return tea.Batch(append(cmds, func() tea.Msg { return copyStatusMsg{status} })...)
}

// copyStatusMsg shows a copy's success status.
type copyStatusMsg struct{ status string }

// copied handles a native copy's outcome: on failure the value goes to the
// terminal instead.
func (m Model) copied(msg copiedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.sendToTerminal(msg.value)
	}
	m.showOutcome("Copied " + msg.value)
	return m, nil
}

// keyStyle marks the key that picks a copy option.
var keyStyle = lipgloss.NewStyle().Bold(true)

// viewCopyMenu renders the copy menu in the detail pane's inner height:
// one line per option with its value, linked pull requests packed on the
// lines left (repo omitted when it is the item's own).
func (m Model) viewCopyMenu(width int) string {
	c := m.copying
	item := m.shownItem(c.item)
	lines := []string{headLine("Copy · "+item.Key()+" "+item.Title, "esc", width)}
	var prs []string
	for _, o := range c.options {
		if strings.HasPrefix(o.Label, "PR ") {
			prs = append(prs, keyStyle.Render(o.Key)+" "+strings.TrimPrefix(m.text(strings.TrimPrefix(o.Label, "PR ")), item.Repo))
			continue
		}
		line := keyStyle.Render(o.Key) + "  " + pad(o.Label, 10) + muted.Render(m.text(o.Value))
		lines = append(lines, ansi.Truncate(line, width, "…"))
	}
	if len(prs) > 0 {
		room := max(m.detailHeight()-2-len(lines), 1)
		wrapped := strings.Split(ansi.Wrap("PRs  "+strings.Join(prs, "  "), width, ""), "\n")
		if len(wrapped) > room {
			wrapped = wrapped[:room]
			wrapped[room-1] = ansi.Truncate(wrapped[room-1], width-1, "") + "…"
		}
		lines = append(lines, wrapped...)
	}
	return strings.Join(lines, "\n")
}
