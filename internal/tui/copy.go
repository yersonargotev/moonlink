package tui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// Copying (`y`): on a list tab, `y` opens the copy menu for the highlighted
// item, shown in place of the detail pane: the item's URL (`y` again, so
// `yy` is the fast path), its item reference, its repo, its project, and
// (issues) up to nine linked pull requests. Options without a value are
// left out. In the sidebar, `y` copies the highlighted project's URL at once.
//
// The value goes to the OS clipboard through app.System when the session is
// local; over SSH, or when that fails, it goes to the terminal as OSC 52
// (also wrapped for tmux passthrough inside tmux). OSC 52 cannot confirm
// delivery, so its status message says the value was sent, not copied.
// Success messages clear after copiedFor on the app clock.

// copiedFor is how long a copy's success message stays in the status line.
const copiedFor = 4 * time.Second

// maxLinkedPRs is how many linked pull requests the copy menu offers.
const maxLinkedPRs = 9

// copyOption is one entry of the copy menu: the key that copies value.
type copyOption struct {
	key, label, value string
}

// copyMenu is the open copy menu for one item.
type copyMenu struct {
	item    app.Item
	options []copyOption
}

// copiedMsg reports a native clipboard copy of value.
type copiedMsg struct {
	value string
	err   error
}

// copyExpiredMsg clears the status line if it still shows status.
type copyExpiredMsg struct{ status string }

// copyOptions are the copy menu's entries for r's item.
func copyOptions(r today.Row) []copyOption {
	it := r.Item
	opts := []copyOption{
		{"y", "URL", it.URL},
		{"#", "Reference", it.Key()},
		{"r", "Repo", repoURL(it)},
		{"p", "Project", r.Board.Project.URL},
	}
	for i, pr := range it.PullRequests {
		if i == maxLinkedPRs {
			break
		}
		opts = append(opts, copyOption{fmt.Sprint(i + 1), "PR " + pr.Key(), pr.URL})
	}
	kept := opts[:0]
	for _, o := range opts {
		if o.value != "" {
			kept = append(kept, o)
		}
	}
	return kept
}

// repoURL is the URL of it's repository, taken from its own URL so it is
// right on any GitHub host, or "" when that URL does not name a repository.
func repoURL(it app.Item) string {
	u, err := url.Parse(it.URL)
	if err != nil || u.Host == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/" + parts[0] + "/" + parts[1]}).String()
}

// openCopyMenu opens the copy menu for the highlighted item, if any.
func (m Model) openCopyMenu() Model {
	if r, ok := m.highlighted(); ok {
		m.copying = &copyMenu{item: r.Item, options: copyOptions(r)}
	}
	return m
}

// copyProject copies the URL of the project under the sidebar cursor.
func (m Model) copyProject() (Model, tea.Cmd) {
	if len(m.pins) == 0 {
		return m, nil
	}
	ref := m.pins[m.cursor].Ref()
	b, ok := m.snap.Board(ref)
	if !ok || b.Project.URL == "" {
		m.status = "Project " + ref + " is not loaded yet"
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
			if o.key == k {
				m.copying = nil
				return m, m.copy(o.value)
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

// copyStatusMsg shows a copy's success status, which then expires.
type copyStatusMsg struct{ status string }

// copied handles a native copy's outcome: on failure the value goes to the
// terminal instead.
func (m Model) copied(msg copiedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.sendToTerminal(msg.value)
	}
	return m.showCopyStatus("Copied " + msg.value)
}

// showCopyStatus shows status and clears it after copiedFor, unless the
// status line has moved on by then.
func (m Model) showCopyStatus(status string) (Model, tea.Cmd) {
	m.status = status
	clock := m.app.Clock
	return m, func() tea.Msg {
		<-clock.After(copiedFor)
		return copyExpiredMsg{status}
	}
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
		if strings.HasPrefix(o.label, "PR ") {
			prs = append(prs, keyStyle.Render(o.key)+" "+strings.TrimPrefix(m.text(strings.TrimPrefix(o.label, "PR ")), item.Repo))
			continue
		}
		line := keyStyle.Render(o.key) + "  " + pad(o.label, 10) + muted.Render(m.text(o.value))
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
