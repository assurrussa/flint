// Package appearance defines the public settings and outcomes for Flint's project appearance.
package appearance

// Project is the shared appearance configuration and its decimal revision.
// When saving, Revision is the revision expected by the caller. A nil Light
// or Dark keeps that mode's saved overrides. An empty ModeTheme clears them.
type Project struct {
	// A nil Design preserves the saved design. An explicit empty Design resets it.
	Design   *Design    `json:"design,omitempty"`
	Palette  string     `json:"palette"`
	Fill     string     `json:"fill"`
	Start    string     `json:"start"`
	End      string     `json:"end"`
	Revision string     `json:"revision"`
	Light    *ModeTheme `json:"light,omitempty"`
	Dark     *ModeTheme `json:"dark,omitempty"`
}

// ModeTheme changes colors for one color mode. Empty values inherit the palette.
type ModeTheme struct {
	Accent     string      `json:"accent,omitempty"`
	Link       string      `json:"link,omitempty"`
	Background *Background `json:"background,omitempty"`
}

// Background is an optional solid color or a two-stop gradient for the page.
// Intensity is a percentage from 0 to 100. Nil leaves it unspecified,
// preserving the distinction between older settings and an explicit zero.
type Background struct {
	Fill      string `json:"fill"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Intensity *int   `json:"intensity,omitempty"`
}

// Outcome contains the resulting appearance and reports whether it was written.
type Outcome struct {
	Project Project
	Changed bool
}

// ValidationError contains field-indexed errors for an invalid preference.
type ValidationError struct {
	Fields map[string]string
}

func (*ValidationError) Error() string { return "invalid appearance settings" }

// ConflictError contains the current project when a revision is stale.
type ConflictError struct {
	Current Project
}

func (*ConflictError) Error() string { return "project appearance has changed" }

// Design holds common interface choices and independent light and dark surfaces.
// Empty values retain Flint's defaults.
type Design struct {
	// GradientSpeed opts primary action gradients into motion. Empty and static disable it.
	GradientSpeed string    `json:"gradientSpeed,omitempty"`
	Font          string    `json:"font,omitempty"`
	Radius        string    `json:"radius,omitempty"`
	Density       string    `json:"density,omitempty"`
	TextSize      string    `json:"textSize,omitempty"`
	Light         *Surfaces `json:"light,omitempty"`
	Dark          *Surfaces `json:"dark,omitempty"`
}

// Surfaces uses the same solid, gradient and intensity controls as the page.
type Surfaces struct {
	Sidebar *Background `json:"sidebar,omitempty"`
	Header  *Background `json:"header,omitempty"`
}
