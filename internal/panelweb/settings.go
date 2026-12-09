package panelweb

import (
	"context"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func HasSettingGroup(items []SettingItem, group SettingGroup) bool {
	return slices.ContainsFunc(items, func(item SettingItem) bool { return item.Group == group })
}

type settingsContextKey struct{}

func WithSettings(r *web.Request, items []SettingItem) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), settingsContextKey{}, items))
}

func RequestSettings(r *web.Request) ([]SettingItem, bool) {
	items, enabled := r.Context().Value(settingsContextKey{}).([]SettingItem)

	return items, enabled
}

func ProjectSettings(r *web.Request) *web.Response {
	items, enabled := RequestSettings(r)
	if !enabled {
		return inertia.Render(AppearancePage)
	}
	if !HasSettingGroup(items, SettingAppearance) {
		return web.Abort(http.StatusNotFound)
	}

	return RenderSettings(items, SettingAppearance)
}

func RenderSettings(items []SettingItem, section SettingGroup) *web.Response {
	return inertia.Render(SettingsPage, inertia.Props{"settingsItems": items, "settingsSection": section})
}

func ProfileSettingsURL(r *web.Request, state *PanelState) string {
	if state.HasModule(SettingsID) {
		if len(StateData(state).Settings) != 0 {
			return URL(BasePath(r.Context()), SettingsPath)
		}

		return ""
	}
	for _, item := range state.Navigation {
		if item.URL == URL(BasePath(r.Context()), AppearancePath) {
			return item.URL
		}
	}

	return ""
}

// SettingsLandingURL is shared by the hub and navigation's self-link check.
func SettingsLandingURL(base string, items []SettingItem) string {
	switch {
	case HasSettingGroup(items, SettingInterface):
		return URL(base, InterfacePath)
	case HasSettingGroup(items, SettingAppearance):
		return URL(base, AppearancePath)
	case len(items) != 0:
		return items[0].URL
	default:
		return ""
	}
}
