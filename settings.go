package flint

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

// SettingGroup identifies a section of the settings navigation.
type SettingGroup = panelweb.SettingGroup

const (
	SettingInterface  = panelweb.SettingInterface
	SettingAppearance = panelweb.SettingAppearance
	SettingSecurity   = panelweb.SettingSecurity
)

// Setting contributes a component or local host link to Settings.
type Setting = panelweb.Setting

const settingsItemsProp = "settingsItems"

// settingsReturn avoids a self-link when the settings hub only redirects to
// the currently selected security entry.
func settingsReturn(r *web.Request, path string) (href, label string) {
	items, _ := panelweb.RequestSettings(r)
	if len(items) == 0 || (!panelweb.HasSettingGroup(items, SettingInterface) &&
		!panelweb.HasSettingGroup(items, SettingAppearance) && items[0].URL == PanelURL(r, path)) {
		return PanelURL(r, "/"), "Back to dashboard"
	}
	return PanelURL(r, panelweb.SettingsPath), "Back to settings"
}

func (reg *registry) compileSettings(modules []Module) error {
	if !reg.modules[panelweb.SettingsID] {
		return nil
	}
	reg.settingSlots = make(map[string]string)
	seen := make(map[string]bool)
	for _, module := range modules {
		for _, item := range module.Settings {
			if seen[item.ID] || !moduleID.MatchString(item.ID) || strings.TrimSpace(item.Title) == "" {
				return fmt.Errorf("module %q: invalid or duplicate setting %q", module.ID, item.ID)
			}
			if reg.slotOwners[item.ID] != "" {
				return fmt.Errorf("module %q: setting %q collides with a shell slot ID", module.ID, item.ID)
			}
			if err := validateSetting(item, reg.basePath); err != nil {
				return fmt.Errorf("module %q: setting %q: %w", module.ID, item.ID, err)
			}
			seen[item.ID] = true
			if item.Component != "" {
				reg.settingSlots[item.Component] = module.ID
			}
			reg.settings = append(reg.settings, item)
		}
	}
	if err := reg.configureAppearanceSettings(); err != nil {
		return err
	}
	slices.SortFunc(reg.settings, func(a, b Setting) int {
		if order := cmp.Compare(a.Order, b.Order); order != 0 {
			return order
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return nil
}

func (reg *registry) configureAppearanceSettings() error {
	hasAppearance := slices.ContainsFunc(reg.settings, func(item Setting) bool { return item.Group == SettingAppearance })
	if !hasAppearance {
		return nil
	}
	hub := reg.navByID[panelweb.SettingsID]
	if route := reg.navRoutes[panelweb.AppearancePath]; route.Path != "" {
		reg.setAppearanceSettingsDestination(hub, route)
		return nil
	}

	route := Route{
		Method: http.MethodGet, Path: panelweb.AppearancePath, Page: panelweb.SettingsPage, Handler: panelweb.ProjectSettings,
		ReadOnlyView: true,
	}
	if hub.ID != "" {
		item := Navigation{
			ID: panelweb.AppearanceID, Path: panelweb.AppearancePath, Title: "Project appearance",
			Titles: map[string]string{"ru": "Оформление проекта"},
			Parent: hub.ID, Hidden: true,
		}
		if err := reg.addNavigation([]Navigation{item}); err != nil {
			return err
		}
		route.Destination = item.ID
	}
	reg.registerRoute(registeredRoute{
		Route: route,
		name:  "flint.route.settings.appearance",
	})

	return nil
}

func validateSetting(item Setting, basePath string) error {
	switch item.Group {
	case SettingInterface, SettingAppearance:
		if item.Component == "" || item.URL != "" {
			return fmt.Errorf("%s requires a component without a URL", item.Group)
		}
	case SettingSecurity:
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

func (reg *registry) setAppearanceSettingsDestination(hub Navigation, route registeredRoute) {
	if hub.ID == "" || route.Destination != panelweb.AppearanceID {
		return
	}
	for i, item := range reg.navigation {
		if item.ID != panelweb.AppearanceID {
			continue
		}
		item.Parent = hub.ID
		item.Hidden = true
		if item.Title == "Appearance" {
			item.Title = "Project appearance"
			item.Titles = map[string]string{"ru": "Оформление проекта"}
		}
		reg.navByID[item.ID] = item
		reg.navigation[i] = item
		break
	}
}

func (reg *registry) visibleSettings(r *web.Request) []panelweb.SettingItem {
	if len(reg.settings) == 0 {
		return nil
	}
	var items []panelweb.SettingItem
	route := reg.navRoutes[panelweb.AppearancePath]
	canViewAppearance := destinationAllowed(reg.navByID[route.Destination], r, route)
	presentation := panelweb.CurrentPresentation(r.Context())
	for _, setting := range reg.settings {
		if presentation.Setting != nil && !presentation.Setting(setting) {
			continue
		}
		if setting.Group == SettingAppearance && !canViewAppearance {
			continue
		}
		if setting.Authorize == nil || setting.Authorize(r) == nil {
			href := settingLink(r, setting)
			items = append(items, panelweb.SettingItem{
				ID: setting.ID, Group: setting.Group, Title: setting.Title, Titles: setting.Titles,
				Component: setting.Component, URL: href, Inertia: reg.inertiaSettingsLink(setting.Group, href),
			})
		}
	}

	return items
}

// Only an exact registered panel page uses an Inertia visit. Host URLs and
// native fallback documents remain ordinary links.
func (reg *registry) inertiaSettingsLink(group SettingGroup, href string) bool {
	if group != panelweb.SettingSecurity {
		return false
	}
	relative := strings.TrimPrefix(href, strings.TrimSuffix(reg.basePath, "/"))
	route := reg.navRoutes[relative]
	return route.Page != "" && panelweb.URL(reg.basePath, route.Path) == href
}

func hasSettingID(items []panelweb.SettingItem, id string) bool {
	return slices.ContainsFunc(items, func(item panelweb.SettingItem) bool { return item.ID == id && item.Component != "" })
}

func settingLink(r *web.Request, setting Setting) string {
	switch setting.Group {
	case panelweb.SettingAppearance:
		return PanelURL(r, panelweb.AppearancePath)
	case panelweb.SettingInterface:
		return PanelURL(r, panelweb.InterfacePath)
	case panelweb.SettingSecurity:
		return setting.URL
	}
	return setting.URL
}
