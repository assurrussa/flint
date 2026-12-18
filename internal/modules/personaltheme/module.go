// Package personaltheme provides a built-in Flint module.
package personaltheme

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	modePath             = panelweb.AppearancePath + "/mode"
	personalThemeID      = "flint.theme"
	personalThemeSetting = "flint.settings.theme"
)

// New installs the independently persisted personal color mode.
func New() panelweb.Module {
	module := panelweb.Module{
		ID: personalThemeID, Migrations: []db.Migration{appearance.ModeMigration},
		Routes: []panelweb.Route{{Method: http.MethodPost, Path: modePath, Handler: saveMode}},
		Slots:  []panelweb.Slot{{ID: personalThemeID, Position: panelweb.SlotHeader, Order: 30}},
		Settings: []panelweb.Setting{{
			ID: personalThemeSetting, Group: panelweb.SettingInterface, ShowReadOnly: true, Component: personalThemeSetting,
			Title: "Personal color mode", Titles: map[string]string{"ru": "Цветовая тема"}, Order: 10,
		}},
		ShareReadOnly: true,
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			principal, _ := panel.PrincipalFrom(r)
			preference, err := appearance.ReadMode(r, panel.PreferenceKey(principal))
			if err != nil {
				return err
			}
			panelweb.StateData(state).Appearance.Preference = preference
			state.Props["themeUrl"] = panelweb.MutationURL(r.Context(), panelweb.URL(panelweb.BasePath(r.Context()), modePath))

			return nil
		},
	}
	panelweb.SetRequiredTables(&module, map[string][]string{
		"user_appearance": {"user_key", "mode", "revision"},
	})
	return module
}

type modeUpdate struct {
	Mode string `json:"mode"`
}

func saveMode(r *web.Request) *web.Response {
	principal, ok := panel.PrincipalFrom(r)
	if !ok {
		return panelweb.CodedResponseError(r, http.StatusUnauthorized, "appearance_signin", "Sign in to save your appearance.")
	}

	input, invalid := panelweb.ReadJSON[modeUpdate](r)
	if invalid != nil {
		return invalid
	}

	saved, _, err := appearance.SaveMode(r, panel.PreferenceKey(principal), input.Mode)
	if err != nil {
		return panelweb.AppearanceError(r, err)
	}

	return web.JSON(saved)
}
