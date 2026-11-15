package tui_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// worstCaseShown is the start of fake.WorstCaseTitle as the TUI draws it:
// controls gone, the tab a space, the escape sequence plain text.
const worstCaseShown = "Tab here [31mred[0m bell rloab"

// startWorstCase is startBoards with acme/web#18 titled fake.WorstCaseTitle.
// With graphemes it first reports Unicode core mode 2027, as a terminal
// that supports it does, so the renderer measures by grapheme width.
func startWorstCase(t *testing.T, graphemes bool) *teatest.TestModel {
	t.Helper()
	gh := boardsGitHub()
	b := roadmapBoard()
	b.Items[0].Title = fake.WorstCaseTitle
	gh.SetBoard("github.com", "tok-alice", b)
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)), fake.WithGitHub(gh)))
	if graphemes {
		tm.Send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	}
	waitText(t, tm, "Updated 09:00")
	return tm
}

// requireWorstCaseScreen fails unless view shows the sanitized title, no
// control or bidi character, and every bordered line exactly the 100
// columns wide that the renderer, measuring with width, draws it.
func requireWorstCaseScreen(t *testing.T, view string, width func(string) int) {
	t.Helper()
	if i := strings.IndexAny(view, "\a\t\u202e"); i >= 0 {
		t.Errorf("screen keeps a control character at byte %d", i)
	}
	plain := ansi.Strip(view)
	if !strings.Contains(plain, worstCaseShown) {
		t.Errorf("screen lacks %q:\n%s", worstCaseShown, plain)
	}
	for i, line := range strings.Split(plain, "\n") {
		if strings.ContainsAny(line, "│┃") && width(line) != 100 {
			t.Errorf("line %d is %d cells wide, want 100:\n%s", i, width(line), plain)
		}
	}
}

func TestWorstCaseTitleRendersAsPlainAlignedText(t *testing.T) {
	views := []struct {
		name string
		keys string // typed in the list after the first refresh
		show string // waited for after the keys, if any
	}{
		{"list and detail", "", ""},
		{"copy menu", "y", "Reference"},
		{"status picker", "s", "Set status"},
		{"today", "3", "In progress ("},
	}
	modes := []struct {
		name      string
		graphemes bool
		width     func(string) int
	}{
		{"wcwidth", false, ansi.StringWidthWc},
		{"grapheme width", true, ansi.StringWidth},
	}
	for _, mode := range modes {
		for _, v := range views {
			t.Run(mode.name+"/"+v.name, func(t *testing.T) {
				tm := startWorstCase(t, mode.graphemes)
				press(tm, "\r"+v.keys) // enter moves into the list
				if v.show != "" {
					waitText(t, tm, v.show)
				}
				tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
				fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
				requireWorstCaseScreen(t, fm.View().Content, mode.width)
			})
		}
	}
}

func TestWorstCaseTitleKeepsTheZWJEmojiOnlyWhenTheTerminalMeasuresGraphemes(t *testing.T) {
	for _, tc := range []struct {
		graphemes bool
		want      string
	}{
		{false, "👩💻"},
		{true, "👩\u200d💻"},
	} {
		tm := startWorstCase(t, tc.graphemes)
		tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second))
		if view := ansi.Strip(fm.View().Content); !strings.Contains(view, tc.want) {
			t.Errorf("graphemes %v: detail lacks %q:\n%s", tc.graphemes, tc.want, view)
		}
	}
}
