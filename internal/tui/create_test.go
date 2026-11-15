package tui_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func ctrlS(tm *teatest.TestModel) { tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) }

func roadmapItems(t *testing.T, gh *fake.GitHub) []app.Item {
	t.Helper()
	b, err := gh.Board(context.Background(), app.Auth{Host: "github.com", Token: "tok-alice"}, "acme", 12, app.WithRelated)
	if err != nil {
		t.Fatal(err)
	}
	return b.Items
}

func TestNOpensTheNewIssueFormWithTheProjectsRepos(t *testing.T) {
	tm, _ := startStatus(t, nil)
	press(tm, "n")
	waitFor(t, tm, "New issue")
	ctrlCAndGolden(t, tm)
}

func TestEscCancelsTheNewIssueForm(t *testing.T) {
	tm, gh := startStatus(t, nil)
	press(tm, "nDraft\x1b")
	quitAndGolden(t, tm)
	if n, want := len(roadmapItems(t, gh)), len(roadmapBoard().Items); n != want {
		t.Errorf("project has %d items, want the original %d", n, want)
	}
}

// Fields: repo (←/→), title, body, status (←/→); tab moves between them.
func TestSubmittingTheFormCreatesTheIssueAndSelectsIt(t *testing.T) {
	tm, gh := startStatus(t, nil)
	press(tm, "n")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // acme/api → acme/web
	press(tm, "\tCache tokens\tAvoid refetching.\t")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // No status → Todo
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight}) // → In Progress
	ctrlS(tm)
	waitFor(t, tm, "Created acme/web#100")

	items := roadmapItems(t, gh)
	it := items[len(items)-1]
	if it.Key() != "acme/web#100" || it.Title != "Cache tokens" || it.Status != "In Progress" ||
		!slices.Equal(it.Assignees, []string{"alice"}) {
		t.Errorf("project item = %+v, want acme/web#100 In Progress assigned to alice", it)
	}
	if body := gh.IssueBody("acme/web", 100); body != "Avoid refetching." {
		t.Errorf("issue body = %q", body)
	}
	quitAndGolden(t, tm)
}

func TestNewIssueValidationErrorKeepsTheFormOpen(t *testing.T) {
	tm, _ := startStatus(t, nil)
	press(tm, "n")
	ctrlS(tm)
	waitFor(t, tm, "title is empty")
	ctrlCAndGolden(t, tm)
}

func TestNewIssuePartialFailureReportsTheIssueURL(t *testing.T) {
	tm, _ := startStatus(t, func(gh *fake.GitHub) { gh.FailMutation("AddToProject", errors.New("boom")) })
	press(tm, "n\tOrphan")
	ctrlS(tm)
	waitFor(t, tm, "could not add it")
	quitAndGolden(t, tm)
}
