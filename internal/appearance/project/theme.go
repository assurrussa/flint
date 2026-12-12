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
	validateBackground(fields, key+"background.", mode.Background)
}

func validateBackground(fields map[string]string, key string, bg *appearance.Background) {
	if bg != nil {
		switch bg.Fill {
		case fillPalette, fillSolid, fillGradient:
		default:
			fields[key+"fill"] = "Choose a supported background fill."
		}
		validateStops(fields, key, bg.Fill, bg.Start, bg.End)
		if bg.Intensity != nil && (*bg.Intensity < 0 || *bg.Intensity > 100) {
			fields[key+"intensity"] = "Choose an intensity from 0 to 100."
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
	result.Background = normalizeBackground(mode.Background)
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

func normalizeBackground(bg *appearance.Background) *appearance.Background {
	if bg == nil || bg.Fill == fillPalette {
		return nil
	}
	start, end := normalizeStops(bg.Fill, bg.Start, bg.End)
	result := &appearance.Background{Fill: bg.Fill, Start: start, End: end}
	if bg.Intensity != nil {
		result.Intensity = new(*bg.Intensity)
	}
	return result
}
