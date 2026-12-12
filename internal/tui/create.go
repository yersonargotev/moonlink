package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/today"
)

// createForm is the new issue form `n` opens over the main pane. Repo and
// Status are choices moved with ←/→ (Repo starts at the narrowed project
// repository, if any); Title and Body take text. tab and
// shift+tab move between fields, ctrl+s submits through board.Create, esc
// cancels. In a pinned repository the form creates in that repository
// only, through board.CreateInRepo, and has no Status field.
type createForm struct {
	ref        string    // project or pinned repository the form creates in
	repos      []string  // board.Repos, or the pinned repository
	fields     formField // how many fields the form has: fieldCount, or fieldStatus without Status
	repo       int
	title      textinput.Model
	body       textarea.Model
	statuses   []string // "" (no status) then the Status options
	status     int
	field      formField
	submitting bool
	err        error // last validation or creation error
}

type formField int

const (
	fieldRepo formField = iota
	fieldTitle
	fieldBody
	fieldStatus
	fieldCount
)

// createdMsg is the outcome of submitting the form for project ref.
type createdMsg struct {
	ref  string
	item app.Item
	err  error
}

// newCreateForm is the form for b, proposing repo (the narrowed project
// repository, or "") when it is one of b's repositories. On a pinned
// repository's board it is the form for that repository, without Status.
func newCreateForm(b *board.Board, repo string) *createForm {
	f := &createForm{ref: b.Ref(), repos: b.Repos(), statuses: []string{""}, fields: fieldCount}
	if b.Repo != nil {
		f.repos, f.fields = []string{b.Repo.Name}, fieldStatus
	}
	f.repo = max(slices.IndexFunc(f.repos, func(r string) bool { return strings.EqualFold(r, repo) }), 0)
	for _, o := range b.Status.Options {
		f.statuses = append(f.statuses, o.Name)
	}
	f.title = newTextInput()
	f.title.Prompt = ""
	f.body = newTextArea()
	f.body.Prompt = ""
	f.body.ShowLineNumbers = false
	f.body.SetHeight(4)
	return f
}

// focus focuses the text input of the current field, if any.
func (f *createForm) focus() tea.Cmd {
	f.title.Blur()
	f.body.Blur()
	switch f.field {
	case fieldTitle:
		return f.title.Focus()
	case fieldBody:
		return f.body.Focus()
	}
	return nil
}

func (m Model) openCreate() (tea.Model, tea.Cmd) {
	if m.board == nil {
		m.showOutcome("Select a project first")
		return m, nil
	}
	m.form = newCreateForm(m.board, m.narrow)
	return m, nil
}

func (m Model) updateCreate(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := m.form
	if f.submitting {
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.form = nil
		return m, nil
	case "ctrl+s":
		f.submitting, f.err = true, nil
		return m, m.create(board.IssueDraft{
			Title: f.title.Value(), Body: f.body.Value(), Status: f.statuses[f.status], Repo: f.repoName(),
		})
	case "tab":
		f.field = (f.field + 1) % f.fields
		return m, f.focus()
	case "shift+tab":
		f.field = (f.field + f.fields - 1) % f.fields
		return m, f.focus()
	}
	var cmd tea.Cmd
	switch f.field {
	case fieldRepo:
		f.repo = choose(msg, f.repo, len(f.repos))
	case fieldStatus:
		f.status = choose(msg, f.status, len(f.statuses))
	case fieldTitle:
		if msg.String() == "enter" {
			f.field = fieldBody
			return m, f.focus()
		}
		f.title, cmd = f.title.Update(msg)
	case fieldBody:
		f.body, cmd = f.body.Update(msg)
	}
	return m, cmd
}

// choose moves a choice index with ←/→ (or h/l), wrapping around.
func choose(msg tea.KeyPressMsg, i, n int) int {
	if n == 0 {
		return 0
	}
	switch msg.String() {
	case "right", "l":
		return (i + 1) % n
	case "left", "h":
		return (i + n - 1) % n
	}
	return i
}

func (f *createForm) repoName() string {
	if len(f.repos) == 0 {
		return ""
	}
	return f.repos[f.repo]
}

func (m Model) create(n board.IssueDraft) tea.Cmd {
	a, cfg, b := m.app, m.cfg, *m.board
	return func() tea.Msg {
		var it app.Item
		var err error
		if b.Repo != nil {
			it, _, err = board.CreateInRepo(context.Background(), a, cfg, n)
		} else {
			it, err = board.Create(context.Background(), a, b, n)
		}
		return createdMsg{ref: b.Ref(), item: it, err: err}
	}
}

// created applies a submission's outcome: a validation or creation error
// stays in the form; otherwise the form closes, an issue that made it into
// the project joins the list and is highlighted, and m.status reports what
// happened (including a partial failure with the issue URL).
func (m Model) created(msg createdMsg) Model {
	var partial *board.PartialError
	if msg.err != nil && !errors.As(msg.err, &partial) {
		if m.form != nil && m.form.ref == msg.ref {
			m.form.submitting, m.form.err = false, msg.err
		}
		return m
	}
	m.form = nil
	if msg.err != nil {
		m.showError(msg.err.Error())
	} else {
		m.showOutcome("Created " + msg.item.Key() + " " + msg.item.URL)
	}
	// A project's issue joins its board once added to the project (ID).
	if m.board == nil || m.board.Ref() != msg.ref || m.board.Repo == nil && msg.item.ID == "" {
		return m
	}
	// A local edit, settled at once: it shows the issue until a refresh
	// started after now lists it.
	id := m.addEdit(msg.ref, func(b board.Board) board.Board { return b.WithItem(msg.item) })
	m.settleEdit(id, true)
	b := *m.board
	m.tab, m.focus = tabIssues, focusList
	m.clearFilter()
	if !board.Mine(msg.item, b.Profile.User) {
		m.all = true
	}
	m.sel[m.tab] = slices.IndexFunc(m.rows(), func(r today.Row) bool { return strings.EqualFold(r.Item.Key(), msg.item.Key()) })
	return m
}

// viewCreate renders the form in the main pane.
func (m Model) viewCreate(width, height int) string {
	f := m.form
	inner := width - 4
	label := func(fl formField, name string) string {
		mark := "  "
		if f.field == fl {
			mark = "› "
		}
		return mark + muted.Render(pad(name, 8))
	}
	choice := func(fl formField, v string) string {
		if f.field == fl {
			return "‹ " + v + " ›"
		}
		return v
	}
	status := f.statuses[f.status]
	if status == "" {
		status = app.NoStatus
	}
	f.title.SetWidth(inner - 12)
	f.body.SetWidth(inner - 10)
	bodyLines := strings.Split(f.body.View(), "\n")
	lines := []string{
		heading.Render(ansi.Truncate("New issue · "+m.text(f.ref), inner, "…")),
		"",
		label(fieldRepo, "Repo") + choice(fieldRepo, m.text(f.repoName())),
		label(fieldTitle, "Title") + f.title.View(),
		label(fieldBody, "Body") + bodyLines[0],
	}
	for _, l := range bodyLines[1:] {
		lines = append(lines, strings.Repeat(" ", 10)+l)
	}
	if f.fields > fieldStatus {
		lines = append(lines, label(fieldStatus, "Status")+choice(fieldStatus, m.text(status)))
	}
	lines = append(lines, "")
	switch {
	case f.submitting:
		lines = append(lines, m.glyph()+muted.Render("Creating"))
	case f.err != nil:
		lines = append(lines, strings.Split(ansi.Wrap("Error: "+m.text(f.err.Error()), inner, ""), "\n")...)
	}
	lines = append(lines, muted.Render("tab next field · ←/→ choose · ctrl+s create · esc cancel"))
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, inner, "…")
	}
	return focusedPane.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}
