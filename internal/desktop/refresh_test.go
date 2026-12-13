package desktop_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestSidebarSaysWhenItLastRefreshedAndHowOftenToRefresh(t *testing.T) {
	a, sys, _ := healthyMachine(t)
	clock := a.Clock.(*fake.Clock)
	s := desktop.New(a)

	got, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := fake.Epoch.Format(time.RFC3339); got.UpdatedAt != want || got.RefreshMinutes != 5 {
		t.Errorf("UpdatedAt, RefreshMinutes = %q, %d, want %q, 5 (the default)", got.UpdatedAt, got.RefreshMinutes, want)
	}

	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfiles+"refresh_minutes: 10\n")
	clock.Advance(10 * time.Minute)
	got, err = s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := fake.Epoch.Add(10 * time.Minute).Format(time.RFC3339); got.UpdatedAt != want || got.RefreshMinutes != 10 {
		t.Errorf("UpdatedAt, RefreshMinutes = %q, %d, want %q, 10", got.UpdatedAt, got.RefreshMinutes, want)
	}
}

// waitFor polls cond until it holds, or fails the test after two seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// statusChecks counts the gh auth status calls, one per Sidebar call.
func statusChecks(sys *fake.System) int {
	n := 0
	for _, c := range sys.Commands() {
		if strings.Join(append([]string{c.Name}, c.Args...), " ") == "gh auth status --json hosts" {
			n++
		}
	}
	return n
}

func TestARefreshAskedForWhileOneRunsJoinsIt(t *testing.T) {
	a, sys, gh := healthyMachine(t)
	s := desktop.New(a)
	release := gh.HoldBoards()

	var wg sync.WaitGroup
	results := make([]desktop.Sidebar, 2)
	for i := range results {
		wg.Go(func() {
			sb, err := s.Sidebar(context.Background())
			if err != nil {
				t.Error(err)
			}
			results[i] = sb
		})
		waitFor(t, "the Sidebar call to start", func() bool { return statusChecks(sys) == i+1 })
	}
	waitFor(t, "the first board read", func() bool { return gh.BoardCalls() == 1 })
	time.Sleep(10 * time.Millisecond) // let the second call reach the running refresh
	release()
	wg.Wait()

	if n := gh.BoardCalls(); n != 2 {
		t.Errorf("GitHub read %d boards, want 2: one refresh for the two pins", n)
	}
	for i, r := range results {
		if len(r.Projects) != 2 || r.Projects[0].Title != "Roadmap" {
			t.Errorf("call %d got %+v, want both projects as refreshed", i, r.Projects)
		}
	}
}

// statusOf is a local edit that sets issue number's Status.
func statusOf(number int, status string) func(board.Board) board.Board {
	return func(b board.Board) board.Board {
		b.Items = append(b.Items[:0:0], b.Items...)
		for i, it := range b.Items {
			if it.Number == number {
				b.Items[i].Status = status
			}
		}
		return b
	}
}

// issueStatus is the Status the Issues tab shows for acme/web#18.
func issueStatus(t *testing.T, s *desktop.Service) string {
	t.Helper()
	list, err := s.Issues(context.Background(), project("acme/12"), "acme/web", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list.Rows {
		if r.Number == 18 {
			return r.Status
		}
	}
	t.Fatal("acme/web#18 is not listed")
	return ""
}

func TestALocalEditHoldsUntilARefreshStartedAfterItSucceededLands(t *testing.T) {
	a, _, gh := healthyMachine(t)
	clock := a.Clock.(*fake.Clock)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	// A refresh starts, then the edit is made and succeeds while it runs;
	// GitHub's data the refresh reads does not reflect it yet.
	release := gh.HoldBoards()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := s.Sidebar(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	waitFor(t, "the refresh to start", func() bool { return gh.BoardCalls() == 3 })
	settle := s.Edit("acme/12", statusOf(18, "Done"))
	if got := issueStatus(t, s); got != "Done" {
		t.Errorf("pending edit: Status = %q, want Done at once", got)
	}
	settle(true)
	release()
	<-done

	if got := issueStatus(t, s); got != "Done" {
		t.Errorf("after the refresh started before the edit succeeded: Status = %q, want Done kept", got)
	}

	// The next refresh, five minutes later, started after the success:
	// GitHub's data wins.
	clock.Advance(5 * time.Minute)
	sb, err := s.Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := issueStatus(t, s); got != "In Progress" {
		t.Errorf("after a later refresh: Status = %q, want GitHub's In Progress", got)
	}
	if want := fake.Epoch.Add(5 * time.Minute).Format(time.RFC3339); sb.UpdatedAt != want {
		t.Errorf("UpdatedAt = %q, want %q", sb.UpdatedAt, want)
	}
}

func TestAFailedLocalEditIsUndoneAtOnce(t *testing.T) {
	a, _, _ := healthyMachine(t)
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	settle := s.Edit("acme/12", statusOf(18, "Done"))
	settle(false)

	if got := issueStatus(t, s); got != "In Progress" {
		t.Errorf("Status = %q, want In Progress back", got)
	}
}

func TestARequestThatJoinsARefreshStopsWaitingWhenItIsCancelled(t *testing.T) {
	a, _, gh := healthyMachine(t)
	s := desktop.New(a)
	release := gh.HoldBoards()
	defer release()
	first := make(chan error, 1)
	go func() {
		_, err := s.Sidebar(context.Background())
		first <- err
	}()
	waitFor(t, "the first board read", func() bool { return gh.BoardCalls() == 1 })

	ctx, cancel := context.WithCancel(context.Background())
	joined := make(chan error, 1)
	go func() {
		_, err := s.Sidebar(ctx)
		joined <- err
	}()
	time.Sleep(10 * time.Millisecond) // let it join the running refresh
	cancel()

	select {
	case err := <-joined:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("joined Sidebar err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled request still waits for the stalled refresh")
	}
	release()
	if err := <-first; err != nil {
		t.Errorf("the refresh itself: %v", err)
	}
}
