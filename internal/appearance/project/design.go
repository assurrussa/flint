package project

import (
	"slices"

	"github.com/assurrussa/flint/appearance"
)

func validateDesign(fields map[string]string, d *appearance.Design) {
	if d == nil {
		return
	}
	choices := []struct {
		key, value string
		options    []string
	}{
		{"font", d.Font, []string{"", "system", "humanist", "classic", "mono"}},
		{"radius", d.Radius, []string{"", "square", "soft", "round"}},
		{"density", d.Density, []string{"", "compact", "standard", "spacious"}},
		{"textSize", d.TextSize, []string{"", "small", "standard", "large"}},
		{"gradientSpeed", d.GradientSpeed, []string{"", "static", "slow", "fast"}},
	}
	for _, choice := range choices {
		if !slices.Contains(choice.options, choice.value) {
			fields["design."+choice.key] = "Choose a supported interface option."
		}
	}
	for mode, s := range map[string]*appearance.Surfaces{"light": d.Light, "dark": d.Dark} {
		if s == nil {
			continue
		}
		validateBackground(fields, "design."+mode+".sidebar.", s.Sidebar)
		validateBackground(fields, "design."+mode+".header.", s.Header)
	}
}

func normalizeDesign(d *appearance.Design) *appearance.Design {
	if d == nil {
		return nil
	}
	result := *d
	result.Light = normalizeSurfaces(d.Light)
	result.Dark = normalizeSurfaces(d.Dark)
	if result == (appearance.Design{}) {
		return nil
	}
	return &result
}

func normalizeSurfaces(s *appearance.Surfaces) *appearance.Surfaces {
	if s == nil {
		return nil
	}
	out := appearance.Surfaces{Sidebar: normalizeBackground(s.Sidebar), Header: normalizeBackground(s.Header)}
	if out == (appearance.Surfaces{}) {
		return nil
	}
	return &out
}
