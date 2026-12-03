package appearance

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// ModeTheme changes colors for one color mode. Empty values inherit the palette.
type ModeTheme struct {
	Accent     string      `json:"accent,omitempty"`
	Link       string      `json:"link,omitempty"`
	Background *Background `json:"background,omitempty"`
}

// Background is an optional solid color or a two-stop gradient for the page.
type Background struct {
	Fill  string `json:"fill"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type themeOverrides struct {
	Light *ModeTheme `json:"light,omitempty"`
	Dark  *ModeTheme `json:"dark,omitempty"`
}

func encodeOverrides(project Project) (sql.NullString, error) {
	if project.Light == nil && project.Dark == nil {
		return sql.NullString{}, nil
	}
	data, err := json.Marshal(themeOverrides{Light: project.Light, Dark: project.Dark})
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode Flint theme overrides: %w", err)
	}

	return sql.NullString{String: string(data), Valid: true}, nil
}

const invalidColor = "Enter a color in #RRGGBB format."

func validateMode(fields map[string]string, key string, mode *ModeTheme) {
	if mode == nil {
		return
	}
	if !validColor(mode.Accent, false) {
		fields[key+"accent"] = invalidColor
	}
	if !validColor(mode.Link, false) {
		fields[key+"link"] = invalidColor
	}
	if bg := mode.Background; bg != nil {
		switch bg.Fill {
		case fillPalette, fillSolid, fillGradient:
		default:
			fields[key+"background.fill"] = "Choose a supported background fill."
		}
		validateStops(fields, key+"background.", bg.Fill, bg.Start, bg.End)
	}
}

func validateStops(fields map[string]string, key, fill, start, end string) {
	if !validColor(start, fill == fillSolid || fill == fillGradient) {
		fields[key+"start"] = invalidColor
	}
	if !validColor(end, fill == fillGradient) {
		fields[key+"end"] = invalidColor
	}
}

func normalizeMode(mode *ModeTheme) *ModeTheme {
	if mode == nil {
		return nil
	}
	result := ModeTheme{
		Accent: strings.ToUpper(mode.Accent),
		Link:   strings.ToUpper(mode.Link),
	}
	if bg := mode.Background; bg != nil && bg.Fill != fillPalette {
		start, end := normalizeStops(bg.Fill, bg.Start, bg.End)
		result.Background = &Background{Fill: bg.Fill, Start: start, End: end}
	}
	if result == (ModeTheme{}) {
		return nil
	}

	return &result
}

func normalizeStops(fill, start, end string) (normalizedStart, normalizedEnd string) {
	if fill == fillPalette {
		return "", ""
	}
	if fill != fillGradient {
		end = ""
	}

	return strings.ToUpper(start), strings.ToUpper(end)
}
