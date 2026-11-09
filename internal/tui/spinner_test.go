package tui_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/fake"
)

// frame is the spinner glyph at index i, without its trailing space.
func frame(i int) string { return strings.TrimSpace(spinner.Dot.Frames[i]) }

// waitAll waits until every text has appeared in the output since the
// last wait.
func waitAll(t *testing.T, tm *teatest.TestModel, texts ...string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		for _, text := range texts {
			if !bytes.Contains(b, []byte(text)) {
				return false
			}
		}
		return true
	}, teatest.WithDuration(2*time.Second))
}

// assertNoGlyph fails if any spinner frame is on screen.
func assertNoGlyph(t *testing.T, view string) {
	t.Helper()
	for _, f := range spinner.Dot.Frames {
		if strings.Contains(view, strings.TrimSpace(f)) {
			t.Fatalf("spinner glyph %q still shown:\n%s", f, view)
		}
	}
}

// The initial load turns the spinner in the list and on the right of the
// status line, on the app clock, and stops it once the boards arrive.
func TestTheSpinnerTurnsWhileLoadingAndStopsAfter(t *testing.T) {
	clock := fake.NewClock(fake.Epoch)
	gh := boardsGitHub()
	release := gh.HoldBoards()
	t.Cleanup(release)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)),
		fake.WithGitHub(gh), fake.WithClock(clock)))
	waitAll(t, tm, frame(0)+" Loading", frame(0)+" Refreshing")

	clock.Advance(spinner.Dot.FPS)
	waitText(t, tm, frame(1))
	clock.Advance(spinner.Dot.FPS)
	waitText(t, tm, frame(2))

	release()
	waitText(t, tm, "Updated 09:00")
	for range 3 {
		clock.Advance(spinner.Dot.FPS)
	}
	assertNoGlyph(t, finalView(t, tm))
}

// startSpin starts the TUI like startStatus, on a clock the test advances.
func startSpin(t *testing.T, script func(*fake.GitHub)) (*teatest.TestModel, *fake.GitHub, *fake.Clock) {
	t.Helper()
	clock := fake.NewClock(fake.Epoch)
	gh := boardsGitHub()
	if script != nil {
		script(gh)
	}
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)),
		fake.WithGitHub(gh), fake.WithClock(clock)))
	waitText(t, tm, "Updated 09:00")
	clock.Advance(spinFPS) // the startup refresh's last tick, which finds no work
	press(tm, "\t")
	return tm, gh, clock
}

const spinFPS = 100 * time.Millisecond // spinner.Dot.FPS, checked below

// A failed initial load stops the spinner and shows the failure.
func TestTheSpinnerStopsWhenTheLoadFails(t *testing.T) {
	clock := fake.NewClock(fake.Epoch)
	gh := fake.NewGitHub() // knows no boards: every load fails
	release := gh.HoldBoards()
	t.Cleanup(release)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)),
		fake.WithGitHub(gh), fake.WithClock(clock)))
	waitAll(t, tm, frame(0)+" Loading", frame(0)+" Refreshing")
	release()
	view := finalViewWith(t, tm, "Refresh failed", "✗ Refresh failed", clock)
	if strings.Contains(view, "Loading") || strings.Contains(view, "Refreshing") {
		t.Errorf("in-flight text still shown:\n%s", view)
	}
}

// Each operation shows the glyph before its text while it runs, turning
// on the app clock, and its outcome without the glyph on success and on
// failure.
func TestTheSpinnerTurnsWhileEachOperationRuns(t *testing.T) {
	if spinner.Dot.FPS != spinFPS {
		t.Fatalf("spinner.Dot.FPS = %v, want %v", spinner.Dot.FPS, spinFPS)
	}
	boom := errors.New("boom")
	for _, tc := range []struct {
		name     string
		hold     func(*fake.GitHub) func()
		fail     func(*fake.GitHub)
		act      func(*teatest.TestModel)
		inFlight string
		success  string
		failure  string
	}{
		{
			name:     "Assign",
			hold:     func(gh *fake.GitHub) func() { return gh.HoldMutation("AddAssignee") },
			fail:     func(gh *fake.GitHub) { gh.FailMutation("AddAssignee", boom) },
			act:      func(tm *teatest.TestModel) { press(tm, "mja") },
			inFlight: "Assigning acme/api#5",
			success:  "Assigned alice to acme/api#5",
			failure:  "Could not assign acme/api#5: ",
		},
		{
			name: "Comment",
			hold: func(gh *fake.GitHub) func() { return gh.HoldMutation("AddComment") },
			fail: func(gh *fake.GitHub) { gh.FailMutation("AddComment", boom) },
			act: func(tm *teatest.TestModel) {
				press(tm, "cOn it")
				ctrlS(tm)
			},
			inFlight: "Commenting on acme/web#18",
			success:  "Commented on acme/web#18",
			failure:  "Could not comment on acme/web#18: ",
		},
		{
			name:     "SetStatus",
			hold:     func(gh *fake.GitHub) func() { return gh.HoldStatusChanges() },
			fail:     func(gh *fake.GitHub) { gh.FailStatusChanges(boom) },
			act:      func(tm *teatest.TestModel) { press(tm, "sj\r") },
			inFlight: "Setting acme/web#18 to Done",
			success:  "Set acme/web#18 to Done",
			failure:  "Could not set acme/web#18 to Done: ",
		},
		{
			name: "Create",
			hold: func(gh *fake.GitHub) func() { return gh.HoldMutation("CreateIssue") },
			fail: func(gh *fake.GitHub) { gh.FailMutation("CreateIssue", boom) },
			act: func(tm *teatest.TestModel) {
				press(tm, "n\tCache tokens")
				ctrlS(tm)
			},
			inFlight: "Creating",
			success:  "Created acme/api#100",
			failure:  "Error: ",
		},
	} {
		for _, fails := range []bool{false, true} {
			name, outcome, wait := tc.name+"/Success", tc.success, tc.success
			if fails {
				name, outcome, wait = tc.name+"/Failure", tc.failure, "boom"
			}
			t.Run(name, func(t *testing.T) {
				var release func()
				tm, _, clock := startSpin(t, func(gh *fake.GitHub) {
					release = tc.hold(gh)
					if fails {
						tc.fail(gh)
					}
				})
				t.Cleanup(release)
				tc.act(tm)
				waitText(t, tm, frame(0)+" "+tc.inFlight)
				clock.Advance(spinFPS)
				waitText(t, tm, frame(1))

				release()
				view := finalViewWith(t, tm, wait, outcome, clock)
				if strings.Contains(view, tc.inFlight) {
					t.Errorf("in-flight text still shown:\n%s", view)
				}
			})
		}
	}
}

// finalViewWith waits for wait, advances the clock past any tick left,
// which must not bring the glyph back, and returns the last screen, which
// must show text.
func finalViewWith(t *testing.T, tm *teatest.TestModel, wait, text string, clock *fake.Clock) string {
	t.Helper()
	waitText(t, tm, wait)
	for range 3 {
		clock.Advance(spinFPS)
	}
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	view := ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)
	if !strings.Contains(view, text) {
		t.Fatalf("outcome %q not shown:\n%s", text, view)
	}
	assertNoGlyph(t, view)
	return view
}

// Assign A, then B: B's in-flight text wins, then A's outcome replaces it
// and takes the glyph with it while B runs on; B's outcome then wins.
func TestOverlappingAssignsTheLatestStatusWinsAndTheGlyphFollowsIt(t *testing.T) {
	var releaseA, releaseB func()
	tm, _, clock := startSpin(t, func(gh *fake.GitHub) {
		releaseA = gh.HoldMutation("AddAssignee I_2")
		releaseB = gh.HoldMutation("AddAssignee I_3")
	})
	t.Cleanup(releaseA)
	t.Cleanup(releaseB)
	press(tm, "mja") // acme/api#5
	waitText(t, tm, frame(0)+" Assigning acme/api#5")
	press(tm, "ja")           // acme/web#30
	waitText(t, tm, "web#30") // only the changed cells redraw

	releaseA()
	waitText(t, tm, "Assigned alice to acme/api#5")
	clock.Advance(spinFPS) // B still runs, so the spinner turns, but nothing shows it
	releaseB()
	finalViewWith(t, tm, "web#30", "Assigned alice to acme/web#30", clock) // only the changed cells redraw
}

// While B runs on after A's outcome, no glyph shows anywhere.
//
// It waits on messages, not on redrawn text: B's in-flight line differs
// from A's only in "web#30", which is all the renderer redraws when the
// two land in separate frames. The program receives each key press
// synchronously, so B is running once press returns; and the spinner's
// tick is known to be handled once it has scheduled the next one.
func TestAReplacedInFlightStatusLosesItsGlyph(t *testing.T) {
	var releaseA, releaseB func()
	tm, _, clock := startSpin(t, func(gh *fake.GitHub) {
		releaseA = gh.HoldMutation("AddAssignee I_2")
		releaseB = gh.HoldMutation("AddAssignee I_3")
	})
	t.Cleanup(releaseA)
	t.Cleanup(releaseB)
	press(tm, "mja") // acme/api#5
	waitText(t, tm, frame(0)+" Assigning acme/api#5")
	press(tm, "ja") // acme/web#30
	releaseA()
	waitText(t, tm, "Assigned alice to acme/api#5")
	clock.WaitTimers(t, 2) // the refresh timer and the spinner's tick
	clock.Advance(spinFPS)
	clock.WaitTimers(t, 2) // the tick was handled: B still runs, so it scheduled the next
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	view := ansi.Strip(tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content)
	if !strings.Contains(view, "Assigned alice to acme/api#5") {
		t.Fatalf("A's outcome not shown:\n%s", view)
	}
	assertNoGlyph(t, view)
}
