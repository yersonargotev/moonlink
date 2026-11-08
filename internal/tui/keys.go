package tui

import "charm.land/bubbles/v2/key"

// keyMap is the single definition of MoonLink's TUI key bindings. The help
// view renders it, so a binding added here shows up in `?` automatically.
type keyMap struct {
	Issues key.Binding
	PRs    key.Binding
	Today  key.Binding
	Help   key.Binding
	Quit   key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Issues: key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "issues")),
		PRs:    key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "pull requests")),
		Today:  key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "today")),
		Help:   key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
		Quit:   key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// ShortHelp implements help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding { return []key.Binding{k.Help, k.Quit} }

// FullHelp implements help.KeyMap. Each inner slice is one column.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Issues, k.PRs, k.Today},
		{k.Help, k.Quit},
	}
}
