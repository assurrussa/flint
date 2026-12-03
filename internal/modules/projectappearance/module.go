// Package projectappearance provides a built-in Flint module.
package projectappearance

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// New installs global palette settings. The supplied policy
// controls changes. All administrators with panel access can view the settings.
func New(legacy func(*web.Request) error, authorize func(context.Context, panel.Principal) error) panelweb.Module {
	service := project.NewService(appearance.ProjectStore{}, principalPolicy(authorize))
	handler := appearanceHandler{service: service, legacy: legacy}
	module := panelweb.Module{
		ID: panelweb.AppearanceID, Pages: []string{panelweb.AppearancePage},
		Migrations: []db.Migration{appearance.ProjectMigration, appearance.ThemeOverridesMigration},
		Routes: []panelweb.Route{
			{
				Method: http.MethodGet, Path: panelweb.AppearancePath, Page: panelweb.AppearancePage,
				Destination: panelweb.AppearanceID, Handler: panelweb.ProjectSettings,
			},
			{Method: http.MethodPatch, Path: panelweb.AppearancePath, Handler: handler.save},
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
			project, err := service.Read(r.Context())
			if err != nil {
				return err
			}
			view := &panelweb.StateData(state).Appearance
			view.Project = project
			view.CanEditProject = handler.webService(r).CanSave(r.Context()) == nil

			return nil
		},
	}
	panelweb.SetProjectAppearanceService(&module, service)

	return module
}

func principalPolicy(authorize func(context.Context, panel.Principal) error) func(context.Context) error {
	return func(ctx context.Context) error {
		principal, ok := panel.PrincipalFrom(ctx)
		if authorize == nil || !ok || !principal.Valid() {
			return resource.ErrForbidden
		}

		return authorize(ctx, principal)
	}
}

type appearanceHandler struct {
	service project.Service
	legacy  func(*web.Request) error
}

func (h appearanceHandler) webService(r *web.Request) project.Service {
	if h.legacy == nil {
		return h.service
	}

	return project.NewService(appearance.ProjectStore{}, func(context.Context) error { return h.legacy(r) })
}

func (h appearanceHandler) save(r *web.Request) *web.Response {
	execute, err := h.webService(r).PrepareSave(r.Context())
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

	outcome, err := execute(input)
	if err != nil {
		return panelweb.AppearanceError(r, err)
	}

	response := projectResponse{Project: outcome.Project}
	if outcome.Changed {
		response.Notification = panelweb.Notice(r, "success", "Project appearance saved.")
	}
	return web.JSON(response)
}

type projectResponse struct {
	Project      appearance.Project     `json:"project"`
	Notification *panelweb.Notification `json:"notification,omitempty"`
}
