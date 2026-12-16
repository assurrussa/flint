package panelregistry

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

func (reg *Registry) compileSettings(modules []panelweb.Module) error {
	if !reg.Modules[panelweb.SettingsID] {
		return nil
	}
	reg.SettingSlots = make(map[string]string)
	seen := make(map[string]bool)
	for _, module := range modules {
		for _, item := range module.Settings {
			if seen[item.ID] || !moduleID.MatchString(item.ID) || strings.TrimSpace(item.Title) == "" {
				return fmt.Errorf("module %q: invalid or duplicate setting %q", module.ID, item.ID)
			}
			if reg.SlotOwners[item.ID] != "" {
				return fmt.Errorf("module %q: setting %q collides with a shell slot ID", module.ID, item.ID)
			}
			if err := validateSetting(item, reg.basePath); err != nil {
				return fmt.Errorf("module %q: setting %q: %w", module.ID, item.ID, err)
			}
			seen[item.ID] = true
			if item.Component != "" {
				reg.SettingSlots[item.Component] = module.ID
			}
			reg.settings = append(reg.settings, item)
		}
	}
	if err := reg.configureAppearanceSettings(); err != nil {
		return err
	}
	slices.SortFunc(reg.settings, func(a, b panelweb.Setting) int {
		if order := cmp.Compare(a.Order, b.Order); order != 0 {
			return order
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return nil
}

func (reg *Registry) configureAppearanceSettings() error {
	hasAppearance := slices.ContainsFunc(reg.settings, func(item panelweb.Setting) bool {
		return item.Group == panelweb.SettingAppearance
	})
	if !hasAppearance {
		return nil
	}
	hub := reg.NavByID[panelweb.SettingsID]
	if route := reg.NavRoutes[panelweb.AppearancePath]; route.Path != "" {
		reg.setAppearanceSettingsDestination(hub, route)
		return nil
	}

	route := panelweb.Route{
		Method: http.MethodGet, Path: panelweb.AppearancePath, Page: panelweb.SettingsPage, Handler: panelweb.ProjectSettings,
		ReadOnlyView: true,
	}
	if hub.ID != "" {
		item := panelweb.Navigation{
			ID: panelweb.AppearanceID, Path: panelweb.AppearancePath, Title: "Project appearance",
			Titles: map[string]string{"ru": "Оформление проекта"},
			Parent: hub.ID, Hidden: true,
		}
		if err := reg.addNavigation([]panelweb.Navigation{item}); err != nil {
			return err
		}
		route.Destination = item.ID
	}
	reg.registerRoute(RegisteredRoute{
		Route: route,
		Name:  "flint.route.settings.appearance",
	})

	return nil
}

func validateSetting(item panelweb.Setting, basePath string) error {
	switch item.Group {
	case panelweb.SettingInterface, panelweb.SettingAppearance:
		if item.Component == "" || item.URL != "" {
			return fmt.Errorf("%s requires a component without a URL", item.Group)
		}
	case panelweb.SettingSecurity, panelweb.SettingProject:
		if item.Component != "" || !localSettingsURL(item.URL, basePath) {
			return fmt.Errorf("%s requires a local host URL without a component", item.Group)
		}
	default:
		return fmt.Errorf("unknown group %q", item.Group)
	}

	return nil
}

func localSettingsURL(value, basePath string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host == "" && strings.HasPrefix(value, "/") &&
		!strings.HasPrefix(parsed.Path, "//") && !strings.Contains(parsed.Path, "\\") &&
		strings.IndexFunc(parsed.Path, unicode.IsControl) == -1 &&
		path.Clean(parsed.Path) != panelweb.URL(basePath, panelweb.SettingsPath)
}

func (reg *Registry) setAppearanceSettingsDestination(hub panelweb.Navigation, route RegisteredRoute) {
	if hub.ID == "" || route.Destination != panelweb.AppearanceID {
		return
	}
	for i, item := range reg.Navigation {
		if item.ID != panelweb.AppearanceID {
			continue
		}
		item.Parent = hub.ID
		item.Hidden = true
		if item.Title == "Appearance" {
			item.Title = "Project appearance"
			item.Titles = map[string]string{"ru": "Оформление проекта"}
		}
		reg.NavByID[item.ID] = item
		reg.Navigation[i] = item
		break
	}
}

func (reg *Registry) visibleSettings(r *web.Request, destinations map[string]panelweb.NavigationItem) []panelweb.SettingItem {
	var items []panelweb.SettingItem
	presentation := panelweb.CurrentPresentation(r.Context())
	for _, setting := range reg.settings {
		if presentation.Setting != nil && !presentation.Setting(setting) {
			continue
		}
		href := settingLink(r, setting)
		route := reg.settingsRoute(r, href)
		if !reg.settingAllowed(r, route, destinations) || setting.Authorize != nil && setting.Authorize(r) != nil {
			continue
		}
		// Existing SDKs display local links under the security group. Preserve
		// that wire format while letting current clients place project links.
		group := setting.Group
		if group == panelweb.SettingProject {
			group = panelweb.SettingSecurity
		}
		inertia := group == panelweb.SettingSecurity && route.Page != ""
		items = append(items, panelweb.SettingItem{
			ID: setting.ID, Group: group, Title: setting.Title, Titles: setting.Titles,
			Component: setting.Component, URL: href, Inertia: inertia, SettingsPage: inertia && setting.SettingsPage,
			Project: setting.Group == panelweb.SettingProject,
		})
	}

	return items
}

// Resolve static panel destinations under this request's mount. Host paths
// and dynamic resource links still need their own setting policy.
func (reg *Registry) settingsRoute(r *web.Request, href string) RegisteredRoute {
	pathname, _, _ := strings.Cut(href, "?")
	pathname, _, _ = strings.Cut(pathname, "#")
	base := panelweb.BasePath(r.Context())
	route := reg.NavRoutes[strings.TrimPrefix(pathname, strings.TrimSuffix(base, "/"))]
	if route.Path == "" || panelweb.URL(base, route.Path) != pathname {
		return RegisteredRoute{}
	}
	return route
}

func (reg *Registry) settingAllowed(r *web.Request, route RegisteredRoute, destinations map[string]panelweb.NavigationItem) bool {
	if route.Destination != "" && reg.NavByID[route.Destination].Path == route.Path {
		_, allowed := destinations[route.Destination]
		return allowed
	}
	return DestinationAllowed(reg.NavByID[route.Destination], r, route)
}

func HasSettingID(items []panelweb.SettingItem, id string) bool {
	return slices.ContainsFunc(items, func(item panelweb.SettingItem) bool { return item.ID == id && item.Component != "" })
}

func settingLink(r *web.Request, setting panelweb.Setting) string {
	switch setting.Group {
	case panelweb.SettingAppearance:
		return panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AppearancePath)
	case panelweb.SettingInterface:
		return panelweb.URL(panelweb.BasePath(r.Context()), panelweb.InterfacePath)
	case panelweb.SettingSecurity, panelweb.SettingProject:
		return setting.URL
	}
	return ""
}
