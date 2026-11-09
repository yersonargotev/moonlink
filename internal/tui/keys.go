package tui

import "charm.land/bubbles/v2/key"

// keyMap is the single definition of MoonLink's TUI key bindings. The help
// view renders it, so a binding added here shows up in `?` automatically.
type keyMap struct {
	Up       key.Binding
	Down     key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Select   key.Binding
	Focus    key.Binding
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
		Select:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select/detail")),
		Focus:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "sidebar/list")),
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

// ShortHelp implements help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Filter, k.Scope, k.Open, k.Copy, k.Help, k.Quit}
}

// FullHelp implements help.KeyMap. Each inner slice is one column.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Select, k.Focus},
		{k.Filter, k.Clear, k.Scope, k.Open, k.Copy, k.Status, k.New, k.Link, k.Assign, k.Comment},
		{k.Issues, k.PRs, k.Today},
		{k.Refresh, k.Help, k.Quit},
	}
}
