package tui_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// lastLine is the final screen's bottom line, without styling.
func lastLine(t *testing.T, tm *teatest.TestModel) string {
	t.Helper()
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	lines := strings.Split(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content, "\n")
	return strings.TrimSpace(ansi.Strip(lines[len(lines)-1]))
}

func TestTheFooterOffersItemActionsOnlyWhenAnItemIsHighlighted(t *testing.T) {
	// acme/12 holds only bob's items, so alice's mine scope hides them all.
	sys := pinnedSystem(t, pinnedConfig)
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.RoadmapBoard("bob"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	press(tm, "l")
	if got, want := lastLine(t, tm), "← sidebar • / filter • m mine/all • ? more • q quit"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
}
