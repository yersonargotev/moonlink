package desktop

import (
	"encoding/json"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/yersonargotev/moonlink/internal/app"
)

// The desktop app remembers where the user left it in its own file in
// Application Support/MoonLink. Profiles and pinned projects stay in the
// configuration the CLI owns (ConfigDir()/moonlink/config.yaml): on a
// case-insensitive APFS volume that is the same directory, so the state
// file has a name of its own and nothing here touches config.yaml.
const stateFile = "desktop-state.json"

// Tab is one of the views the list Pane shows (GLOSSARY.md).
type Tab string

// The Tabs, in the order of the tab list and of ⌘1, ⌘2, and ⌘3.
const (
	TabIssues Tab = "issues"
	TabPRs    Tab = "prs"
	TabToday  Tab = "today"
)

// Tabs are the Tabs in order.
var Tabs = []Tab{TabIssues, TabPRs, TabToday}

// Label is the Tab's name in the tab list and the View menu.
func (t Tab) Label() string {
	switch t {
	case TabIssues:
		return "Issues"
	case TabPRs:
		return "PRs"
	case TabToday:
		return "Today"
	}
	return string(t)
}

// UIState is what the frontend remembers between launches: the selected
// Source (a pinned project, a pinned repository, or My work; the zero
// Source before one was chosen), the Tab ("" before one was chosen), and
// the Pane sizes in pixels, by Pane name.
type UIState struct {
	Source Source         `json:"source"`
	Tab    Tab            `json:"tab"`
	Panes  map[string]int `json:"panes"`
}

// savedUI is UIState as the state file holds it: a file saved before
// there were Sources names the selected pinned project in project.
type savedUI struct {
	UIState
	Project string `json:"project,omitempty"`
}

// Frame is the window's position, from the top-left corner of the
// primary screen, and size, in points.
type Frame struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type state struct {
	UI     savedUI `json:"ui"`
	Window *Frame  `json:"window,omitempty"`
}

// stateMu serializes the read-modify-write of the state file: the
// frontend saves the UI state while the window saves its frame.
var stateMu sync.Mutex

func statePath(sys app.System) string {
	return filepath.Join(sys.ConfigDir(), "MoonLink", stateFile)
}

// loadState reads the state file. A missing or unreadable one is the
// zero state, so the app opens with its defaults; a corrupt one is logged
// and kept aside as desktop-state.json.bad before the next save replaces it.
func loadState(sys app.System) state {
	var st state
	path := statePath(sys)
	if data, err := sys.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &st); err != nil {
			st = state{}
			bad := path + ".bad"
			slog.Warn("corrupt desktop state, starting over", "file", path, "err", err, "kept", bad)
			if err := sys.WriteFile(bad, data, 0o600); err != nil {
				slog.Warn("keep the corrupt desktop state", "file", bad, "err", err)
			}
		}
	}
	if st.UI.Source == (Source{}) && st.UI.Project != "" {
		st.UI.Source = Source{Kind: SourceProject, Ref: st.UI.Project}
	}
	st.UI.Project = ""
	if st.UI.Panes == nil {
		st.UI.Panes = map[string]int{}
	}
	return st
}

func updateState(sys app.System, change func(*state)) error {
	stateMu.Lock()
	defer stateMu.Unlock()
	st := loadState(sys)
	change(&st)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return sys.WriteFile(statePath(sys), append(data, '\n'), 0o600)
}

// UIState is what the frontend saved last, or the zero state.
func (s *Service) UIState() UIState {
	stateMu.Lock()
	defer stateMu.Unlock()
	return loadState(s.app.System).UI.UIState
}

// SaveUIState remembers u for the next launch.
func (s *Service) SaveUIState(u UIState) error {
	return updateState(s.app.System, func(st *state) { st.UI = savedUI{UIState: u} })
}

// WindowFrame is the window's frame when it last moved or resized; ok is
// false before the first one.
func WindowFrame(sys app.System) (f Frame, ok bool) {
	stateMu.Lock()
	defer stateMu.Unlock()
	st := loadState(sys)
	if st.Window == nil || st.Window.Width <= 0 || st.Window.Height <= 0 {
		return Frame{}, false
	}
	return *st.Window, true
}

// SaveWindowFrame remembers the window's frame for the next launch.
func SaveWindowFrame(sys app.System, f Frame) error {
	return updateState(sys, func(st *state) { st.Window = &f })
}
