package project

import (
	"strings"

	"github.com/assurrussa/flint/appearance"
)

const invalidColor = "Enter a color in #RRGGBB format."

func validateMode(fields map[string]string, key string, mode *appearance.ModeTheme) {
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
		if bg.Intensity != nil && (*bg.Intensity < 0 || *bg.Intensity > 100) {
			fields[key+"background.intensity"] = "Choose an intensity from 0 to 100."
		}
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

func normalizeMode(mode *appearance.ModeTheme) *appearance.ModeTheme {
	if mode == nil {
		return nil
	}
	result := appearance.ModeTheme{
		Accent: strings.ToUpper(mode.Accent),
		Link:   strings.ToUpper(mode.Link),
	}
	if bg := mode.Background; bg != nil && bg.Fill != fillPalette {
		start, end := normalizeStops(bg.Fill, bg.Start, bg.End)
		result.Background = &appearance.Background{Fill: bg.Fill, Start: start, End: end}
		if bg.Intensity != nil {
			result.Background.Intensity = new(*bg.Intensity)
		}
	}
	if result == (appearance.ModeTheme{}) {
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
