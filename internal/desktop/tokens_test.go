package desktop_test

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
)

var update = flag.Bool("update", false, "rewrite the frontend's generated tokens.css")

const tokensCSS = "../../desktop/frontend/src/tokens.css"

// The frontend's colors are the TUI theme's semantic tokens. Regenerate
// them with: go test ./internal/desktop -run TestFrontendTokens -update
func TestFrontendTokensAreTheThemesTokens(t *testing.T) {
	css := desktop.TokensCSS()
	if *update {
		if err := os.WriteFile(tokensCSS, []byte(css), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{
		"--ml-state-open: #40a02b;", // Latte, the light appearance
		"@media (prefers-color-scheme: dark)",
		"--ml-state-open: #a6e3a1;", // Mocha, the dark one
	} {
		if !strings.Contains(css, want) {
			t.Errorf("TokensCSS lacks %q:\n%s", want, css)
		}
	}
	got, err := os.ReadFile(tokensCSS)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != css {
		t.Errorf("%s is stale; run go test ./internal/desktop -run TestFrontendTokens -update", tokensCSS)
	}
}
