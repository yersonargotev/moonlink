// Package markdown renders GitHub Markdown (descriptions, comments,
// reviews) for a terminal with glamour, in MoonLink's Catppuccin Mocha
// palette (internal/theme). Conversations render through it, in the TUI
// and in the CLI on a terminal.
package markdown

import (
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/yersonargotev/moonlink/internal/theme"
)

func color(c string) *string { return &c }

// style is glamour's dark style recolored with Catppuccin Mocha.
var style = func() ansi.StyleConfig {
	s := styles.DarkStyleConfig
	s.Document.Color = color(theme.Text)
	s.BlockQuote.Color = color(theme.Subtext0)
	s.Heading.Color = color(theme.Blue)
	s.H1.Color, s.H1.BackgroundColor = color(theme.Base), color(theme.Blue)
	s.H6.Color = color(theme.Lavender)
	s.HorizontalRule.Color = color(theme.Surface2)
	s.Link.Color = color(theme.Sapphire)
	s.LinkText.Color = color(theme.Blue)
	s.Image.Color = color(theme.Pink)
	s.ImageText.Color = color(theme.Overlay1)
	s.Code.Color, s.Code.BackgroundColor = color(theme.Peach), color(theme.Surface0)
	s.CodeBlock.Color = color(theme.Subtext0)
	c := *s.CodeBlock.Chroma
	c.Text.Color = color(theme.Text)
	c.Error.Color, c.Error.BackgroundColor = color(theme.Base), color(theme.Red)
	c.Comment.Color = color(theme.Overlay0)
	c.CommentPreproc.Color = color(theme.Pink)
	c.Keyword.Color = color(theme.Mauve)
	c.KeywordReserved.Color = color(theme.Mauve)
	c.KeywordNamespace.Color = color(theme.Mauve)
	c.KeywordType.Color = color(theme.Yellow)
	c.Operator.Color = color(theme.Sky)
	c.Punctuation.Color = color(theme.Overlay1)
	c.Name.Color = color(theme.Text)
	c.NameBuiltin.Color = color(theme.Red)
	c.NameTag.Color = color(theme.Mauve)
	c.NameAttribute.Color = color(theme.Yellow)
	c.NameClass.Color = color(theme.Yellow)
	c.NameDecorator.Color = color(theme.Peach)
	c.NameFunction.Color = color(theme.Blue)
	c.LiteralNumber.Color = color(theme.Peach)
	c.LiteralString.Color = color(theme.Green)
	c.LiteralStringEscape.Color = color(theme.Pink)
	c.GenericDeleted.Color = color(theme.Red)
	c.GenericInserted.Color = color(theme.Green)
	c.GenericSubheading.Color = color(theme.Teal)
	c.Background.BackgroundColor = color(theme.Surface0)
	s.CodeBlock.Chroma = &c
	s.Strikethrough.Color = color(theme.Overlay1)
	s.Emph.Color = color(theme.Maroon)
	return s
}()

// Render renders body at width cells: emoji shortcodes replaced, single
// newlines kept as line breaks, as on GitHub, and blank lines around the
// result trimmed. Every line is indented two cells. body must already be
// safe to draw (display.CleanBlock), so that a caller that rewrites it
// further (the TUI, for wcwidth terminals) cleans it once.
func Render(body string, width int) (string, error) {
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(max(width, 1)),
		glamour.WithEmoji(),
		glamour.WithPreservedNewLines(),
	)
	if err != nil {
		return "", err
	}
	out, err := r.Render(body)
	if err != nil {
		return "", err
	}
	return trimBlankLines(out), nil
}

// trimBlankLines drops the leading and trailing lines of s that hold only
// spaces, styled or not.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	blank := func(l string) bool { return strings.TrimSpace(xansi.Strip(l)) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
