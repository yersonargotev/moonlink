package desktop

import (
	"fmt"
	"strings"

	"github.com/yersonargotev/moonlink/internal/theme"
)

// TokensCSS is the frontend's stylesheet of the theme's semantic tokens
// (desktop/frontend/src/tokens.css): one --ml-<token> custom property per
// token, Latte for the system's light appearance and Mocha, the TUI's
// colors, for the dark one.
func TokensCSS() string {
	var b strings.Builder
	b.WriteString("/* Generated from internal/theme by: go test ./internal/desktop -run TestFrontendTokens -update. Do not edit. */\n\n")
	b.WriteString(":root {\n  color-scheme: light dark;\n")
	writeTokens(&b, "  ", theme.Latte)
	b.WriteString("}\n\n@media (prefers-color-scheme: dark) {\n  :root {\n")
	writeTokens(&b, "    ", theme.Mocha)
	b.WriteString("  }\n}\n")
	return b.String()
}

func writeTokens(b *strings.Builder, indent string, p theme.Palette) {
	for _, t := range p.Tokens() {
		fmt.Fprintf(b, "%s--ml-%s: %s;\n", indent, t.Name, t.Color)
	}
}
