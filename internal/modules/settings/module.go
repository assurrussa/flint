// Package settings installs Flint's settings hub.
package settings

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// Settings installs the settings hub. It renders only the settings contributed
// by other installed modules and available to the current user.
func New() panelweb.Module {
	return panelweb.Module{
		ID: panelweb.SettingsID,
		Routes: []panelweb.Route{
			(panelweb.Route{
				Method: http.MethodGet, ReadOnlyView: true, Path: panelweb.SettingsPath, Handler: settingsRedirect,
			}).WithNavigation(panelweb.Navigation{
				ID: panelweb.SettingsID, Title: "Settings", Titles: map[string]string{"ru": "Настройки"}, Order: 1000,
			}),
			(panelweb.Route{
				Method: http.MethodGet, ReadOnlyView: true, Path: panelweb.InterfacePath, Page: panelweb.SettingsPage,
				Handler: interfaceSettings,
			}).WithNavigation(panelweb.Navigation{
				ID: panelweb.InterfaceID, Title: "Interface", Titles: map[string]string{"ru": "Интерфейс"},
				Parent: panelweb.SettingsID, Hidden: true,
			}),
		},
	}
}

func settingsRedirect(r *web.Request) *web.Response {
	items, _ := panelweb.RequestSettings(r)
	base := panelweb.BasePath(r.Context())
	href := panelweb.SettingsLandingURL(base, items)
	if href == "" {
		return web.Abort(http.StatusNotFound)
	}
	if panelweb.HasSettingGroup(items, panelweb.SettingInterface) ||
		panelweb.HasSettingGroup(items, panelweb.SettingAppearance) {
		return web.Redirect(href)
	}
	return inertia.Location(href)
}

func interfaceSettings(r *web.Request) *web.Response {
	items, _ := panelweb.RequestSettings(r)
	if !panelweb.HasSettingGroup(items, panelweb.SettingInterface) {
		return web.Abort(http.StatusNotFound)
	}

	return panelweb.RenderSettings(items, panelweb.SettingInterface)
}
