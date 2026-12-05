package appearance

import (
	"fmt"
	"html/template"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const (
	blackInk     = "#000"
	whiteInk     = "#fff"
	gradientFill = "gradient"
	solidFill    = "solid"
)

// AuthStyle applies the project theme to server-rendered forms using the
// same tokens and contrast rules as the panel's client-side theme.
func AuthStyle(project Project) template.CSS {
	var rules strings.Builder
	if fill, foreground := authFill(project.Fill, project.Start, project.End, true); fill != "" {
		appendCSS(&rules, "--flint-custom-fill", fill)
		appendCSS(&rules, "--flint-custom-foreground", foreground)
	}
	for _, entry := range []struct {
		mode  string
		theme *ModeTheme
	}{{lightMode, project.Light}, {darkMode, project.Dark}} {
		if entry.theme == nil {
			continue
		}
		theme, mode := entry.theme, entry.mode
		if hexColor.MatchString(theme.Accent) {
			rgb := colorChannels(theme.Accent)
			hue, chroma := accentTone(rgb)
			appendCSS(&rules, "--flint-custom-accent-"+mode, theme.Accent)
			appendCSS(&rules, "--flint-custom-accent-ink-"+mode, authForeground(rgb))
			appendCSS(&rules, "--flint-custom-hue-"+mode, strconv.FormatFloat(hue, 'f', 5, 64))
			appendCSS(&rules, "--flint-custom-chroma-"+mode, strconv.FormatFloat(chroma, 'f', 5, 64))
		}
		if hexColor.MatchString(theme.Link) {
			appendCSS(&rules, "--flint-custom-link-"+mode, theme.Link)
		}
		if theme.Background != nil {
			authBackgroundStyle(&rules, theme.Background, mode)
		}
	}
	return template.CSS(rules.String()) //nolint:gosec // Keys are fixed and color input is checked as six hexadecimal digits.
}

func authBackgroundStyle(rules *strings.Builder, background *Background, mode string) {
	fill, foreground := authFill(background.Fill, background.Start, background.End, false)
	if fill == "" {
		return
	}
	appendCSS(rules, "--flint-custom-canvas-"+mode, background.Start)
	appendCSS(rules, "--flint-custom-page-ink-"+mode, foreground)
	if background.Fill == gradientFill {
		appendCSS(rules, "--flint-custom-image-"+mode, fill)
	}
}

func appendCSS(rules *strings.Builder, key, value string) {
	_, _ = rules.WriteString(key + ":" + value + ";")
}

func authFill(fill, start, end string, forceWhite bool) (style, foreground string) {
	if !hexColor.MatchString(start) {
		return "", ""
	}
	left := colorChannels(start)
	if fill == solidFill {
		return "linear-gradient(" + start + "," + start + ")", authForeground(left)
	}
	if fill != gradientFill || !hexColor.MatchString(end) {
		return "", ""
	}
	right := colorChannels(end)
	gradient := "linear-gradient(135deg in srgb," + start + "," + end + ")"
	darkest := [3]float64{min(left[0], right[0]), min(left[1], right[1]), min(left[2], right[2])}
	if !forceWhite && authForeground(darkest) == blackInk {
		return gradient, blackInk
	}
	for scrim := 0; scrim < 100; scrim++ {
		scale := 1 - float64(scrim)/100
		if 1.05/(max(luminance(left, scale), luminance(right, scale))+0.05) < 4.5 {
			continue
		}
		if scrim == 0 {
			return gradient, whiteInk
		}
		shade := fmt.Sprintf("rgb(0 0 0 / %d%%)", scrim)
		return "linear-gradient(" + shade + "," + shade + ")," + gradient, whiteInk
	}
	return "", ""
}

func colorChannels(color string) [3]float64 {
	value, _ := strconv.ParseUint(color[1:], 16, 32)
	return [3]float64{float64(value>>16) / 255, float64(value>>8&255) / 255, float64(value&255) / 255}
}

func accentTone(rgb [3]float64) (hue, chroma float64) {
	red, green, blue := rgb[0], rgb[1], rgb[2]
	brightest, darkest := max(red, green, blue), min(red, green, blue)
	delta := brightest - darkest
	if delta == 0 {
		return 0, 0
	}
	var sector float64
	switch brightest {
	case red:
		sector = (green - blue) / delta
	case green:
		sector = 2 + (blue-red)/delta
	default:
		sector = 4 + (red-green)/delta
	}
	return math.Mod(sector*60+360, 360), delta / (1 - math.Abs(brightest+darkest-1))
}

func authForeground(rgb [3]float64) string {
	if (luminance(rgb, 1)+0.05)/0.05 >= 4.5 {
		return blackInk
	}
	return whiteInk
}

func luminance(rgb [3]float64, scale float64) float64 {
	for index, value := range rgb {
		value *= scale
		if value <= 0.04045 {
			rgb[index] = value / 12.92
		} else {
			rgb[index] = math.Pow((value+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
}
