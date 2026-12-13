// Package theme is MoonLink's look: the Catppuccin Mocha palette, with Blue
// as the accent, its semantic tokens (tokens.go, with Latte for the desktop
// app's light appearance), and the conversation styles that the CLI's `issue view`
// and `pr view` and the TUI's conversation view share. internal/markdown
// renders Markdown in the same palette.
package theme

import (
	"charm.land/lipgloss/v2"

	"github.com/yersonargotev/moonlink/internal/app"
)

// Catppuccin Mocha.
const (
	Base     = "#1e1e2e"
	Text     = "#cdd6f4"
	Subtext0 = "#a6adc8"
	Overlay0 = "#6c7086"
	Overlay1 = "#7f849c"
	Surface0 = "#313244"
	Surface1 = "#45475a"
	Surface2 = "#585b70"
	Blue     = "#89b4fa"
	Lavender = "#b4befe"
	Sapphire = "#74c7ec"
	Sky      = "#89dceb"
	Teal     = "#94e2d5"
	Green    = "#a6e3a1"
	Yellow   = "#f9e2af"
	Peach    = "#fab387"
	Maroon   = "#eba0ac"
	Red      = "#f38ba8"
	Mauve    = "#cba6f7"
	Pink     = "#f5c2e7"
)

var (
	// Muted is secondary text: ages, associations, links, context.
	Muted = fg(mocha["muted"])
	// Author is a message's author (in the CLI, its whole header).
	Author = fg(mocha["author"]).Bold(true)
	// ReviewThread is a review thread's anchor.
	ReviewThread = fg(mocha["review-thread"]).Bold(true)

	verdicts = map[app.ReviewState]lipgloss.Style{
		app.ReviewApproved:         fg(mocha["verdict-approved"]).Bold(true),
		app.ReviewChangesRequested: fg(mocha["verdict-changes"]).Bold(true),
	}
	// states are GitHub's state colors in the palette: open green, merged
	// mauve, closed red, a draft pull request muted.
	states = map[string]lipgloss.Style{
		"open":   fg(mocha["state-open"]),
		"draft":  fg(mocha["state-draft"]).Italic(true),
		"merged": fg(mocha["state-merged"]),
		"closed": fg(mocha["state-closed"]),
	}
	reviews = map[string]lipgloss.Style{
		app.ReviewLabelApproved: fg(mocha["review-approved"]),
		app.ReviewLabelChanges:  fg(mocha["review-changes"]),
		app.ReviewLabelRequired: fg(mocha["review-required"]),
		app.ReviewRequested:     fg(mocha["review-requested"]),
	}
	checks = map[app.ChecksCell]lipgloss.Style{
		app.ChecksCellPassing:  fg(mocha["checks-passing"]),
		app.ChecksCellPending:  fg(mocha["checks-pending"]),
		app.ChecksCellFailing:  fg(mocha["checks-failing"]),
		app.ChecksCellConflict: fg(mocha["checks-conflict"]),
	}
	statuses = map[app.StatusGroup]lipgloss.Style{
		app.GroupInProgress: fg(mocha["status-in-progress"]),
		app.GroupUpNext:     fg(mocha["status-up-next"]),
		app.GroupDone:       fg(mocha["status-done"]),
	}
	diff = map[byte]lipgloss.Style{
		'+': fg(mocha["diff-added"]),
		'-': fg(mocha["diff-deleted"]),
		'@': fg(mocha["diff-hunk"]),
	}
)

func fg(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }

// plain is the style of a value without a color of its own.
var plain = lipgloss.NewStyle()

// State is the style of an item's state label (app.Item.StateLabel); an
// unknown label is plain.
func State(label string) lipgloss.Style { return lookup(states, label) }

// Review is the style of a pull request's review label
// (app.Item.ReviewLabel): approved green, changes requested red, review
// required yellow, a review request for the user peach; an unknown label is
// plain.
func Review(label string) lipgloss.Style { return lookup(reviews, label) }

// Checks is the style of a pull request's checks cell
// (app.Item.ChecksCell): passing green, pending lavender, failing red, a
// Conflict pink; an empty cell is plain. Pending and a Conflict keep apart
// from the review cell's yellow and peach beside them.
func Checks(cell app.ChecksCell) lipgloss.Style { return lookup(checks, cell) }

// Status is the style of a project Status in group g: in progress yellow,
// up next sapphire, done mauve; a Status in no group is plain.
func Status(g app.StatusGroup) lipgloss.Style { return lookup(statuses, g) }

func lookup[K comparable](m map[K]lipgloss.Style, k K) lipgloss.Style {
	if s, ok := m[k]; ok {
		return s
	}
	return plain
}

// ReviewThreadIndent is how far a review thread sits under its review.
const ReviewThreadIndent = "  "

// Verdict is the style of a review's verdict: approved and changes
// requested in their colors, the others neutral (Muted).
func Verdict(s app.ReviewState) lipgloss.Style {
	if v, ok := verdicts[s]; ok {
		return v
	}
	return Muted
}

// DiffLine is the style of a diff hunk's line, by its first byte: added,
// deleted, and the hunk's header in their colors, context lines Muted.
func DiffLine(l string) lipgloss.Style {
	if l != "" {
		if s, ok := diff[l[0]]; ok {
			return s
		}
	}
	return Muted
}
