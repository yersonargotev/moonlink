package tui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// runOnce starts the TUI on sys with GitHub serving boardsGitHub, waits for
// the startup refresh to finish (which writes the cache), and quits.
func runOnce(t *testing.T, sys *fake.System) {
	t.Helper()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(boardsGitHub())))
	waitText(t, tm, "Updated 09:00")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// On the next launch the last snapshot is on screen while GitHub has not
// answered yet.
func TestStartsFromTheCachedSnapshotWhileRefreshing(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	runOnce(t, sys)

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	quitAndGolden(t, tm)
}

// A corrupt cache is ignored: the TUI starts empty and loads from GitHub.
func TestCorruptCacheIsIgnored(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"boards": [{"Project": 12`)
	gh := boardsGitHub()
	release := gh.HoldBoards()
	t.Cleanup(release)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Loading")
	release()
	waitText(t, tm, "Updated 09:00")
	quitAndGolden(t, tm)
}

// A cache in an older format (here the unversioned one that mirrored the
// domain types) is ignored like a corrupt one, never shown half-decoded.
func TestCacheInAnOlderFormatIsIgnored(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"boards":[{
  "Project":{"ID":"PVT_12","Owner":"acme","Number":12,"Title":"Roadmap"},
  "Items":[{"ID":"PVTI_1","Kind":"issue","Repo":"acme/web","Number":18,"Title":"Stale cached title","State":"open","Assignees":["alice"]}],
  "Profile":{"Name":"work","Host":"github.com","User":"alice"}}]}`)
	gh := boardsGitHub()
	release := gh.HoldBoards()
	t.Cleanup(release)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Loading")
	tm.Type("q")
	fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
	if view := fm.View().Content; strings.Contains(view, "Stale cached title") {
		t.Errorf("an old-format cache was shown:\n%s", view)
	}
}

// With no project pinned the refresh still runs at startup and writes the
// cache, so sources that need no pin can load.
func TestRefreshesWithoutPinnedProjects(t *testing.T) {
	sys := pinnedSystem(t, "profiles:\n  - name: work\n    user: alice\n")
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys)))
	waitText(t, tm, "Updated 09:00")
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
	if _, err := sys.ReadFile(sys.CacheDir() + "/moonlink/snapshot.json"); err != nil {
		t.Errorf("the refresh wrote no cache: %v", err)
	}
}

// A failed refresh keeps the stale boards and says so in the status line
// until a refresh succeeds.
func TestRefreshFailureKeepsStaleDataUntilTheNextSuccess(t *testing.T) {
	failing := func(t *testing.T) (*teatest.TestModel, *fake.GitHub) {
		sys := pinnedSystem(t, pinnedConfig)
		runOnce(t, sys)
		gh := fake.NewGitHub() // knows no boards: every load fails
		tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
		waitText(t, tm, "Refresh failed")
		return tm, gh
	}
	t.Run("Failed", func(t *testing.T) {
		tm, _ := failing(t)
		quitAndGolden(t, tm)
	})
	t.Run("ClearedOnSuccess", func(t *testing.T) {
		tm, gh := failing(t)
		for _, b := range []app.Board{roadmapBoard(), {Project: app.Project{Owner: "acme", Number: 3}}, {Project: app.Project{Owner: "alice", Number: 4}}} {
			gh.SetBoard("github.com", "tok-alice", b)
		}
		press(tm, "r")
		waitText(t, tm, "Updated 09:00")
		quitAndGolden(t, tm)
	})
}

// A refresh that lands while a status change is still pending on GitHub
// returns the old status; the list keeps showing the new one.
func TestARefreshDoesNotClobberAPendingStatusChange(t *testing.T) {
	var releaseStatus func()
	tm, gh := startStatus(t, func(gh *fake.GitHub) { releaseStatus = gh.HoldStatusChanges() })
	t.Cleanup(releaseStatus)
	press(tm, "sj\r")
	waitFor(t, tm, "Setting acme/web#18 to Done")
	releaseBoards := gh.HoldBoards()
	t.Cleanup(releaseBoards)
	press(tm, "r")
	waitFor(t, tm, "Refreshing")
	releaseBoards()
	waitFor(t, tm, "Updated 09:00")
	ctrlCAndGolden(t, tm)
}

// Refresh runs again every refresh_minutes (default 5) on the app clock.
func TestRefreshesAutomaticallyAtTheConfiguredInterval(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		every        time.Duration
	}{
		{"Default", pinnedConfig, 5 * time.Minute},
		{"Configured", pinnedConfig + "refresh_minutes: 2\n", 2 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := fake.NewClock(fake.Epoch)
			gh := boardsGitHub()
			tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, tc.config)),
				fake.WithGitHub(gh), fake.WithClock(clock)))
			waitText(t, tm, "Updated 09:00")

			b := roadmapBoard()
			b.Items[0].Title = "Fix login on Safari"
			gh.SetBoard("github.com", "tok-alice", b)
			clock.WaitTimers(t, 2) // the refresh timer and the startup spinner's last tick
			clock.Advance(tc.every - time.Second)
			if n := clock.Timers(); n != 1 {
				t.Fatalf("refresh timer fired a second early (%d pending)", n)
			}
			clock.Advance(time.Second)
			waitText(t, tm, "on Safari") // the renderer redraws only the changed cells
			quitAndGolden(t, tm)
		})
	}
}

// r refreshes every pinned project; presses while a refresh is running
// join it instead of starting more.
func TestRRefreshesAndConcurrentRequestsCoalesce(t *testing.T) {
	gh := boardsGitHub()
	release := gh.HoldBoards()
	t.Cleanup(release)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(gh)))
	waitText(t, tm, "Loading")
	press(tm, "rrr")
	release()
	waitText(t, tm, "Updated 09:00")
	if got := gh.BoardCalls(); got != 3 {
		t.Fatalf("Board calls after the startup refresh = %d, want 3 (one per pin)", got)
	}

	b := roadmapBoard()
	b.Items[0].Title = "Fix login on Safari"
	gh.SetBoard("github.com", "tok-alice", b)
	press(tm, "r")
	waitText(t, tm, "on Safari") // the renderer redraws only the changed cells
	if got := gh.BoardCalls(); got != 6 {
		t.Errorf("Board calls after r = %d, want 6", got)
	}
	quitAndGolden(t, tm)
}
