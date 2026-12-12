// Package workspace integrates personal settings with panel routes and page props.
package workspace

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	store "github.com/assurrussa/flint/internal/workspace"
)

const path = "/settings/workspace"

// New installs an optional authenticated account preference store.
func New() panelweb.Module {
	return panelweb.Module{
		ID:         store.ModuleID,
		Migrations: []db.Migration{{Name: "2026_12_12_140001_create_flint_workspace", Run: store.Migrate}},
		Routes:     []panelweb.Route{{Path: path, Method: http.MethodPost, Handler: save}},
		Settings: []panelweb.Setting{{
			ID: "flint.settings.display", Group: panelweb.SettingInterface, Component: "flint.settings.display",
			Title: "Display preferences", Titles: map[string]string{"ru": "Мой интерфейс"}, Order: 30,
		}},
		Share: share,
	}
}

func share(r *web.Request, state *panelweb.PanelState) error {
	if !store.Enabled(r) {
		return nil
	}
	keys := []string{store.DisplayKey, store.NavigationKey}
	if state.Destination == panelweb.HomeDestination {
		keys = append(keys, store.DashboardKey)
	}
	// The current navigation has already passed the list policy. Hidden form
	// destinations do not own grids. Built-in directories use their full ID.
	for _, item := range state.Navigation {
		if item.ID == state.Destination && item.URL != "" && item.ID != panelweb.HomeDestination {
			keys = append(keys, store.GridPrefix+strings.TrimPrefix(item.ID, panelweb.ResourceIDPrefix))
			break
		}
	}
	entries, err := store.ReadMany(r, keys...)
	if err != nil {
		return err
	}
	state.Props["workspace"] = map[string]any{
		"url":     panelweb.MutationURL(r, panelweb.URL(panelweb.BasePath(r), path)),
		"scope":   store.Scope(r),
		"entries": entries,
	}
	return nil
}

type change struct {
	Key string `json:"key"`
	store.Entry
}

func save(r *web.Request) *web.Response {
	if !store.Enabled(r) {
		return web.Text("Workspace unavailable.").WithStatus(http.StatusForbidden)
	}
	input, invalid := panelweb.ReadJSON[change](r)
	if invalid != nil {
		return invalid
	}
	entry, valid := store.Normalize(input.Key, input.Entry)
	if !valid {
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, "invalid_workspace", "Invalid workspace settings.")
	}
	if key, grid := strings.CutPrefix(input.Key, store.GridPrefix); grid && !store.GridAllowed(r, key) {
		return web.Text("Workspace unavailable.").WithStatus(http.StatusForbidden)
	}
	current, saved, err := store.Save(r, input.Key, entry)
	if err != nil {
		return web.Fail(err)
	}
	response := web.JSON(current)
	if !saved {
		return response.WithStatus(http.StatusConflict)
	}
	return response
}
