package board_test

import (
	"context"
	"errors"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// replayWorld is alice's acme/12 Roadmap served by a fake GitHub, with a
// Replay that has landed one refresh of it.
type replayWorld struct {
	t      *testing.T
	app    *app.App
	gh     *fake.GitHub
	cfg    config.Config
	replay board.Replay
}

func newReplayWorld(t *testing.T) *replayWorld {
	t.Helper()
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", `profiles:
  - name: work
    user: alice
    organizations: [acme]
pinned:
  - owner: acme
    number: 12
`)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.RoadmapBoard("alice"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	cfg, err := config.Load(sys)
	if err != nil {
		t.Fatal(err)
	}
	w := &replayWorld{t: t, app: a, gh: gh, cfg: cfg}
	w.refresh()()
	return w
}

// refresh starts a refresh: it reads GitHub now and returns a func that
// lands the result, as a refresh running in the background does.
func (w *replayWorld) refresh() (land func()) {
	w.t.Helper()
	gen := w.replay.StartRefresh()
	s, failed := board.Refresh(context.Background(), w.app, w.cfg, w.replay.Base(), board.Everything)
	if failed != nil {
		w.t.Fatalf("refresh failed: %v", failed)
	}
	return func() { w.replay.Refreshed(gen, s) }
}

// board is acme/12 as the replay shows it.
func (w *replayWorld) board() board.Board {
	w.t.Helper()
	b, ok := w.replay.Snapshot().Board("acme/12")
	if !ok {
		w.t.Fatal("acme/12 is not in the replay's snapshot")
	}
	return b
}

// status is the shown Status of acme/12's item ref.
func (w *replayWorld) status(ref string) string {
	w.t.Helper()
	it, err := w.board().Item(ref)
	if err != nil {
		w.t.Fatal(err)
	}
	return it.Status
}

// setStatus shows item ref at Status name as a local edit and returns the
// edit's id and a func that sets it on GitHub.
func (w *replayWorld) setStatus(ref, name string) (id int, send func() error) {
	w.t.Helper()
	b := w.board()
	it, err := b.Item(ref)
	if err != nil {
		w.t.Fatal(err)
	}
	opt, err := b.StatusOption(name)
	if err != nil {
		w.t.Fatal(err)
	}
	id = w.replay.Edit(b.Ref(), func(b board.Board) board.Board { return b.WithStatus(it.ID, opt) })
	return id, func() error { return board.SetStatus(context.Background(), w.app, b, it, opt) }
}

func (w *replayWorld) wantStatus(ref, want string) {
	w.t.Helper()
	if got := w.status(ref); got != want {
		w.t.Errorf("%s shows Status %q, want %q", ref, got, want)
	}
}

// A pending edit shows at once and survives a refresh that lands while
// GitHub has not answered.
func TestAPendingEditSurvivesARefresh(t *testing.T) {
	w := newReplayWorld(t)
	w.setStatus("acme/web#18", "Done")
	w.wantStatus("acme/web#18", "Done")

	w.refresh()()
	w.wantStatus("acme/web#18", "Done")
}

// After success an edit holds through a refresh that started before the
// success, which may not reflect it yet, until a refresh started after the
// success lands; from then on the boards as fetched decide.
func TestASucceededEditHoldsUntilARefreshStartedAfterItLands(t *testing.T) {
	w := newReplayWorld(t)
	id, send := w.setStatus("acme/web#18", "Done")
	landEarly := w.refresh() // read GitHub before the change reached it
	if err := send(); err != nil {
		t.Fatal(err)
	}
	w.replay.Settle(id, true)
	landEarly()
	w.wantStatus("acme/web#18", "Done")

	w.refresh()()
	w.wantStatus("acme/web#18", "Done") // now fetched from GitHub

	b := fake.RoadmapBoard("alice") // someone moves it back on GitHub
	w.gh.SetBoard("github.com", "tok-alice", b)
	w.refresh()()
	w.wantStatus("acme/web#18", "In Progress")
}

// A failed edit is dropped at once, which reverts it.
func TestAFailedEditIsDropped(t *testing.T) {
	w := newReplayWorld(t)
	w.gh.FailStatusChanges(errors.New("Resource not accessible by integration"))
	id, send := w.setStatus("acme/web#18", "Done")
	w.wantStatus("acme/web#18", "Done")
	if err := send(); err == nil {
		t.Fatal("SetStatus succeeded; want the scripted failure")
	}
	w.replay.Settle(id, false)
	w.wantStatus("acme/web#18", "In Progress")

	w.refresh()()
	w.wantStatus("acme/web#18", "In Progress")
}

// Edits replay over the boards as fetched in the order they were made, so
// a later edit of the same item wins, and the base stays as fetched.
func TestEditsApplyInOrderOverTheFetchedBase(t *testing.T) {
	w := newReplayWorld(t)
	w.setStatus("acme/web#18", "Done")
	w.setStatus("acme/web#18", "Todo")
	w.wantStatus("acme/web#18", "Todo")
	b, _ := w.replay.Base().Board("acme/12")
	if it, _ := b.Item("acme/web#18"); it.Status != "In Progress" {
		t.Errorf("Base shows Status %q, want the fetched %q", it.Status, "In Progress")
	}
}
