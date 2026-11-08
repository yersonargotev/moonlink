package tui_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// startCreate is startBoards with the fake GitHub returned, opened on acme/12
// with the list focused.
func startCreate(t *testing.T, failing string) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	sys := fake.NewSystem(t.TempDir())
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedConfig)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-alice", roadmapBoard())
	if failing != "" {
		gh.FailMutation(failing, errors.New("boom"))
	}
	tm := startApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	press(tm, "\r\t")
	waitLoaded(t, tm)
	return tm, gh
}

func ctrlS(tm *teatest.TestModel) { tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) }

func waitFor(t *testing.T, tm *teatest.TestModel, s string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(s)) },
		teatest.WithDuration(2*time.Second))
}

func roadmapItems(t *testing.T, gh *fake.GitHub) []app.Item {
	t.Helper()
	b, err := gh.Board(context.Background(), app.Auth{Host: "github.com", Token: "tok-alice"}, "acme", 12)
	if err != nil {
		t.Fatal(err)
	}
	return b.Items
}

func TestNOpensTheNewIssueFormWithTheProjectsRepos(t *testing.T) {
	tm, _ := startCreate(t, "")
	press(tm, "n")
	waitFor(t, tm, "New issue")
	ctrlCAndGolden(t, tm)
}

func TestEscCancelsTheNewIssueForm(t *testing.T) {
	tm, gh := startCreate(t, "")
	press(tm, "nDraft\x1b")
	quitAndGolden(t, tm)
	if n := len(roadmapItems(t, gh)); n != 5 {
		t.Errorf("project has %d items, want the original 5", n)
	}
}

// Fields: repo (←/→), title, body, status (←/→); tab moves between them.
func TestSubmittingTheFormCreatesTheIssueAndSelectsIt(t *testing.T) {
	tm, gh := startCreate(t, "")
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
	tm, _ := startCreate(t, "")
	press(tm, "n")
	ctrlS(tm)
	waitFor(t, tm, "title is empty")
	ctrlCAndGolden(t, tm)
}

func TestNewIssuePartialFailureReportsTheIssueURL(t *testing.T) {
	tm, _ := startCreate(t, "AddToProject")
	press(tm, "n\tOrphan")
	ctrlS(tm)
	waitFor(t, tm, "could not add it")
	quitAndGolden(t, tm)
}
