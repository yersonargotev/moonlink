package display_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/display"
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
	in := "a‪b‫c‬d‭e‮f⁦g⁧h⁨i⁩j"
	if got, want := display.Clean(in), "abcdefghij"; got != want {
		t.Errorf("Clean = %q, want %q", got, want)
	}
}

func TestCleanKeepsEmojiSequencesCJKAndCombiningMarks(t *testing.T) {
	for _, s := range []string{"👩‍💻", "🇨🇴", "❤️", "日本語", "é", "plain"} {
		if got := display.Clean(s); got != s {
			t.Errorf("Clean(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestForWcWidthMakesBothWidthMethodsAgree(t *testing.T) {
	for _, s := range []string{"👩‍💻 dev", "❤️", "👍🏽", "1️⃣", "🇨🇴", "日本語", "é", "plain"} {
		got := display.ForWcWidth(s)
		if g, wc := ansi.StringWidth(got), ansi.StringWidthWc(got); g != wc {
			t.Errorf("ForWcWidth(%q) = %q: grapheme width %d, wcwidth %d", s, got, g, wc)
		}
	}
}

func TestForWcWidthSplitsAZWJSequenceIntoItsEmoji(t *testing.T) {
	if got, want := display.ForWcWidth("👩‍💻 dev"), "👩💻 dev"; got != want {
		t.Errorf("ForWcWidth = %q, want %q", got, want)
	}
}

func TestForWcWidthKeepsTextWhoseWidthsAlreadyAgree(t *testing.T) {
	for _, s := range []string{"🇨🇴", "日本語", "é", "plain"} {
		if got := display.ForWcWidth(s); got != s {
			t.Errorf("ForWcWidth(%q) = %q, want it unchanged", s, got)
		}
	}
}
