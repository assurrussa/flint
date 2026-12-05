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
	var firstStop string
	if fill, foreground := authFill(project.Fill, project.Start, project.End, true); fill != "" {
		appendCSS(&rules, "--flint-custom-fill", fill)
		appendCSS(&rules, "--flint-custom-foreground", foreground)
		firstStop = project.Start
	}
	for _, entry := range []struct {
		mode  string
		theme *ModeTheme
	}{{lightMode, project.Light}, {darkMode, project.Dark}} {
		if entry.theme == nil {
			entry.theme = &ModeTheme{}
		}
		authModeStyle(&rules, entry.theme, entry.mode, firstStop)
	}
	return template.CSS(rules.String()) //nolint:gosec // Keys are fixed and color input is checked as six hexadecimal digits.
}

func authModeStyle(rules *strings.Builder, theme *ModeTheme, mode, firstStop string) {
	if hexColor.MatchString(theme.Accent) {
		rgb := colorChannels(theme.Accent)
		hue, chroma := accentTone(rgb)
		ink := authForeground(rgb)
		shade := blackInk
		if ink == blackInk {
			shade = whiteInk
		}
		appendCSS(rules, "--flint-custom-accent-"+mode, theme.Accent)
		appendCSS(rules, "--flint-custom-accent-ink-"+mode, ink)
		appendCSS(rules, "--flint-custom-accent-shade-"+mode, shade)
		appendCSS(rules, "--flint-custom-hue-"+mode, strconv.FormatFloat(hue, 'f', 5, 64))
		appendCSS(rules, "--flint-custom-chroma-"+mode, strconv.FormatFloat(chroma, 'f', 5, 64))
	}
	link := firstStop
	if hexColor.MatchString(theme.Link) {
		link = theme.Link
	}
	if link != "" {
		background := "#E4E4E4"
		if mode == darkMode {
			// The bound includes the brightest themed dark hover background.
			background = "#4E4E4E"
		}
		appendCSS(rules, "--flint-custom-link-"+mode, readableLink(link, colorChannels(background), mode == darkMode))
	}
	if theme.Background != nil {
		authBackgroundStyle(rules, theme.Background, mode, link)
	}
}

func authBackgroundStyle(rules *strings.Builder, background *Background, mode, link string) {
	fill, foreground := authFill(background.Fill, background.Start, background.End, false)
	if fill == "" {
		return
	}
	appendCSS(rules, "--flint-custom-canvas-"+mode, background.Start)
	appendCSS(rules, "--flint-custom-page-ink-"+mode, foreground)
	bound := colorChannels(background.Start)
	if background.Fill == gradientFill {
		appendCSS(rules, "--flint-custom-image-"+mode, fill)
		end := colorChannels(background.End)
		if foreground == blackInk {
			bound = [3]float64{min(bound[0], end[0]), min(bound[1], end[1]), min(bound[2], end[2])}
		} else if luminance(end, 1) > luminance(bound, 1) {
			bound = end
		}
	}
	if link != "" {
		appendCSS(rules, "--flint-custom-page-link-"+mode, readableLink(link, bound, foreground == whiteInk))
	}
}

func readableLink(hex string, background [3]float64, lighten bool) string {
	rgb, back := colorChannels(hex), luminance(background, 1)
	toward, fallback := 0.0, blackInk
	if lighten {
		toward, fallback = 1, whiteInk
	}
	for percent := 0; percent <= 100; percent++ {
		mix := float64(percent) / 100
		var rounded [3]float64
		var values [3]int
		for i, channel := range rgb {
			values[i] = int(math.Round((channel + (toward-channel)*mix) * 255))
			rounded[i] = float64(values[i]) / 255
		}
		front := luminance(rounded, 1)
		if (lighten && front < back) || (!lighten && front > back) {
			continue
		}
		if (max(front, back)+0.05)/(min(front, back)+0.05) < 4.5 {
			continue
		}
		if percent == 0 {
			return hex
		}
		return fmt.Sprintf("#%02X%02X%02X", values[0], values[1], values[2])
	}
	return fallback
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
