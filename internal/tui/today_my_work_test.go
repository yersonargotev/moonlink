package tui_test

import (
	"errors"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// My work is cached like the pinned projects: the next launch shows it in
// Today while the search has not answered yet.
func TestTodayStartsFromTheCachedMyWorkWhileRefreshing(t *testing.T) {
	sys := pinnedSystem(t, "profiles:\n  - name: work\n    user: alice\n")
	gh := fake.NewGitHub()
	gh.SetMyWork("github.com", "tok-alice", app.Item{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug",
		State: app.StateOpen, Assignees: []string{"alice"}, PullRequests: []app.PullRef{{Repo: "oss/tool", Number: 4, State: app.StateOpen}}})
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	held := fake.NewGitHub()
	t.Cleanup(held.HoldMyWork())
	tm = newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(held)))
	press(tm, "3")
	waitText(t, tm, "In progress (1)") // its open closing pull request, cached too, places it
	quitAndGolden(t, tm)
}

// A My work search that fails is a failed refresh, as a project that fails
// to load is, and Today names it.
func TestAFailedMyWorkSearchFailsTheRefresh(t *testing.T) {
	sys := pinnedSystem(t, "profiles:\n  - name: work\n    user: alice\n")
	gh := fake.NewGitHub()
	gh.FailMyWork("github.com", "tok-alice", errors.New("secondary rate limit"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Refresh failed")
	press(tm, "3")
	waitText(t, tm, "Today · since") // the error line is where My work's Issues tab showed it
	quitAndGolden(t, tm)
}
