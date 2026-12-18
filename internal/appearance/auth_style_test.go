package appearance_test

import (
	"strings"
	"testing"

	api "github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/appearance"
)

func TestGuestGradientMotion(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ fill, speed, duration string }{
		{"gradient", "slow", "6s"},
		{"gradient", "fast", "2.5s"},
		{"solid", "fast", ""},
		{"gradient", "static", ""},
		{"gradient", "1ms", ""},
	} {
		css := string(appearance.AuthStyle(appearance.Project{
			Fill: tc.fill, Start: "#BE123C", End: "#E11D48", Design: &api.Design{GradientSpeed: tc.speed},
		}))
		const key = "--flint-gradient-duration:"
		if strings.Contains(css, key+tc.duration) != (tc.duration != "") {
			t.Errorf("unexpected gradient duration for %s / %s: %s", tc.fill, tc.speed, css)
		}
	}
}

func TestGuestStyleUsesValidatedProjectColors(t *testing.T) {
	css := string(appearance.AuthStyle(appearance.Project{
		Fill: "gradient", Start: "#FAFAFA", End: "#FF0000",
		Light: &appearance.ModeTheme{
			Accent: "#141A2E", Link: "red; display:none",
			Background: &appearance.Background{Fill: "solid", Start: "#FEFEFE"},
		},
		Dark: &appearance.ModeTheme{
			Accent: "#FFFF00", Link: "#9AFFEA", Background: &appearance.Background{Fill: "gradient", Start: "#000019", End: "#242424"},
		},
	}))
	for _, rule := range []string{
		"--flint-custom-fill:linear-gradient(rgb(0 0 0 /",
		"--flint-custom-foreground:#fff",
		"--flint-custom-accent-light:#141A2E",
		"--flint-custom-canvas-light:#FEFEFE",
		"--flint-custom-page-ink-light:#000",
		"--flint-custom-link-dark:#9AFFEA",
		"--flint-custom-hue-dark:60.00000",
		"--flint-custom-chroma-dark:1.00000",
		"--flint-custom-image-dark:linear-gradient",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("guest styles are missing %s", rule)
		}
	}
	if strings.Contains(css, "display:none") {
		t.Fatal("invalid theme input reached the guest stylesheet")
	}
}

func TestGuestPageGradientsFollowPanelTint(t *testing.T) {
	mixed := &appearance.Background{Fill: "gradient", Start: "#FF0000", End: "#0000FF"}
	css := string(appearance.AuthStyle(appearance.Project{
		Light: &appearance.ModeTheme{Background: mixed},
		Dark:  &appearance.ModeTheme{Background: mixed},
	}))
	for _, token := range []string{
		"--flint-custom-image-light:linear-gradient(rgb(255 255 255 / 91%)",
		"--flint-custom-image-dark:linear-gradient(rgb(20 24 32 / 84%)",
	} {
		if !strings.Contains(css, token) {
			t.Errorf("missing %q in %s", token, css)
		}
	}
	if strings.Count(css, "linear-gradient(135deg in srgb,#FF0000,#0000FF)") != 2 || strings.Contains(css, "custom-page-ink") {
		t.Errorf("expected both original gradients with theme text colors, got %s", css)
	}
	css = string(appearance.AuthStyle(appearance.Project{
		Light: &appearance.ModeTheme{Background: &appearance.Background{Fill: "gradient", Start: "#FAFAFA", End: "#E7E8ED"}},
		Dark:  &appearance.ModeTheme{Background: &appearance.Background{Fill: "gradient", Start: "#112233", End: "invalid"}},
	}))
	if css != "--flint-custom-image-light:linear-gradient(135deg in srgb,#FAFAFA,#E7E8ED);" {
		t.Errorf("unexpected tint or invalid gradient in %s", css)
	}
}

func TestGuestStyleUsesReadableLinksAndGradientShade(t *testing.T) {
	css := string(appearance.AuthStyle(appearance.Project{
		Fill: "gradient", Start: "#0B00BC", End: "#111E4F",
		Dark: &appearance.ModeTheme{Accent: "#FF7A05"},
	}))
	for _, token := range []string{
		"--flint-custom-link-light:#0B00BC",
		"--flint-custom-accent-ink-dark:#000",
		"--flint-custom-accent-shade-dark:#fff",
		"--flint-custom-link-dark:#",
	} {
		if !strings.Contains(css, token) {
			t.Errorf("guest styles are missing %s", token)
		}
	}
	if strings.Contains(css, "--flint-custom-link-dark:#0B00BC") {
		t.Fatal("original dark blue is unreadable in dark mode")
	}
}

func TestGuestSolidIntensityUsesMixedColorForTextAndLinks(t *testing.T) {
	project := appearance.Project{
		Light: &appearance.ModeTheme{Link: "#123456", Background: &appearance.Background{
			Fill: "solid", Start: "#000000", Intensity: new(12),
		}},
		Dark: &appearance.ModeTheme{Link: "#FFFFFF", Background: &appearance.Background{
			Fill: "solid", Start: "#FFFFFF", Intensity: new(12),
		}},
	}
	css := string(appearance.AuthStyle(project))
	for _, token := range []string{
		"--flint-custom-canvas-light:#E0E0E0;", "--flint-custom-page-ink-light:#000;", "--flint-custom-page-link-light:#123456;",
		"--flint-custom-canvas-dark:#30343B;", "--flint-custom-page-ink-dark:#fff;", "--flint-custom-page-link-dark:#FFFFFF;",
	} {
		if !strings.Contains(css, token) {
			t.Errorf("missing %q in %s", token, css)
		}
	}
	project.Light.Background.Intensity = new(50)
	project.Dark.Background.Intensity = new(0)
	css = string(appearance.AuthStyle(project))
	if !strings.Contains(css, "canvas-light:#808080;") || !strings.Contains(css, "canvas-dark:#141820;") {
		t.Errorf("expected rounded half intensity and the graphite base, got %s", css)
	}
}

func TestGuestGradientIntensityKeepsLayersSeparateFromPrimaryFill(t *testing.T) {
	project := appearance.Project{
		Fill: "solid", Start: "#123456",
		Light: &appearance.ModeTheme{Background: &appearance.Background{
			Fill: "gradient", Start: "#000000", End: "#FFFFFF", Intensity: new(75),
		}},
		Dark: &appearance.ModeTheme{Background: &appearance.Background{
			Fill: "gradient", Start: "#FFFFFF", End: "#EEEEEE", Intensity: new(100),
		}},
	}
	css := string(appearance.AuthStyle(project))
	for _, token := range []string{
		"--flint-custom-fill:linear-gradient(#123456,#123456);",
		"--flint-custom-image-light:linear-gradient(rgb(0 0 0 / 54%),rgb(0 0 0 / 54%))," +
			"linear-gradient(rgb(255 255 255 / 25%),rgb(255 255 255 / 25%)),linear-gradient(135deg in srgb,#000000,#FFFFFF);",
		"--flint-custom-page-ink-light:#fff;", "--flint-custom-page-link-light:#fff;",
		"--flint-custom-image-dark:linear-gradient(135deg in srgb,#FFFFFF,#EEEEEE);",
		"--flint-custom-page-ink-dark:#000;", "--flint-custom-page-link-dark:#123456;",
	} {
		if !strings.Contains(css, token) {
			t.Errorf("missing %q in %s", token, css)
		}
	}
	project.Light.Background.Intensity = new(0)
	project.Dark.Background.Intensity = new(12)
	css = string(appearance.AuthStyle(project))
	if !strings.Contains(css, "255 255 255 / 100%") || !strings.Contains(css, "20 24 32 / 88%") ||
		strings.Contains(css, "custom-page-") {
		t.Errorf("the neutral and soft gradients should inherit the theme's text and links, got %s", css)
	}
}

func TestGuestBackgroundIgnoresInvalidIntensity(t *testing.T) {
	css := appearance.AuthStyle(appearance.Project{
		Light: &appearance.ModeTheme{Background: &appearance.Background{Fill: "solid", Start: "#FFFFFF", Intensity: new(-1)}},
		Dark: &appearance.ModeTheme{Background: &appearance.Background{
			Fill: "gradient", Start: "#121212", End: "#161616", Intensity: new(101),
		}},
	})
	if css != "" {
		t.Errorf("out-of-range intensity reached the guest document: %s", css)
	}
}
