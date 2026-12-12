package tui

import (
	"slices"

	"charm.land/bubbles/v2/key"
)

// keyMap is the single definition of MoonLink's TUI key bindings. The full
// help (`?`) renders FullHelp; the footer shows footerKeys, the subset that
// acts in the current context.
type keyMap struct {
	Up       key.Binding
	Down     key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Select   key.Binding
	Right    key.Binding
	Left     key.Binding
	NextTab  key.Binding
	PrevTab  key.Binding
	Filter   key.Binding
	Clear    key.Binding
	Scope    key.Binding
	Open     key.Binding
	Copy     key.Binding
	Refresh  key.Binding
	Status   key.Binding
	New      key.Binding
	Link     key.Binding
	Assign   key.Binding
	Comment  key.Binding
	Issues   key.Binding
	PRs      key.Binding
	Today    key.Binding
	Help     key.Binding
	Quit     key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
		Down:     key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
		PageUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up detail")),
		PageDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down detail")),
		Select:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select/open")),
		Right:    key.NewBinding(key.WithKeys("l", "right"), key.WithHelp("→/l", "expand / go in")),
		Left:     key.NewBinding(key.WithKeys("h", "left"), key.WithHelp("←/h", "collapse / go out")),
		NextTab:  key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next tab")),
		PrevTab:  key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev tab")),
		Filter:   key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Clear:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter")),
		Scope:    key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "mine/all")),
		Open:     key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in browser")),
		Copy:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy link")),
		Refresh:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Status:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "change status")),
		New:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new issue")),
		Link:     key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "link repos")),
		Assign:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "assign me")),
		Comment:  key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "comment")),
		Issues:   key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "issues")),
		PRs:      key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "pull requests")),
		Today:    key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "today")),
		Help:     key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// hint is k with its help text replaced by desc, for a footer context where
// the key does something more specific than its general description.
func hint(k key.Binding, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(k.Keys()...), key.WithHelp(k.Help().Key, desc))
}

// footerKeys are the keys the footer shows: only those that act where the
// focus is, item actions first, then tail, which the footer keeps visible
// when a narrow terminal truncates the rest. Navigation lives in the full
// help (`?`). An open picker, menu, form, or composer shows its own hint,
// so the footer shows none.
func (m Model) footerKeys() (keys, tail []key.Binding) {
	k := m.keys
	tail = []key.Binding{hint(k.Help, "more"), k.Quit}
	switch {
	case m.help.ShowAll:
		return []key.Binding{hint(k.Help, "close help"), k.Quit}, nil
	case m.composing || m.picker != nil || m.copying != nil || m.form != nil || m.linking != nil:
		return nil, nil
	case m.conv.open:
		return m.conversationKeys(), tail
	case m.filtering:
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "keep filter")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter")),
		}, nil
	case m.focus == focusSidebar:
		keys = []key.Binding{hint(k.Select, "select project")}
		more := []key.Binding{hint(k.Copy, "copy project link"), k.Link, k.New}
		switch m.cursorNode().kind {
		case nodeProjectRepo:
			keys[0], more[0] = hint(k.Select, "narrow to repo"), hint(k.Copy, "copy repo link")
		case nodeRepo:
			keys[0], more = hint(k.Select, "select repo"), []key.Binding{hint(k.Copy, "copy repo link"), k.New}
		case nodeMyWork:
			keys[0], more = hint(k.Select, "select my work"), nil
		}
		keys = append(keys, m.sideKeys()...)
		return append(keys, more...), tail
	}
	keys = m.sideKeys()
	if m.focus == focusDetail {
		keys = append(keys, key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "scroll")),
			hint(k.Select, "conversation"))
	}
	if r, ok := m.highlighted(); ok {
		if r.Item.InProject() { // a related pull request has no Status
			keys = append(keys, hint(k.Status, "status"))
		}
		keys = append(keys, k.Assign, k.Comment, hint(k.Open, "open"), hint(k.Copy, "copy"))
	}
	if m.focus == focusList {
		keys = append(keys, k.Filter)
		if m.filter.Value() != "" {
			keys = append(keys, k.Clear)
		}
		if m.scoped() {
			keys = append(keys, k.Scope)
		}
	}
	return keys, tail
}

// fullHelp is the full help (`?`) for where the focus is. With My work
// current it leaves out n and L, which need a project, and, on its item
// tabs, m: My work is always mine.
func (m Model) fullHelp() [][]key.Binding {
	if m.conv.open {
		return m.keys.conversationHelp()
	}
	help := m.keys.FullHelp()
	if !m.myWork {
		return help
	}
	k := m.keys
	drop := []key.Binding{k.New, k.Link}
	if !m.scoped() {
		drop = append(drop, k.Scope)
	}
	for i, col := range help {
		help[i] = slices.DeleteFunc(col, func(b key.Binding) bool {
			return slices.ContainsFunc(drop, func(d key.Binding) bool { return d.Help().Key == b.Help().Key })
		})
	}
	return help
}

// FullHelp implements help.KeyMap. Each inner slice is one column.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Select, k.Right, k.Left},
		{k.Filter, k.Clear, k.Scope, k.Open, k.Copy, k.Status, k.New, k.Link, k.Assign, k.Comment},
		{k.Issues, k.PRs, k.Today, k.NextTab, k.PrevTab},
		{k.Refresh, k.Help, k.Quit},
	}
}
