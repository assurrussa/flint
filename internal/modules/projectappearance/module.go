// Package projectappearance provides a built-in Flint module.
package projectappearance

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// New installs global palette settings. The supplied policy
// controls changes. All administrators with panel access can view the settings.
func New(authorize func(*web.Request) error) panelweb.Module {
	return panelweb.Module{
		ID: panelweb.AppearanceID, Pages: []string{panelweb.AppearancePage},
		Migrations: []db.Migration{appearance.ProjectMigration, appearance.ThemeOverridesMigration},
		Routes: []panelweb.Route{
			{
				Method: http.MethodGet, Path: panelweb.AppearancePath, Page: panelweb.AppearancePage,
				Destination: panelweb.AppearanceID, Handler: panelweb.ProjectSettings,
			},
			{Method: http.MethodPatch, Path: panelweb.AppearancePath, Handler: appearanceHandler{authorize: authorize}.save},
		},
		Navigation: []panelweb.Navigation{{
			ID: panelweb.AppearanceID, Title: "Appearance", Titles: map[string]string{"ru": "Оформление"},
			Path: panelweb.AppearancePath, Parent: panelweb.HomeDestination, Order: 1000,
		}},
		Settings: []panelweb.Setting{{
			ID: panelweb.AppearanceID, Group: panelweb.SettingAppearance, Component: "flint.settings.appearance",
			Title: "Project appearance", Titles: map[string]string{"ru": "Оформление проекта"}, Order: 10,
		}},
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			project, err := appearance.ReadProject(r)
			if err != nil {
				return err
			}
			view := &panelweb.StateData(state).Appearance
			view.Project = project
			view.CanEditProject = authorize != nil && authorize(r) == nil

			return nil
		},
	}
}

type appearanceHandler struct {
	authorize func(*web.Request) error
}

func (h appearanceHandler) save(r *web.Request) *web.Response {
	err := resource.ErrForbidden
	if h.authorize != nil {
		err = h.authorize(r)
	}
	if err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return panelweb.CodedResponseError(
				r, http.StatusForbidden, "appearance_forbidden", "You cannot change the project appearance.",
			)
		}

		return web.Fail(err)
	}

	input, invalid := panelweb.ReadJSON[appearance.Project](r)
	if invalid != nil {
		return invalid
	}

	project, changed, err := appearance.SaveProject(r, input)
	if err != nil {
		return panelweb.AppearanceError(r, err)
	}

	response := projectResponse{Project: project}
	if changed {
		response.Notification = panelweb.Notice(r, "success", "Project appearance saved.")
	}
	return web.JSON(response)
}

type projectResponse struct {
	Project      appearance.Project     `json:"project"`
	Notification *panelweb.Notification `json:"notification,omitempty"`
}
