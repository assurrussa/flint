package dashboard

import (
	"maps"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panelweb"
)

// ItemOption customizes the presentation of a shortcut.
type ItemOption func(*flint.WidgetItem)

// Tooltip sets plain text help for a shortcut.
func Tooltip(text string) ItemOption {
	return func(item *flint.WidgetItem) { item.Tooltip = text }
}

// Labels supplies translations of a shortcut's label.
func Labels(labels map[string]string) ItemOption {
	copied := maps.Clone(labels)
	return func(item *flint.WidgetItem) { item.Labels = maps.Clone(copied) }
}

// Link selects an authorized navigation ID. Flint resolves the URL on each request.
func Link(destination, label string, options ...ItemOption) flint.WidgetItem {
	item := flint.WidgetItem{Destination: destination, Label: label}
	for _, option := range options {
		if option != nil {
			option(&item)
		}
	}
	return item
}

// Filtered opens a resource list with the supplied filters when the viewer
// has access. The target is resolved on each dashboard request.
func Filtered(link flint.ResourceListLink, label string, options ...ItemOption) flint.WidgetItem {
	item := Link("", label, options...)
	item.Link = link
	return item
}

// Create opens the resource's create form when the viewer can create records.
func Create(key, label string, options ...ItemOption) flint.WidgetItem {
	item := Link(flint.ResourceDestination(key), label, options...)
	item.Create = true
	return item
}

// Span overrides the default width in a twelve-column grid.
func (s ActionsSpec) Span(n int) ActionsSpec {
	s.widget.Span = n
	return s
}

// Tooltip sets plain text help for this widget's heading.
func (s ActionsSpec) Tooltip(text string) ActionsSpec {
	s.widget.Tooltip = text
	return s
}

// Titles supplies translations of the default title.
func (s ActionsSpec) Titles(titles map[string]string) ActionsSpec {
	s.widget.Titles = maps.Clone(titles)
	return s
}

// ForResource requires the resource to be visible before showing the whole group.
func (s ActionsSpec) ForResource(key string) ActionsSpec {
	s.forResource(key)
	return s
}

// Permission restricts the group using a registered RBAC grant on the request RCU decision.
func (s ActionsSpec) Permission(key string) ActionsSpec {
	s.permission(key)
	return s
}

// Feature hides the group when the named go.laravel.com/feature flag is inactive.
func (s ActionsSpec) Feature(name string) ActionsSpec {
	s.feature(name)
	return s
}

// Authorize restricts the group before its items are evaluated.
func (s ActionsSpec) Authorize(check func(*web.Request) error) ActionsSpec {
	s.authorize(check)
	return s
}

// Items declares the available shortcuts. Flint omits unavailable destinations
// and checks create permissions independently for each viewer.
func (s ActionsSpec) Items(items ...flint.WidgetItem) flint.DashboardWidget {
	if len(items) == 0 {
		return s.build(nil)
	}
	for _, item := range items {
		if !validAction(item) {
			return s.build(nil)
		}
	}
	saved := cloneItems(items)
	widget := s.build(func(*web.Request) (flint.WidgetData, error) {
		return flint.WidgetData{Items: cloneItems(saved)}, nil
	})
	return panelweb.WithWidgetLinks(widget, saved)
}

func validAction(item flint.WidgetItem) bool {
	if strings.TrimSpace(item.Label) == "" {
		return false
	}
	if !item.Link.IsZero() {
		return !item.Create && item.Destination == "" && identifier.Resource.MatchString(item.Link.ResourceKey())
	}
	if !identifier.Module.MatchString(item.Destination) {
		return false
	}
	if !item.Create {
		return true
	}
	key, ok := strings.CutPrefix(item.Destination, flint.ResourceDestination(""))
	return ok && identifier.Resource.MatchString(key)
}

func cloneItems(items []flint.WidgetItem) []flint.WidgetItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Labels = maps.Clone(items[i].Labels)
		items[i].Details = maps.Clone(items[i].Details)
	}
	return items
}
