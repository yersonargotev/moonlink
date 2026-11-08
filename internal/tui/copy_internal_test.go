package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// A copy's status clears after copiedFor on the app clock, unless the
// status line has moved on.
func TestCopyStatusExpires(t *testing.T) {
	for _, tc := range []struct {
		name, later, want string
	}{
		{"Expires", "", ""},
		{"SupersededStays", "Assigned acme/web#18", "Assigned acme/web#18"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := fake.NewClock(fake.Epoch)
			m, cmd := New(fake.NewApp(t, fake.WithClock(clock))).showCopyStatus("Copied x")
			done := make(chan tea.Msg)
			go func() { done <- cmd() }()
			clock.WaitTimers(t, 1)
			clock.Advance(copiedFor - time.Second)
			if n := clock.Timers(); n != 1 {
				t.Fatalf("expired a second early (%d pending)", n)
			}
			clock.Advance(time.Second)
			if tc.later != "" {
				m.status = tc.later
			}
			next, _ := m.Update(<-done)
			if got := next.(Model).status; got != tc.want {
				t.Errorf("status %q, want %q", got, tc.want)
			}
		})
	}
}

// The copy menu offers at most maxLinkedPRs linked pull requests, keyed
// 1 to 9, and leaves out options without a value.
func TestCopyOptionsCapLinkedPRsAndSkipEmptyValues(t *testing.T) {
	var r today.Row
	r.Item = app.Item{Repo: "acme/web", Number: 1, URL: "not a url"}
	for i := range 11 {
		r.Item.PullRequests = append(r.Item.PullRequests, app.PullRef{Repo: "acme/web", Number: 100 + i, URL: fmt.Sprintf("https://github.com/acme/web/pull/%d", 100+i)})
	}
	var keys []string
	for _, o := range copyOptions(r) {
		keys = append(keys, o.key)
	}
	// no repo (unparseable URL) and no project URL
	if got, want := strings.Join(keys, ""), "y#123456789"; got != want {
		t.Errorf("keys %q, want %q", got, want)
	}
}
