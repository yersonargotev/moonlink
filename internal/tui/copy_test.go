package tui_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/fake"
)

// y opens the copy menu for the highlighted issue in place of the detail.
func TestYOpensTheCopyMenu(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Issue", "y"},                  // #18 links PR #21
		{"IssueWithoutLinkedPRs", "jy"}, // #2
		{"PullRequest", "2y"},
		{"Today", "3y"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _ := startBoards(t)
			press(tm, "\r\t")
			press(tm, tc.keys)
			waitText(t, tm, "Reference")
			ctrlCAndGolden(t, tm) // q is not a menu key

		})
	}
}

// Each menu key copies its value through the System port and says so.
func TestCopyMenuKeysCopyTheirValue(t *testing.T) {
	for _, tc := range []struct{ name, keys, want string }{
		{"URL", "yy", "https://github.com/acme/web/issues/18"},
		{"Reference", "y#", "acme/web#18"},
		{"Repo", "yr", "https://github.com/acme/web"},
		{"Project", "yp", "https://github.com/orgs/acme/projects/12"},
		{"LinkedPR", "y1", "https://github.com/acme/web/pull/21"},
		{"PullRequestURL", "2yy", "https://github.com/acme/web/pull/21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, sys := startBoards(t)
			press(tm, "\r\t")
			press(tm, tc.keys)
			waitText(t, tm, "Copied "+tc.want)
			if got := sys.Copied(); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("copied %q, want %q", got, tc.want)
			}
			tm.Type("q")
			tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
		})
	}
}

// esc closes the menu without copying, and keys go back to the list.
func TestEscClosesTheCopyMenu(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "\r\t")
	press(tm, "y\x1bo")
	waitText(t, tm, "Opened")
	if got := sys.Copied(); len(got) != 0 {
		t.Errorf("copied %q, want nothing", got)
	}
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// In the sidebar, y copies the highlighted project's URL without a menu.
func TestYInTheSidebarCopiesTheProjectURL(t *testing.T) {
	tm, sys := startBoards(t)
	press(tm, "y")
	want := "https://github.com/orgs/acme/projects/12"
	waitText(t, tm, "Copied "+want)
	if got := sys.Copied(); !slices.Equal(got, []string{want}) {
		t.Errorf("copied %q, want %q", got, want)
	}
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// Over SSH, or when the OS clipboard fails, the value goes to the terminal
// as OSC 52 (also wrapped for tmux inside tmux) and is reported as sent.
func TestCopyFallsBackToOSC52(t *testing.T) {
	url := "https://github.com/acme/web/issues/18"
	osc52 := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(url))
	for _, tc := range []struct {
		name     string
		setup    func(*fake.System)
		wantTmux bool
	}{
		{"SSH", func(s *fake.System) { s.SetEnv("SSH_CONNECTION", "10.0.0.1 22 10.0.0.2 22") }, false},
		{"SSHInTmux", func(s *fake.System) { s.SetEnv("SSH_TTY", "/dev/pts/1"); s.SetEnv("TMUX", "/tmp/tmux-1/default,1,0") }, true},
		{"NativeFails", func(s *fake.System) { s.FailClipboard(errors.New("no clipboard utilities")) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := pinnedSystem(t, pinnedConfig)
			tc.setup(sys)
			tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(boardsGitHub())))
			waitText(t, tm, "Updated 09:00")
			press(tm, "\r\t")
			press(tm, "yy")
			var out []byte
			teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
				out = append(out, b...)
				return bytes.Contains(out, []byte("to the terminal clipboard")) && bytes.Contains(out, []byte(osc52))
			}, teatest.WithDuration(2*time.Second))
			if got := bytes.Contains(out, []byte("\x1bPtmux;")); got != tc.wantTmux {
				t.Errorf("tmux passthrough sent = %v, want %v", got, tc.wantTmux)
			}
			if got := sys.Copied(); len(got) != 0 {
				t.Errorf("native clipboard got %q, want nothing", got)
			}
			tm.Type("q")
			tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
		})
	}
}
