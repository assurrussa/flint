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
		ID: panelweb.SettingsID, Pages: []string{panelweb.SettingsPage},
		Routes: []panelweb.Route{
			{
				Method: http.MethodGet, ReadOnlyView: true, Path: panelweb.SettingsPath,
				Destination: panelweb.SettingsID, Handler: settingsRedirect,
			},
			{
				Method: http.MethodGet, ReadOnlyView: true, Path: panelweb.InterfacePath, Page: panelweb.SettingsPage,
				Destination: panelweb.InterfaceID, Handler: interfaceSettings,
			},
		},
		Navigation: []panelweb.Navigation{
			{
				ID: panelweb.SettingsID, Path: panelweb.SettingsPath, Title: "Settings", Titles: map[string]string{"ru": "Настройки"},
				Parent: panelweb.HomeDestination, Order: 1000,
			},
			{
				ID: panelweb.InterfaceID, Path: panelweb.InterfacePath, Title: "Interface", Titles: map[string]string{"ru": "Интерфейс"},
				Parent: panelweb.SettingsID, Hidden: true,
			},
		},
	}
}

func settingsRedirect(r *web.Request) *web.Response {
	items, _ := panelweb.RequestSettings(r)
	switch {
	case panelweb.HasSettingGroup(items, panelweb.SettingInterface):
		return web.Redirect(panelweb.URL(panelweb.BasePath(r.Context()), panelweb.InterfacePath))
	case panelweb.HasSettingGroup(items, panelweb.SettingAppearance):
		return web.Redirect(panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AppearancePath))
	case len(items) > 0:
		return inertia.Location(items[0].URL)
	default:
		return web.Abort(http.StatusNotFound)
	}
}

func interfaceSettings(r *web.Request) *web.Response {
	items, _ := panelweb.RequestSettings(r)
	if !panelweb.HasSettingGroup(items, panelweb.SettingInterface) {
		return web.Abort(http.StatusNotFound)
	}

	return panelweb.RenderSettings(items, panelweb.SettingInterface)
}
