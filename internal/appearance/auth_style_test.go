package appearance_test

import (
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/appearance"
)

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
