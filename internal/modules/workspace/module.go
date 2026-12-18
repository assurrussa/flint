// Package workspace integrates personal settings with panel routes and page props.
package workspace

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	store "github.com/assurrussa/flint/internal/workspace"
)

const path = "/settings/workspace"

// Options controls optional personal workspace features.
type Options struct {
	// DashboardWidths lets each account override individual widget spans.
	DashboardWidths bool
	// Grids maps stable standalone grid keys to their owning navigation destinations.
	Grids map[string]string
}

// New installs an optional authenticated account preference store.
func New(options Options) panelweb.Module {
	keysByPage := make(map[string][]string)
	for key, id := range options.Grids {
		keysByPage[id] = append(keysByPage[id], store.GridPrefix+key)
	}
	module := panelweb.Module{
		ID:         store.ModuleID,
		Migrations: []db.Migration{{Name: "2026_12_12_140001_create_flint_workspace", Run: store.Migrate}},
		Routes:     []panelweb.Route{{Path: path, Method: http.MethodPost, Handler: options.save}},
		Settings: []panelweb.Setting{{
			ID: "flint.settings.display", Group: panelweb.SettingInterface, Component: "flint.settings.display",
			Title: "Display preferences", Titles: map[string]string{"ru": "Мой интерфейс"}, Order: 30,
		}},
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			return options.share(r, state, keysByPage[state.Destination])
		},
	}
	panelweb.SetRequiredTables(&module, map[string][]string{
		"workspace": {"setting_id", "payload", "revision"},
	})
	return module
}

func (o Options) share(r *web.Request, state *panelweb.PanelState, pageKeys []string) error {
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
		if item.ID != state.Destination || item.URL == "" || item.ID == panelweb.HomeDestination {
			continue
		}
		keys = append(keys, pageKeys...)
		key := strings.TrimPrefix(item.ID, panelweb.ResourceIDPrefix)
		if len(pageKeys) == 0 && store.GridDestination(r, key) == item.ID {
			keys = append(keys, store.GridPrefix+key)
		}
		break
	}
	entries, err := store.ReadMany(r, keys...)
	if err != nil {
		return err
	}
	props := map[string]any{
		"url":     panelweb.MutationURL(r, panelweb.URL(panelweb.BasePath(r), path)),
		"scope":   store.Scope(r),
		"entries": entries,
	}
	if state.Destination == panelweb.HomeDestination && o.DashboardWidths {
		props["dashboardWidths"] = true
	} else if entry, ok := entries[store.DashboardKey]; ok {
		entries[store.DashboardKey], err = store.LegacyDashboard(entry)
		if err != nil {
			return err
		}
	}
	state.Props["workspace"] = props
	return nil
}

type change struct {
	Key string `json:"key"`
	store.Entry
}

func (o Options) save(r *web.Request) *web.Response {
	if !store.Enabled(r) {
		return web.Text("Workspace unavailable.").WithStatus(http.StatusForbidden)
	}
	input, invalid := panelweb.ReadJSON[change](r)
	if invalid != nil {
		return invalid
	}
	if input.Key == store.DashboardKey {
		return o.saveDashboard(r, input.Entry)
	}
	entry, valid := store.Normalize(input.Key, input.Entry)
	if !valid {
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, "invalid_workspace", "Invalid workspace settings.")
	}
	if key, grid := strings.CutPrefix(input.Key, store.GridPrefix); grid && !store.GridAllowed(r, key) {
		return web.Text("Workspace unavailable.").WithStatus(http.StatusForbidden)
	}
	current, saved, err := store.Save(r, input.Key, entry)
	return saveResponse(current, saved, err)
}

func (o Options) saveDashboard(r *web.Request, entry store.Entry) *web.Response {
	current, saved, err := store.SaveDashboard(r, entry, o.DashboardWidths)
	switch {
	case errors.Is(err, store.ErrDashboardTooLarge):
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity,
			"workspace_too_large", "Workspace settings are too large.")
	case errors.Is(err, store.ErrInvalidDashboard):
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, "invalid_workspace", "Invalid workspace settings.")
	case err == nil && !o.DashboardWidths:
		current, err = store.LegacyDashboard(current)
	}
	return saveResponse(current, saved, err)
}

func saveResponse(current store.Entry, saved bool, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	response := web.JSON(current)
	if !saved {
		return response.WithStatus(http.StatusConflict)
	}
	return response
}
