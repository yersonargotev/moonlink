package display_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/display"
)

func TestCleanTurnsTabsAndNewlinesIntoSpaces(t *testing.T) {
	if got, want := display.Clean("a\tb\nc\rd"), "a b c d"; got != want {
		t.Errorf("Clean = %q, want %q", got, want)
	}
}

func TestCleanRemovesControlCharacters(t *testing.T) {
	in := "\x1b[31mred\x1b[0m bell\x07 nul\x00 del\x7f c1\u0085\u009b end"
	if got, want := display.Clean(in), "[31mred[0m bell nul del c1 end"; got != want {
		t.Errorf("Clean = %q, want %q", got, want)
	}
}

func TestCleanRemovesBidiControls(t *testing.T) {
	in := "a\u202ab\u202bc\u202cd\u202de\u202ef\u2066g\u2067h\u2068i\u2069j"
	if got, want := display.Clean(in), "abcdefghij"; got != want {
		t.Errorf("Clean = %q, want %q", got, want)
	}
}

func TestCleanKeepsEmojiSequencesCJKAndCombiningMarks(t *testing.T) {
	for _, s := range []string{"👩\u200d💻", "🇨🇴", "❤\ufe0f", "日本語", "e\u0301", "plain"} {
		if got := display.Clean(s); got != s {
			t.Errorf("Clean(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestForWcWidthMakesBothWidthMethodsAgree(t *testing.T) {
	for _, s := range []string{"👩\u200d💻 dev", "❤\ufe0f", "👍🏽", "1\ufe0f\u20e3", "🇨🇴", "日本語", "e\u0301", "plain"} {
		got := display.ForWcWidth(s)
		if g, wc := ansi.StringWidth(got), ansi.StringWidthWc(got); g != wc {
			t.Errorf("ForWcWidth(%q) = %q: grapheme width %d, wcwidth %d", s, got, g, wc)
		}
	}
}

func TestForWcWidthSplitsAZWJSequenceIntoItsEmoji(t *testing.T) {
	if got, want := display.ForWcWidth("👩\u200d💻 dev"), "👩💻 dev"; got != want {
		t.Errorf("ForWcWidth = %q, want %q", got, want)
	}
}

func TestForWcWidthKeepsTextWhoseWidthsAlreadyAgree(t *testing.T) {
	for _, s := range []string{"🇨🇴", "日本語", "e\u0301", "plain"} {
		if got := display.ForWcWidth(s); got != s {
			t.Errorf("ForWcWidth(%q) = %q, want it unchanged", s, got)
		}
	}
}
