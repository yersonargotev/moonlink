package tui_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

func waitStatus(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(text)) },
		teatest.WithDuration(2*time.Second))
}

func ctrlS(tm *teatest.TestModel) { tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) }

// acme/api#5 (assigned to bob) is the second row of the whole project.
func TestAAssignsTheProfileUserToTheHighlightedIssue(t *testing.T) {
	tm, _, gh := startBoardsGH(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "mja")
	waitStatus(t, tm, "alice to acme/api#5") // not "Assigned": the renderer redraws only past "Assign"

	if got, want := gh.Mutations(), []string{"tok-alice AddAssignee I_2 alice"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	quitAndGolden(t, tm) // detail lists bob, alice
}

func TestAOnAnIssueAlreadyAssignedToMeIsANoOp(t *testing.T) {
	tm, _, gh := startBoardsGH(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "a") // acme/web#18 is assigned to Alice
	waitStatus(t, tm, "already assigned")

	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
	quitAndGolden(t, tm)
}

func TestCOpensAMultilineComposer(t *testing.T) {
	tm, _ := startBoards(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "cOn it\rq soon")
	ctrlCAndGolden(t, tm) // q is typed into the comment
}

func TestCtrlSSubmitsTheCommentAndTheDetailCountsIt(t *testing.T) {
	tm, _, gh := startBoardsGH(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "cOn it\rsoon")
	ctrlS(tm)
	waitStatus(t, tm, "issuecomment-1") // the renderer only redraws what changed after "Commenting…"

	if got, want := gh.Mutations(), []string{`tok-alice AddComment I_1 "On it\nsoon"`}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	quitAndGolden(t, tm) // composer closed, detail shows 1 comment
}

func TestEscCancelsTheComment(t *testing.T) {
	tm, _, gh := startBoardsGH(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "cdraft\x1b")
	ctrlS(tm) // no longer composing: ignored

	quitAndGolden(t, tm)
	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
}

func TestCtrlSOnABlankCommentKeepsTheComposer(t *testing.T) {
	tm, _, gh := startBoardsGH(t)
	press(tm, "\r\t")
	waitLoaded(t, tm)
	press(tm, "c \r")
	ctrlS(tm)
	waitStatus(t, tm, "comment is empty")

	ctrlCAndGolden(t, tm)
	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
}
