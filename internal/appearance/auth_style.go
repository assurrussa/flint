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
	if fill, foreground := authFill(project.Fill, project.Start, project.End); fill != "" {
		appendCSS(&rules, "--flint-custom-fill", fill)
		appendCSS(&rules, "--flint-custom-foreground", foreground)
		if project.Fill == gradientFill && project.Design != nil {
			switch project.Design.GradientSpeed {
			case "slow":
				appendCSS(&rules, "--flint-gradient-duration", "6s")
			case "fast":
				appendCSS(&rules, "--flint-gradient-duration", "2.5s")
			}
		}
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
	if !hexColor.MatchString(background.Start) {
		return
	}
	if intensity := background.Intensity; intensity != nil && (*intensity < 0 || *intensity > 100) {
		return
	}
	tint := [3]int{255, 255, 255}
	if mode == darkMode {
		tint = [3]int{20, 24, 32}
	}
	var ink string
	var bound [3]float64
	switch background.Fill {
	case gradientFill:
		if !hexColor.MatchString(background.End) {
			return
		}
		var image string
		image, ink, bound = authPageGradient(background, mode, tint)
		appendCSS(rules, "--flint-custom-image-"+mode, image)
	case solidFill:
		canvas := background.Start
		if background.Intensity != nil {
			canvas = mixPageColor(canvas, tint, *background.Intensity)
		}
		appendCSS(rules, "--flint-custom-canvas-"+mode, canvas)
		bound = colorChannels(canvas)
		ink = authForeground(bound)
	}
	if ink != "" {
		appendCSS(rules, "--flint-custom-page-ink-"+mode, ink)
		if link != "" {
			appendCSS(rules, "--flint-custom-page-link-"+mode, readableLink(link, bound, ink == whiteInk))
		}
	}
}

func mixPageColor(hex string, tint [3]int, intensity int) string {
	if intensity == 100 {
		return hex
	}
	for i, channel := range colorChannels(hex) {
		original := int(math.Round(channel * 255))
		tint[i] = int(math.Round(float64(original*intensity+tint[i]*(100-intensity)) / 100))
	}
	return fmt.Sprintf("#%02X%02X%02X", tint[0], tint[1], tint[2])
}

// Mirror applyBackground in ui/src/shared/appearance.ts so the guest document
// and the panel preview use the same tint and the same surface text colors.
func authPageGradient(background *Background, mode string, tint [3]int) (image, ink string, bound [3]float64) {
	start, end := background.Start, background.End
	image = "linear-gradient(135deg in srgb," + start + "," + end + ")"
	var intensity int
	if background.Intensity != nil {
		intensity = *background.Intensity
	} else {
		intensity = autoGradientIntensity(colorChannels(start), colorChannels(end), mode)
	}
	if intensity < 100 {
		shade := fmt.Sprintf("rgb(%d %d %d / %d%%)", tint[0], tint[1], tint[2], 100-intensity)
		image = "linear-gradient(" + shade + "," + shade + ")," + image
	}
	left := colorChannels(mixPageColor(start, tint, intensity))
	right := colorChannels(mixPageColor(end, tint, intensity))
	// Within the automatic range the theme's muted text and links are
	// already readable. Stronger blends require their own foreground.
	if autoGradientIntensity(left, right, mode) == 100 {
		return image, "", bound
	}
	bound = [3]float64{min(left[0], right[0]), min(left[1], right[1]), min(left[2], right[2])}
	if authForeground(bound) == blackInk {
		return image, blackInk, bound
	}
	// The brightest mixed stop is a conservative limit for white links,
	// even when the contrast layer further darkens the background.
	bound = left
	if luminance(right, 1) > luminance(left, 1) {
		bound = right
	}
	return gradientWithWhiteText(image, left, right), whiteInk, bound
}

func autoGradientIntensity(left, right [3]float64, mode string) int {
	low := min(left[0], left[1], left[2], right[0], right[1], right[2])
	distance, limit := 255-int(math.Round(low*255)), 24
	if mode == darkMode {
		high := max(left[0], left[1], left[2], right[0], right[1], right[2])
		distance, limit = int(math.Round(high*255))-32, 36
	}
	if distance <= limit {
		return 100
	}
	return 100 * limit / distance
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

func authFill(fill, start, end string) (style, foreground string) {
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
	return gradientWithWhiteText(gradient, left, right), whiteInk
}

func gradientWithWhiteText(gradient string, left, right [3]float64) string {
	for scrim := range 100 {
		scale := 1 - float64(scrim)/100
		if 1.05/(max(luminance(left, scale), luminance(right, scale))+0.05) < 4.5 {
			continue
		}
		if scrim == 0 {
			return gradient
		}
		shade := fmt.Sprintf("rgb(0 0 0 / %d%%)", scrim)
		return "linear-gradient(" + shade + "," + shade + ")," + gradient
	}
	return ""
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
