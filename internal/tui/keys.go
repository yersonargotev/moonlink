package tui

import "charm.land/bubbles/v2/key"

// keyMap is the single definition of MoonLink's TUI key bindings. The help
// view renders it, so a binding added here shows up in `?` automatically.
type keyMap struct {
	Up     key.Binding
	Down   key.Binding
	Select key.Binding
	Focus  key.Binding
	Issues key.Binding
	PRs    key.Binding
	Today  key.Binding
	Help   key.Binding
	Quit   key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Up:     key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
		Down:   key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
		Select: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select")),
		Focus:  key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "sidebar/list")),
		Issues: key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "issues")),
		PRs:    key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "pull requests")),
		Today:  key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "today")),
		Help:   key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
		Quit:   key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// ShortHelp implements help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding { return []key.Binding{k.Focus, k.Help, k.Quit} }

// FullHelp implements help.KeyMap. Each inner slice is one column.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Select, k.Focus},
		{k.Issues, k.PRs, k.Today},
		{k.Help, k.Quit},
	}
}
