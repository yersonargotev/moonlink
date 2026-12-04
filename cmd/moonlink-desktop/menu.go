//go:build darwin && cgo

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// refreshEvent is the event the View → Refresh menu item (⌘R) sends the
// frontend, which refreshes as it does on its own ⌘R.
const refreshEvent = "refresh"

// menu is Wails' default macOS menu with ⌘R bound to Refresh: the default
// View menu's Reload, on the same shortcut, would reload the page instead.
func menu(wails *application.App) *application.Menu {
	m := application.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.FileMenu)
	m.AddRole(application.EditMenu)
	view := m.AddSubmenu("View")
	view.Add("Refresh").SetAccelerator("CmdOrCtrl+r").OnClick(func(*application.Context) {
		wails.Event.Emit(refreshEvent)
	})
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	m.AddRole(application.WindowMenu)
	m.AddRole(application.HelpMenu)
	return m
}
