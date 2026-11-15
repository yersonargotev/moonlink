package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/fake"
	"github.com/yersonargotev/moonlink/internal/issue"
	"github.com/yersonargotev/moonlink/internal/today"
)

// harness drives a Model through Update on a fake clock, running the
// commands Update returns and collecting the messages they produce.
type harness struct {
	t     *testing.T
	m     Model
	clock *fake.Clock
	msgs  chan tea.Msg
}

func newHarness(t *testing.T) *harness {
	clock := fake.NewClock(fake.Epoch)
	h := &harness{t: t, m: New(fake.NewApp(t, fake.WithClock(clock))), clock: clock, msgs: make(chan tea.Msg, 16)}
	h.send(tea.WindowSizeMsg{Width: 100, Height: 24})
	return h
}

func (h *harness) send(msg tea.Msg) {
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				h.run(c)
			}
		default:
			h.msgs <- msg
		}
	}()
}

// deliver sends the next message a command produced back to the model.
func (h *harness) deliver() {
	h.t.Helper()
	select {
	case msg := <-h.msgs:
		h.send(msg)
	case <-time.After(2 * time.Second):
		h.t.Fatal("no message")
	}
}

// quiet fails if a command produces a message within a short wait.
func (h *harness) quiet() {
	h.t.Helper()
	select {
	case msg := <-h.msgs:
		h.t.Fatalf("unexpected message %#v", msg)
	case <-time.After(50 * time.Millisecond):
	}
}

// shown is the left status as rendered, without styles.
func (h *harness) shown() string { return ansi.Strip(h.m.statusText()) }

var red = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8"))

var row = today.Row{Item: app.Item{Repo: "acme/web", Number: 18}}

// Every outcome, success or neutral notice, stays for statusFor on the app
// clock and then clears.
func TestOutcomesExpireAfterStatusFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(*harness)
		want string
	}{
		{"Opened", func(h *harness) { h.send(openedMsg{url: "https://x/1"}) }, "Opened https://x/1"},
		{"Copied", func(h *harness) { h.send(copiedMsg{value: "v"}) }, "Copied v"},
		{"Sent", func(h *harness) { h.send(copyStatusMsg{"Sent v to the terminal clipboard"}) }, "Sent v to the terminal clipboard"},
		{"Assigned", func(h *harness) {
			h.send(assignedMsg{key: "acme/web#18", res: issue.Assignment{Changed: true, User: "alice"}})
		}, "Assigned alice to acme/web#18"},
		{"AlreadyAssigned", func(h *harness) {
			h.send(assignedMsg{key: "acme/web#18", res: issue.Assignment{User: "alice"}})
		}, "acme/web#18 is already assigned to alice"},
		{"Commented", func(h *harness) {
			h.m.composing, h.m.commentOn = true, row
			h.send(commentedMsg{item: row.Item, url: "https://x/c"})
		}, "Commented on acme/web#18: https://x/c"},
		{"CommentDiscarded", func(h *harness) {
			h.m.composing, h.m.commentOn = true, row
			h.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		}, "Comment discarded"},
		{"Set", func(h *harness) {
			h.send(statusSetMsg{item: row.Item, opt: app.StatusOption{Name: "Done"}})
		}, "Set acme/web#18 to Done"},
		{"Created", func(h *harness) {
			h.send(createdMsg{item: app.Item{Repo: "acme/web", Number: 100, URL: "https://x/100"}})
		}, "Created acme/web#100 https://x/100"},
		{"Linked", func(h *harness) { h.send(linkedMsg{ref: "acme/12", repo: "acme/web", link: true}) }, "Linked acme/web to acme/12"},
		{"Unlinked", func(h *harness) { h.send(linkedMsg{ref: "acme/12", repo: "acme/web"}) }, "Unlinked acme/web from acme/12"},
		{"ProjectNotLoadedYet", func(h *harness) {
			h.m.pins = []config.Pin{{Owner: "acme", Number: 12}}
			h.send(tea.KeyPressMsg{Code: 'y', Text: "y"}) // the sidebar has focus
		}, "Project acme/12 is not loaded yet"},
		{"SelectAProjectFirst", func(h *harness) { h.send(tea.KeyPressMsg{Code: 'n', Text: "n"}) }, "Select a project first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.act(h)
			if got := h.shown(); got != tc.want {
				t.Fatalf("status %q, want %q", got, tc.want)
			}
			h.clock.WaitTimers(t, 1)
			h.clock.Advance(statusFor - time.Millisecond)
			if n := h.clock.Timers(); n != 1 {
				t.Fatalf("expired early (%d pending)", n)
			}
			if got := h.shown(); got != tc.want {
				t.Fatalf("status %q just before statusFor, want %q", got, tc.want)
			}
			h.clock.Advance(time.Millisecond)
			h.deliver()
			if got := h.shown(); got != "" {
				t.Errorf("status %q after statusFor, want it cleared", got)
			}
		})
	}
}

// An older status's expiry does not clear a newer one, even with the same
// text.
func TestANewerStatusOutlivesAnOlderExpiry(t *testing.T) {
	for _, later := range []string{"https://x/1", "https://x/2"} {
		t.Run(later, func(t *testing.T) {
			h := newHarness(t)
			h.send(openedMsg{url: "https://x/1"})
			h.clock.WaitTimers(t, 1)
			h.clock.Advance(statusFor - time.Second)
			h.send(openedMsg{url: later})
			h.clock.WaitTimers(t, 2)
			h.clock.Advance(time.Second)
			h.deliver() // the first expiry
			if got, want := h.shown(), "Opened "+later; got != want {
				t.Fatalf("status %q, want %q", got, want)
			}
			h.clock.Advance(statusFor - time.Second)
			h.deliver()
			if got := h.shown(); got != "" {
				t.Errorf("status %q, want it cleared", got)
			}
		})
	}
}

// Errors show a red ✗, stay well past statusFor, and give way to the next
// status.
func TestErrorsStayUntilTheNextStatus(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name string
		act  func(*harness)
		want string
	}{
		{"Open", func(h *harness) { h.send(openedMsg{url: "https://x/1", err: boom}) }, "Could not open https://x/1: boom"},
		{"Assign", func(h *harness) { h.send(assignedMsg{key: "acme/web#18", err: boom}) }, "Could not assign acme/web#18: boom"},
		{"Comment", func(h *harness) {
			h.m.composing, h.m.commentOn = true, row
			h.send(commentedMsg{err: boom})
		}, "Could not comment on acme/web#18: boom"},
		{"SetStatus", func(h *harness) {
			h.send(statusSetMsg{item: row.Item, opt: app.StatusOption{Name: "Done"}, err: boom})
		}, "Could not set acme/web#18 to Done: boom"},
		{"CreatePartial", func(h *harness) {
			item := app.Item{Repo: "acme/web", Number: 100, URL: "https://x/100"}
			h.send(createdMsg{item: item, err: &board.PartialError{Issue: item, Step: "add it to acme/12", Err: boom}})
		}, "created acme/web#100 (https://x/100) but could not add it to acme/12: boom"},
		{"Link", func(h *harness) { h.send(linkedMsg{ref: "acme/12", repo: "acme/web", link: true, err: boom}) }, "Could not link acme/web to acme/12: boom"},
		{"Unlink", func(h *harness) { h.send(linkedMsg{ref: "acme/12", repo: "acme/web", err: boom}) }, "Could not unlink acme/web from acme/12: boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.act(h)
			want := "✗ " + tc.want
			if got := h.shown(); got != want {
				t.Fatalf("status %q, want %q", got, want)
			}
			if styled := h.m.statusText(); !strings.HasPrefix(styled, red.Render("✗ ")) {
				t.Errorf("✗ not styled red: %q", styled)
			}
			h.clock.Advance(10 * statusFor)
			h.quiet()
			if got := h.shown(); got != want {
				t.Fatalf("status %q after 10×statusFor, want %q", got, want)
			}
			h.send(openedMsg{url: "https://x/9"})
			if got := h.shown(); got != "Opened https://x/9" {
				t.Errorf("status %q, want the next status", got)
			}
		})
	}
}

// Work in flight keeps its status past statusFor: only its outcome
// replaces it.
func TestInFlightStatusDoesNotExpire(t *testing.T) {
	h := newHarness(t)
	h.m.composing, h.m.commentOn = true, row
	h.send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	h.clock.WaitTimers(t, 1) // the spinner's tick
	time.Sleep(50 * time.Millisecond)
	if n := h.clock.Timers(); n != 1 {
		t.Fatalf("%d timers pending, want only the spinner's", n)
	}
	h.clock.Advance(statusFor)
	if got := h.shown(); !strings.HasSuffix(got, "Commenting on acme/web#18") {
		t.Errorf("status %q after statusFor, want it still in flight", got)
	}
}

// A failed refresh shows the red ✗ on the right of the status line.
func TestAFailedRefreshShowsTheCross(t *testing.T) {
	h := newHarness(t)
	h.m.refreshErr = errors.New("boom")
	if got := ansi.Strip(h.m.statusLine()); !strings.Contains(got, "✗ Refresh failed: boom") {
		t.Errorf("status line %q, want ✗ Refresh failed", got)
	}
	if got := h.m.statusLine(); !strings.Contains(got, red.Render("✗ ")) {
		t.Errorf("✗ not styled red: %q", got)
	}
}
