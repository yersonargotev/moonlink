package theme_test

import (
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/theme"
)

func tokens(p theme.Palette) map[string]string {
	m := map[string]string{}
	for _, t := range p.Tokens() {
		m[t.Name] = t.Color
	}
	return m
}

func TestTheTUIDrawsWithTheMochaTokens(t *testing.T) {
	mocha := tokens(theme.Mocha)
	checks := []struct {
		token string
		style lipgloss.Style
	}{
		{"state-open", theme.State("open")},
		{"state-merged", theme.State("merged")},
		{"state-closed", theme.State("closed")},
		{"review-requested", theme.Review(app.ReviewRequested)},
		{"checks-passing", theme.Checks(app.ChecksCellPassing)},
		{"checks-pending", theme.Checks(app.ChecksCellPending)},
		{"checks-failing", theme.Checks(app.ChecksCellFailing)},
		{"checks-conflict", theme.Checks(app.ChecksCellConflict)},
		{"status-in-progress", theme.Status(app.GroupInProgress)},
		{"status-done", theme.Status(app.GroupDone)},
		{"muted", theme.Muted},
		{"author", theme.Author},
		{"diff-added", theme.DiffLine("+x")},
	}
	for _, c := range checks {
		if got, want := c.style.GetForeground(), lipgloss.Color(mocha[c.token]); got != want {
			t.Errorf("%s: TUI color %v, token %v", c.token, got, want)
		}
	}
	// Catppuccin Mocha, as the TUI has always drawn.
	if mocha["state-open"] != "#a6e3a1" || mocha["background"] != "#1e1e2e" || mocha["accent"] != "#89b4fa" {
		t.Errorf("Mocha tokens = %v", mocha)
	}
}

func TestLatteHasEveryTokenInCatppuccinLatte(t *testing.T) {
	mocha, latte := theme.Mocha.Tokens(), theme.Latte.Tokens()
	if len(latte) != len(mocha) {
		t.Fatalf("Latte has %d tokens, Mocha %d", len(latte), len(mocha))
	}
	for i := range mocha {
		if latte[i].Name != mocha[i].Name {
			t.Errorf("token %d: Latte %q, Mocha %q", i, latte[i].Name, mocha[i].Name)
		}
	}
	l := tokens(theme.Latte)
	if l["state-open"] != "#40a02b" || l["background"] != "#eff1f5" || l["accent"] != "#1e66f5" || l["text"] != "#4c4f69" {
		t.Errorf("Latte tokens = %v", l)
	}
}

// passing, pending, failing, and conflict read apart at a glance in the
// TUI and in both of the desktop app's appearances.
func TestTheChecksCellsHaveDistinctColors(t *testing.T) {
	for _, p := range []struct {
		name    string
		palette theme.Palette
	}{{"Mocha", theme.Mocha}, {"Latte", theme.Latte}} {
		m := tokens(p.palette)
		seen := map[string]string{}
		for _, token := range []string{"checks-passing", "checks-pending", "checks-failing", "checks-conflict"} {
			c := m[token]
			if c == "" {
				t.Errorf("%s: no %s token", p.name, token)
				continue
			}
			if other, ok := seen[c]; ok {
				t.Errorf("%s: %s and %s are both %s", p.name, token, other, c)
			}
			seen[c] = token
		}
	}
}

// The checks cell sits next to the review cell, so a pending or
// conflicting pull request does not borrow a review color: pending is not
// "review required", and a Conflict is not a review request. passing and
// failing share approved's and changes requested's colors on purpose: good
// and bad mean the same in both.
func TestPendingAndConflictDoNotReuseAReviewColor(t *testing.T) {
	for _, p := range []struct {
		name    string
		palette theme.Palette
	}{{"Mocha", theme.Mocha}, {"Latte", theme.Latte}} {
		m := tokens(p.palette)
		for _, checks := range []string{"checks-pending", "checks-conflict"} {
			for _, review := range []string{"review-approved", "review-changes", "review-required", "review-requested"} {
				if m[checks] == m[review] {
					t.Errorf("%s: %s and %s are both %s", p.name, checks, review, m[checks])
				}
			}
		}
	}
}
