package tui_test

import (
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestWithoutPinsTheSidebarSaysHowToPin(t *testing.T) {
	sys := pinnedSystem(t, "profiles:\n  - name: work\n    user: alice\n")
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys)))
	waitText(t, tm, "Updated 09:00") // the refresh runs without pins too
	quitAndGolden(t, tm)
}

func TestWhenMineHidesEveryItemTheListSaysToPressM(t *testing.T) {
	// acme/12 holds only bob's items, so alice's mine scope hides them all.
	for _, tc := range []struct{ name, keys string }{
		{"Issues", ""},
		{"PRs", "2"},
		{"Today", "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := pinnedSystem(t, pinnedConfig)
			gh := boardsGitHub()
			gh.SetBoard("github.com", "tok-alice", fake.RoadmapBoard("bob"))
			tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
			waitText(t, tm, "Updated 09:00")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}
