package theme

// Palette is the colors of one Catppuccin flavor that MoonLink uses.
type Palette struct {
	Base, Mantle, Text, Subtext0, Overlay1, Surface0, Surface1, Surface2  string
	Blue, Lavender, Sapphire, Sky, Green, Yellow, Peach, Red, Mauve, Pink string
}

// Mocha is the dark flavor: the TUI's, and the desktop app's dark appearance.
var Mocha = Palette{
	Base: Base, Mantle: "#181825", Text: Text, Subtext0: Subtext0, Overlay1: Overlay1,
	Surface0: Surface0, Surface1: Surface1, Surface2: Surface2,
	Blue: Blue, Lavender: Lavender, Sapphire: Sapphire, Sky: Sky, Green: Green, Yellow: Yellow, Peach: Peach, Red: Red, Mauve: Mauve,
	Pink: Pink,
}

// Latte is the light flavor, the desktop app's light appearance. The TUI
// stays dark.
var Latte = Palette{
	Base: "#eff1f5", Mantle: "#e6e9ef", Text: "#4c4f69", Subtext0: "#6c6f85", Overlay1: "#8c8fa1",
	Surface0: "#ccd0da", Surface1: "#bcc0cc", Surface2: "#acb0be",
	Blue: "#1e66f5", Lavender: "#7287fd", Sapphire: "#209fb5", Sky: "#04a5e5", Green: "#40a02b", Yellow: "#df8e1d", Peach: "#fe640b",
	Red: "#d20f39", Mauve: "#8839ef", Pink: "#ea76cb",
}

// Token is a semantic color: what a color means in MoonLink (an open
// state, a review request, the accent), not which color it is.
type Token struct {
	Name  string
	Color string
}

// Tokens are p's semantic colors, always in the same order. The TUI's
// styles draw with Mocha's, and the desktop app's stylesheet is generated
// from Mocha's and Latte's, so the two interfaces share one meaning per
// color.
func (p Palette) Tokens() []Token {
	return []Token{
		{"background", p.Base},
		{"sidebar", p.Mantle},
		{"surface", p.Surface0},
		{"selected", p.Surface1},
		{"border", p.Surface2},
		{"text", p.Text},
		{"muted", p.Subtext0},
		{"accent", p.Blue},
		{"author", p.Blue},
		{"review-thread", p.Mauve},
		{"state-open", p.Green},
		{"state-draft", p.Overlay1},
		{"state-merged", p.Mauve},
		{"state-closed", p.Red},
		{"review-approved", p.Green},
		{"review-changes", p.Red},
		{"review-required", p.Yellow},
		{"review-requested", p.Peach},
		{"checks-passing", p.Green},
		{"checks-pending", p.Lavender},
		{"checks-failing", p.Red},
		{"checks-conflict", p.Pink},
		{"status-in-progress", p.Yellow},
		{"status-up-next", p.Sapphire},
		{"status-done", p.Mauve},
		{"verdict-approved", p.Green},
		{"verdict-changes", p.Red},
		{"diff-added", p.Green},
		{"diff-deleted", p.Red},
		{"diff-hunk", p.Sky},
	}
}

// mocha is Mocha's tokens by name, for the TUI's styles.
var mocha = func() map[string]string {
	m := map[string]string{}
	for _, t := range Mocha.Tokens() {
		m[t.Name] = t.Color
	}
	return m
}()
