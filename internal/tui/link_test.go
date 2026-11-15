package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// startLink is startStatus with acme's repositories scripted for alice and
// acme/web already linked to acme/12.
func startLink(t *testing.T, script func(*fake.GitHub)) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	return startStatus(t, func(gh *fake.GitHub) {
		gh.SetRepositories("github.com", "tok-alice", "acme", "acme/api", "acme/docs", "acme/web")
		b := roadmapBoard()
		b.Linked = []string{"acme/web"}
		gh.SetBoard("github.com", "tok-alice", b)
		if script != nil {
			script(gh)
		}
	})
}

func linkedRepos(t *testing.T, gh *fake.GitHub) []string {
	t.Helper()
	b, err := gh.Board(context.Background(), app.Auth{Host: "github.com", Token: "tok-alice"}, "acme", 12, app.WithRelated)
	if err != nil {
		t.Fatal(err)
	}
	return b.Linked
}

func TestLOpensAPickerOfTheOwnersRepositoriesMarkingLinkedOnes(t *testing.T) {
	tm, _ := startLink(t, nil)
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	ctrlCAndGolden(t, tm)
}

func TestTypingFiltersAndEnterLinksTheRepository(t *testing.T) {
	tm, gh := startLink(t, nil)
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	press(tm, "doc\r")
	waitFor(t, tm, "Linked acme/docs to acme/12")

	if got, want := linkedRepos(t, gh), []string{"acme/docs", "acme/web"}; !slices.Equal(got, want) {
		t.Errorf("linked = %v, want %v", got, want)
	}
	if got := gh.Mutations(); !slices.Equal(got, []string{"tok-alice LinkRepo PVT_12 acme/docs"}) {
		t.Errorf("mutations = %q", got)
	}
	quitAndGolden(t, tm)
}

func TestEnterOnALinkedRepositoryAsksBeforeUnlinkingIt(t *testing.T) {
	tm, gh := startLink(t, nil)
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	press(tm, "\r") // acme/web, linked, comes first
	waitFor(t, tm, "Unlink acme/web from acme/12?")
	if m := gh.Mutations(); len(m) != 0 {
		t.Fatalf("mutations before confirming = %q, want none", m)
	}
	press(tm, "y")
	waitFor(t, tm, "Unlinked acme/web from acme/12")

	if got := linkedRepos(t, gh); len(got) != 0 {
		t.Errorf("linked = %v, want none", got)
	}
	quitAndGolden(t, tm)
}

func TestDecliningTheUnlinkKeepsThePickerAndTheLink(t *testing.T) {
	tm, gh := startLink(t, nil)
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	press(tm, "web\rn")
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	view := finalViewOf(t, tm)

	if !strings.Contains(view, "acme/web (linked)") || strings.Contains(view, "Unlink acme/web") {
		t.Errorf("picker not back to the list:\n%s", view)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestAFailedLinkReportsTheErrorAndReverts(t *testing.T) {
	tm, gh := startLink(t, func(gh *fake.GitHub) { gh.FailMutation("LinkRepo", errors.New("boom")) })
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyDown}) // acme/web → acme/api
	press(tm, "\r")
	waitFor(t, tm, "boom")
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	view := finalViewOf(t, tm)

	if strings.Contains(view, "acme/api (linked)") {
		t.Errorf("acme/api still shown as linked after the failure:\n%s", view)
	}
	if got := linkedRepos(t, gh); !slices.Equal(got, []string{"acme/web"}) {
		t.Errorf("linked = %v, want only acme/web", got)
	}
}

func TestThePickerReportsWhenRepositoriesCannotBeListed(t *testing.T) {
	tm, _ := startLink(t, func(gh *fake.GitHub) { gh.FailMutation("Repositories", errors.New("no access")) })
	press(tm, "L")
	waitFor(t, tm, "no access")
	ctrlCAndGolden(t, tm)
}

func TestTheNewIssueFormOffersLinkedRepositories(t *testing.T) {
	tm, _ := startLink(t, nil)
	press(tm, "L")
	waitFor(t, tm, "acme/docs")
	press(tm, "docs\r")
	waitFor(t, tm, "Linked acme/docs")
	press(tm, "n")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // acme/api → acme/docs
	waitFor(t, tm, "docs ›")                     // only the changed cells redraw
	ctrlCAndGolden(t, tm)
}

// finalViewOf is the final view, stripped, of a model already told to quit.
func finalViewOf(t *testing.T, tm *teatest.TestModel) string {
	t.Helper()
	return ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)
}
