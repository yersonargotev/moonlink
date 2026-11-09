package tui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

// requireAbsent fails if view contains any of s.
func requireAbsent(t *testing.T, view string, s ...string) {
	t.Helper()
	for _, x := range s {
		if strings.Contains(view, x) {
			t.Errorf("view shows %q:\n%s", x, view)
		}
	}
}

// A filter shows each matching issue under its ancestors, though they do
// not match, and leaves out what neither matches nor leads to a match; the
// counter counts the matches only.
func TestTheFilterShowsMatchesUnderTheirAncestors(t *testing.T) {
	tm := startIssueTree(t)
	press(tm, "\t/validate\r")
	view := finalView(t, tm)
	requireLines(t, view,
		"[mine 1/15]",
		"› #18  ▾ Login revamp 1/3",
		"  #19    ▾ Login form 1/1",
		"  #20        Validate the login form",
	)
	requireAbsent(t, view, "Rate limit login", "Dark mode", "Session")
}

// faint is the SGR sequence that starts faint text.
const faint = "\x1b[2m"

// rawLine is the line of tm's final view, styles kept, that contains s.
func rawLine(t *testing.T, tm *teatest.TestModel, s string) string {
	t.Helper()
	tm.Type("q")
	view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(ansi.Strip(l), s) {
			return l
		}
	}
	t.Fatalf("no line contains %q:\n%s", s, ansi.Strip(view))
	return ""
}

// An ancestor shown for a match below it renders faint; the match does
// not.
func TestAncestorsShownForAMatchAreFaint(t *testing.T) {
	for _, tc := range []struct {
		name, row string
		faint     bool
	}{
		{"Ancestor", "  #18  ▾ Login revamp", true},
		{"Match", "  #20        Validate", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startIssueTree(t)
			press(tm, "\t/validate\rj") // the highlight on #19
			line := rawLine(t, tm, tc.row)
			if got := strings.Contains(line, faint+tc.row); got != tc.faint {
				t.Errorf("faint = %v, want %v: %q", got, tc.faint, line)
			}
		})
	}
}

// While a filter is in use the fold keys do nothing: what was collapsed
// stays collapsed but is shown, nothing collapses, and the highlight does
// not climb; clearing the filter restores the folds from before it.
func TestFoldKeysAreInertWhileFiltering(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		want, not  []string
	}{
		{"CollapsedParentsShowTheirMatches", "\th/validate\r",
			[]string{"› #18  ▾ Login revamp", "  #20        Validate"}, []string{"▸"}},
		{"HCollapsesNothing", "\t/validate\rh",
			[]string{"› #18  ▾ Login revamp", "  #20        Validate"}, []string{"▸"}},
		{"HDoesNotClimb", "\t/validate\rjjh",
			[]string{"  #19    ▾ Login form", "› #20        Validate"}, []string{"▸"}},
		{"ClearingRestoresACollapsedParent", "\th/validate\rl\x1b",
			[]string{"› #18  ▸ Login revamp"}, []string{"#19", "#20"}},
		{"ClearingRestoresAnExpandedParent", "\t/validate\rh\x1b",
			[]string{"› #18  ▾ Login revamp", "  #19    ▾ Login form"}, []string{"▸"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startIssueTree(t)
			press(tm, tc.keys)
			view := finalView(t, tm)
			requireLines(t, view, tc.want...)
			requireAbsent(t, view, tc.not...)
		})
	}
}

// The footer names no fold key while a filter is in use.
func TestTheFooterNamesNoFoldKeyWhileFiltering(t *testing.T) {
	for _, keys := range []string{"\t/validate\r", "\t/validate\rj"} {
		tm := startIssueTree(t)
		press(tm, keys)
		view := finalView(t, tm)
		footer := view[strings.LastIndex(view, "\n")+1:]
		if strings.Contains(footer, "collapse") || strings.Contains(footer, "expand") {
			t.Errorf("%q: footer %q names a fold key", keys, footer)
		}
	}
}
