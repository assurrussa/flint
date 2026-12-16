package panelweb

import (
	"fmt"

	"github.com/assurrussa/flint/internal/laravelmodel"
)

// WithWidgetLinks retains static list targets for validation without calling a widget loader.
func WithWidgetLinks(widget DashboardWidget, items []WidgetItem) DashboardWidget {
	for _, item := range items {
		if !item.Link.IsZero() {
			widget.staticLinks = append(widget.staticLinks, item.Link)
		}
	}
	return widget
}

func ValidateWidgetLinks(widgets []DashboardWidget, resources map[string]laravelmodel.Compiled) error {
	for _, widget := range widgets {
		for _, link := range widget.staticLinks {
			if err := ValidateResourceLink(link, resources[link.ResourceKey()]); err != nil {
				return fmt.Errorf("flint: dashboard widget %q resource %q: %w", widget.Key, link.ResourceKey(), err)
			}
		}
	}
	return nil
}
