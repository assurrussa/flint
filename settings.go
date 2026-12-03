package flint

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

const (
	settingsID    = "flint.settings"
	settingsPage  = "Flint/Settings/Index"
	settingsPath  = "/settings"
	interfaceID   = "flint.settings.interface"
	interfacePath = settingsPath + "/interface"
)

// SettingGroup identifies a section of the settings navigation.
type SettingGroup string

const (
	// SettingInterface groups personal controls on the Interface page.
	SettingInterface SettingGroup = "interface"
	// SettingAppearance groups project controls on the Appearance page.
	SettingAppearance SettingGroup = "appearance"
	// SettingSecurity groups links to account security managed by the host.
	SettingSecurity SettingGroup = "security"
)

// Setting contributes a component or a local host link to Settings.
// Component is a renderer ID registered in the SDK slots map. The renderer
// receives the shell props and data from PanelState.SlotProps[ID].
// The setting ID cannot also identify a registered shell slot.
// URL is an absolute path on the host. Authorize limits visibility only. The
// host is also responsible for enforcing access to its pages and mutations.
type Setting struct {
	ID        string
	Group     SettingGroup
	Title     string
	Titles    map[string]string
	Order     int
	Component string
	URL       string
	Authorize func(*web.Request) error
}

type settingItem struct {
	ID        string            `json:"id"`
	Group     SettingGroup      `json:"group"`
	Title     string            `json:"title"`
	Titles    map[string]string `json:"titles,omitempty"`
	Component string            `json:"component,omitempty"`
	URL       string            `json:"url,omitempty"`
}

// Settings installs the settings hub. It renders only the settings contributed
// by other installed modules and available to the current user.
func Settings() Module {
	return Module{
		ID: settingsID, Pages: []string{settingsPage},
		Routes: []Route{
			{Method: http.MethodGet, Path: settingsPath, Destination: settingsID, Handler: settingsRedirect},
			{Method: http.MethodGet, Path: interfacePath, Page: settingsPage, Destination: interfaceID, Handler: interfaceSettings},
		},
		Navigation: []Navigation{
			{
				ID: settingsID, Path: settingsPath, Title: "Settings", Titles: map[string]string{"ru": "Настройки"},
				Parent: HomeDestination, Order: 1000,
			},
			{
				ID: interfaceID, Path: interfacePath, Title: "Interface", Titles: map[string]string{"ru": "Интерфейс"},
				Parent: settingsID, Hidden: true,
			},
		},
	}
}

func (reg *registry) compileSettings(modules []Module) error {
	if !reg.modules[settingsID] {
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
			if err := validateSetting(item); err != nil {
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
	hub := reg.navByID[settingsID]
	if route := reg.navRoutes[appearancePath]; route.Path != "" {
		if hub.ID != "" && route.Destination == appearanceID {
			for i, item := range reg.navigation {
				if item.ID == appearanceID {
					item.Parent = hub.ID
					item.Hidden = true
					reg.navByID[item.ID] = item
					reg.navigation[i] = item
					break
				}
			}
		}

		return nil
	}

	route := Route{Method: http.MethodGet, Path: appearancePath, Page: settingsPage, Handler: projectSettings}
	if hub.ID != "" {
		item := Navigation{
			ID: appearanceID, Path: appearancePath, Title: "Project appearance", Titles: map[string]string{"ru": "Оформление проекта"},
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

func validateSetting(item Setting) error {
	switch item.Group {
	case SettingInterface, SettingAppearance:
		if item.Component == "" || item.URL != "" {
			return fmt.Errorf("%s requires a component without a URL", item.Group)
		}
	case SettingSecurity:
		if item.Component != "" || !localSettingsURL(item.URL) {
			return fmt.Errorf("%s requires a local host URL without a component", item.Group)
		}
	default:
		return fmt.Errorf("unknown group %q", item.Group)
	}

	return nil
}

func localSettingsURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Host == "" && strings.HasPrefix(value, "/") &&
		!strings.HasPrefix(parsed.Path, "//") && !strings.Contains(parsed.Path, "\\") &&
		strings.IndexFunc(parsed.Path, unicode.IsControl) == -1 &&
		path.Clean(parsed.Path) != panelPath+settingsPath
}

func (reg *registry) visibleSettings(r *web.Request) []settingItem {
	if len(reg.settings) == 0 {
		return nil
	}
	var items []settingItem
	route := reg.navRoutes[appearancePath]
	canViewAppearance := reg.navByID[route.Destination].allowed(r, route)
	for _, setting := range reg.settings {
		if setting.Group == SettingAppearance && !canViewAppearance {
			continue
		}
		if setting.Authorize == nil || setting.Authorize(r) == nil {
			items = append(items, settingItem{
				ID: setting.ID, Group: setting.Group, Title: setting.Title, Titles: setting.Titles,
				Component: setting.Component, URL: setting.URL,
			})
		}
	}

	return items
}

func hasSettingID(items []settingItem, id string) bool {
	return slices.ContainsFunc(items, func(item settingItem) bool { return item.ID == id && item.Component != "" })
}

func hasSettingGroup(items []settingItem, group SettingGroup) bool {
	return slices.ContainsFunc(items, func(item settingItem) bool { return item.Group == group })
}

type settingsContextKey struct{}

func withSettings(r *web.Request, items []settingItem) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), settingsContextKey{}, items))
}

func requestSettings(r *web.Request) ([]settingItem, bool) {
	items, enabled := r.Context().Value(settingsContextKey{}).([]settingItem)

	return items, enabled
}

func settingsRedirect(r *web.Request) *web.Response {
	items, _ := requestSettings(r)
	switch {
	case hasSettingGroup(items, SettingInterface):
		return web.Redirect(panelPath + interfacePath)
	case hasSettingGroup(items, SettingAppearance):
		return web.Redirect(panelPath + appearancePath)
	case len(items) > 0:
		return inertia.Location(items[0].URL)
	default:
		return web.Abort(http.StatusNotFound)
	}
}

func interfaceSettings(r *web.Request) *web.Response {
	items, _ := requestSettings(r)
	if !hasSettingGroup(items, SettingInterface) {
		return web.Abort(http.StatusNotFound)
	}

	return renderSettings(items, SettingInterface)
}

func projectSettings(r *web.Request) *web.Response {
	items, enabled := requestSettings(r)
	if !enabled {
		return inertia.Render(appearancePage)
	}
	if !hasSettingGroup(items, SettingAppearance) {
		return web.Abort(http.StatusNotFound)
	}

	return renderSettings(items, SettingAppearance)
}

func renderSettings(items []settingItem, section SettingGroup) *web.Response {
	return inertia.Render(settingsPage, inertia.Props{"settingsItems": items, "settingsSection": section})
}

func profileSettingsURL(state *PanelState) string {
	if state.HasModule(settingsID) {
		if len(state.settings) != 0 {
			return panelPath + settingsPath
		}

		return ""
	}
	for _, item := range state.Navigation {
		if item.URL == panelPath+appearancePath {
			return item.URL
		}
	}

	return ""
}
