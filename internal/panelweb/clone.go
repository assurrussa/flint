package panelweb

import (
	"maps"
	"slices"
)

func CloneModule(module Module) Module {
	module.Requires = slices.Clone(module.Requires)
	module.Pages = slices.Clone(module.Pages)
	module.Routes = slices.Clone(module.Routes)
	for i, route := range module.Routes {
		module.Routes[i].Middleware = slices.Clone(route.Middleware)
		if item := route.navigation; item != nil {
			cloned := *item
			cloned.Titles = maps.Clone(item.Titles)
			module.Routes[i].navigation = &cloned
		}
	}
	module.Middleware = slices.Clone(module.Middleware)
	module.Navigation = slices.Clone(module.Navigation)
	for i, navigation := range module.Navigation {
		module.Navigation[i].Titles = maps.Clone(navigation.Titles)
	}
	module.Slots = slices.Clone(module.Slots)
	module.Settings = slices.Clone(module.Settings)
	for i, setting := range module.Settings {
		module.Settings[i].Titles = maps.Clone(setting.Titles)
	}
	module.Migrations = slices.Clone(module.Migrations)
	module.Resources = slices.Clone(module.Resources)
	module.ResourcePatches = slices.Clone(module.ResourcePatches)
	module.Widgets = cloneDashboardWidgets(module.Widgets)
	module.HeaderLinks = slices.Clone(module.HeaderLinks)
	for i := range module.HeaderLinks {
		module.HeaderLinks[i].Labels = maps.Clone(module.HeaderLinks[i].Labels)
	}
	module.SearchProviders = slices.Clone(module.SearchProviders)
	module.Permissions = slices.Clone(module.Permissions)

	return module
}

func cloneDashboardWidgets(widgets []DashboardWidget) []DashboardWidget {
	cloned := slices.Clone(widgets)
	for i := range cloned {
		cloned[i].Titles = maps.Clone(cloned[i].Titles)
		if empty := cloned[i].EmptyState; empty != nil {
			cloned[i].EmptyState = &WidgetEmptyState{
				Text:         empty.Text,
				Translations: maps.Clone(empty.Translations),
			}
		}
	}
	return cloned
}
