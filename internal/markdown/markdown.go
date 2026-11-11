// Package markdown renders GitHub Markdown (descriptions and comments) for
// a terminal with glamour, in MoonLink's Catppuccin Mocha theme (the
// palette of internal/tui/theme.go). The TUI's conversation view and the
// CLI's `issue view` on a terminal both render through it.
package markdown

import (
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/moonlink-cli/moonlink/internal/display"
)

// Catppuccin Mocha.
const (
	text     = "#cdd6f4"
	subtext0 = "#a6adc8"
	overlay0 = "#6c7086"
	overlay1 = "#7f849c"
	surface0 = "#313244"
	surface2 = "#585b70"
	blue     = "#89b4fa"
	lavender = "#b4befe"
	sapphire = "#74c7ec"
	sky      = "#89dceb"
	teal     = "#94e2d5"
	green    = "#a6e3a1"
	yellow   = "#f9e2af"
	peach    = "#fab387"
	maroon   = "#eba0ac"
	red      = "#f38ba8"
	mauve    = "#cba6f7"
	pink     = "#f5c2e7"
	base     = "#1e1e2e"
)

func color(c string) *string { return &c }

// style is glamour's dark style recolored with Catppuccin Mocha.
var style = func() ansi.StyleConfig {
	s := styles.DarkStyleConfig
	s.Document.Color = color(text)
	s.BlockQuote.Color = color(subtext0)
	s.Heading.Color = color(blue)
	s.H1.Color, s.H1.BackgroundColor = color(base), color(blue)
	s.H6.Color = color(lavender)
	s.HorizontalRule.Color = color(surface2)
	s.Link.Color = color(sapphire)
	s.LinkText.Color = color(blue)
	s.Image.Color = color(pink)
	s.ImageText.Color = color(overlay1)
	s.Code.Color, s.Code.BackgroundColor = color(peach), color(surface0)
	s.CodeBlock.Color = color(subtext0)
	c := *s.CodeBlock.Chroma
	c.Text.Color = color(text)
	c.Error.Color, c.Error.BackgroundColor = color(base), color(red)
	c.Comment.Color = color(overlay0)
	c.CommentPreproc.Color = color(pink)
	c.Keyword.Color = color(mauve)
	c.KeywordReserved.Color = color(mauve)
	c.KeywordNamespace.Color = color(mauve)
	c.KeywordType.Color = color(yellow)
	c.Operator.Color = color(sky)
	c.Punctuation.Color = color(overlay1)
	c.Name.Color = color(text)
	c.NameBuiltin.Color = color(red)
	c.NameTag.Color = color(mauve)
	c.NameAttribute.Color = color(yellow)
	c.NameClass.Color = color(yellow)
	c.NameDecorator.Color = color(peach)
	c.NameFunction.Color = color(blue)
	c.LiteralNumber.Color = color(peach)
	c.LiteralString.Color = color(green)
	c.LiteralStringEscape.Color = color(pink)
	c.GenericDeleted.Color = color(red)
	c.GenericInserted.Color = color(green)
	c.GenericSubheading.Color = color(teal)
	c.Background.BackgroundColor = color(surface0)
	s.CodeBlock.Chroma = &c
	s.Strikethrough.Color = color(overlay1)
	s.Emph.Color = color(maroon)
	return s
}()

// Render renders body at width cells: control characters removed (see
// display.CleanBlock), emoji shortcodes replaced, single newlines kept as
// line breaks, as on GitHub, and blank lines around the result trimmed.
// Every line is indented two cells.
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
	out, err := r.Render(display.CleanBlock(body))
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
