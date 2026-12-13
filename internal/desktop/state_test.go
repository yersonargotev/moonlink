package desktop_test

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestTheAppOpensWhereTheUserLeftIt(t *testing.T) {
	a, _, _ := healthyMachine(t)
	left := desktop.UIState{Source: project("alice-labs/3"), Tab: "prs", Panes: map[string]int{"sidebar": 280, "list": 420}}
	if err := desktop.New(a).SaveUIState(left); err != nil {
		t.Fatal(err)
	}
	if err := desktop.SaveWindowFrame(a.System, desktop.Frame{X: 40, Y: 60, Width: 1280, Height: 800}); err != nil {
		t.Fatal(err)
	}

	reopened := desktop.New(a) // a new process reads what the last one saved
	if got := reopened.UIState(); !reflect.DeepEqual(got, left) {
		t.Errorf("UIState = %+v, want %+v", got, left)
	}
	if got, ok := desktop.WindowFrame(a.System); !ok || got != (desktop.Frame{X: 40, Y: 60, Width: 1280, Height: 800}) {
		t.Errorf("WindowFrame = %+v, %v; want the saved frame", got, ok)
	}
}

func TestSavingTheUIStateKeepsTheWindowFrameAndTheOtherWayAround(t *testing.T) {
	a, _, _ := healthyMachine(t)
	frame := desktop.Frame{X: 1, Y: 2, Width: 900, Height: 600}
	ui := desktop.UIState{Source: project("acme/12"), Tab: "issues", Panes: map[string]int{"sidebar": 200}}

	if err := desktop.SaveWindowFrame(a.System, frame); err != nil {
		t.Fatal(err)
	}
	if err := desktop.New(a).SaveUIState(ui); err != nil {
		t.Fatal(err)
	}
	if got, ok := desktop.WindowFrame(a.System); !ok || got != frame {
		t.Errorf("after SaveUIState, WindowFrame = %+v, %v; want %+v", got, ok, frame)
	}
	if err := desktop.SaveWindowFrame(a.System, desktop.Frame{Width: 800, Height: 500}); err != nil {
		t.Fatal(err)
	}
	if got := desktop.New(a).UIState(); !reflect.DeepEqual(got, ui) {
		t.Errorf("after SaveWindowFrame, UIState = %+v, want %+v", got, ui)
	}
}

func TestStateLivesInApplicationSupportBesideButApartFromTheCLIConfig(t *testing.T) {
	a, sys, _ := healthyMachine(t)
	config, err := sys.ReadFile(sys.ConfigDir() + "/moonlink/config.yaml")
	if err != nil {
		t.Fatal(err)
	}

	if err := desktop.New(a).SaveUIState(desktop.UIState{Source: project("acme/12")}); err != nil {
		t.Fatal(err)
	}

	if _, err := sys.ReadFile(sys.ConfigDir() + "/MoonLink/desktop-state.json"); err != nil {
		t.Errorf("state file: %v", err)
	}
	if after, _ := sys.ReadFile(sys.ConfigDir() + "/moonlink/config.yaml"); string(after) != string(config) {
		t.Errorf("config.yaml changed:\n%s", after)
	}
}

func TestAFreshOrUnreadableStateOpensWithTheDefaults(t *testing.T) {
	for name, seed := range map[string]string{"no state file": "", "garbage": "{not json"} {
		t.Run(name, func(t *testing.T) {
			sys := fake.NewSystem(t)
			if seed != "" {
				sys.Seed(t, sys.ConfigDir()+"/MoonLink/desktop-state.json", seed)
			}
			a := fake.NewApp(t, fake.WithSystem(sys))

			if got := desktop.New(a).UIState(); !reflect.DeepEqual(got, desktop.UIState{Panes: map[string]int{}}) {
				t.Errorf("UIState = %+v, want the zero state", got)
			}
			if f, ok := desktop.WindowFrame(a.System); ok {
				t.Errorf("WindowFrame = %+v, want none", f)
			}
		})
	}
}

func TestAProjectPinnedFromTheCLIAppearsInTheApp(t *testing.T) {
	a, sys, gh := healthyMachine(t)
	s := desktop.New(a)
	if err := s.SaveUIState(desktop.UIState{Source: project("acme/12")}); err != nil {
		t.Fatal(err)
	}
	ops := fake.RoadmapBoard("alice-acme")
	ops.Project = app.Project{ID: "PVT_7", Owner: "acme", Number: 7, Title: "Ops", URL: "https://github.com/orgs/acme/projects/7"}
	gh.SetBoard("github.com", "tok-acme", ops)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfiles+"  - owner: acme\n    number: 7\n")

	got, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	var refs []string
	for _, p := range got.Projects {
		refs = append(refs, p.Ref)
	}
	if want := []string{"acme/12", "acme/7", "alice-labs/3"}; !reflect.DeepEqual(refs, want) {
		t.Errorf("Projects = %v, want %v", refs, want)
	}
}

func TestACorruptStateFileIsLoggedAndKeptAsideBeforeTheAppStartsOver(t *testing.T) {
	log := logged(t)
	a, sys, _ := healthyMachine(t)
	path := filepath.Join(sys.ConfigDir(), "MoonLink", "desktop-state.json")
	sys.Seed(t, path, "{not json")

	if got := desktop.New(a).UIState(); got.Source != (desktop.Source{}) || got.Tab != "" || len(got.Panes) != 0 {
		t.Errorf("UIState = %+v, want the defaults", got)
	}
	if out := log.String(); !strings.Contains(out, "desktop-state.json") || !strings.Contains(out, "desktop-state.json.bad") {
		t.Errorf("log = %q, want the corrupt file and where it went", out)
	}
	if err := desktop.New(a).SaveUIState(desktop.UIState{Source: project("acme/12")}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path+".bad"); got != "{not json" {
		t.Errorf("desktop-state.json.bad = %q, want the corrupt file as it was", got)
	}
}

// The remembered selection can be My work or a pinned repository, and a
// state saved before there were Sources still opens its pinned project.
func TestTheRememberedSelectionIsASource(t *testing.T) {
	for _, src := range []desktop.Source{myWork, repo("acme/api"), project("acme/12")} {
		a, _, _ := healthyMachine(t)
		ui := desktop.UIState{Source: src, Tab: "prs", Panes: map[string]int{}}
		if err := desktop.New(a).SaveUIState(ui); err != nil {
			t.Fatal(err)
		}
		if got := desktop.New(a).UIState(); !reflect.DeepEqual(got, ui) {
			t.Errorf("UIState = %+v, want %+v", got, ui)
		}
	}

	a, sys, _ := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/MoonLink/desktop-state.json", `{"ui":{"project":"acme/12","tab":"today","panes":{"list":400}}}`)
	want := desktop.UIState{Source: project("acme/12"), Tab: "today", Panes: map[string]int{"list": 400}}
	if got := desktop.New(a).UIState(); !reflect.DeepEqual(got, want) {
		t.Errorf("UIState of an older state file = %+v, want %+v", got, want)
	}
}
