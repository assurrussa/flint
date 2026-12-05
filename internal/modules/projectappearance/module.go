// Package projectappearance provides a built-in Flint module.
package projectappearance

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// New installs global palette settings. The supplied policy
// controls changes. All administrators with panel access can view the settings.
func New(legacy func(*web.Request) error, authorize func(context.Context, panel.Principal) error) panelweb.Module {
	service := project.NewService(appearance.ProjectStore{}, principalPolicy(authorize, legacy == nil))
	handler := appearanceHandler{service: service, legacy: legacy}
	module := panelweb.Module{
		ID: panelweb.AppearanceID, Pages: []string{panelweb.AppearancePage},
		Migrations: []db.Migration{appearance.ProjectMigration, appearance.ThemeOverridesMigration, appearance.BrandMigration},
		Routes: []panelweb.Route{
			{
				Method: http.MethodGet, ReadOnlyView: true, Path: panelweb.AppearancePath, Page: panelweb.AppearancePage,
				Destination: panelweb.AppearanceID, Handler: panelweb.ProjectSettings,
			},
			{Method: http.MethodPatch, Path: panelweb.AppearancePath, Handler: handler.save},
			{Method: http.MethodPost, Path: brandPath, Handler: handler.saveBrand},
		},
		Navigation: []panelweb.Navigation{{
			ID: panelweb.AppearanceID, Title: "Appearance", Titles: map[string]string{"ru": "Оформление"},
			Path: panelweb.AppearancePath, Parent: panelweb.HomeDestination, Order: 1000,
		}},
		Settings: []panelweb.Setting{{
			ID: panelweb.AppearanceID, Group: panelweb.SettingAppearance, ShowReadOnly: true, Component: "flint.settings.appearance",
			Title: "Project appearance", Titles: map[string]string{"ru": "Оформление проекта"}, Order: 10,
		}},
		ShareReadOnly: true,
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			project, err := service.Read(r.Context())
			if err != nil {
				return err
			}
			view := &panelweb.StateData(state).Appearance
			view.Project = project
			view.CanEditProject = accesscheck.AllowsMutation(r.Context()) && handler.webService(r).CanSave(r.Context()) == nil
			public, err := appearance.ReadBrand(r.Context())
			if err != nil {
				return err
			}
			if view.CanEditProject {
				public.EditURL = panelweb.URL(panelweb.BasePath(r.Context()), brandPath)
			}
			state.Props["brand"] = public
			state.ViewData["brandName"] = public.Name

			return nil
		},
	}
	panelweb.SetProjectAppearanceService(&module, service)

	return module
}

func principalPolicy(authorize func(context.Context, panel.Principal) error, portable bool) func(context.Context) error {
	return func(ctx context.Context) error {
		principal, ok := panel.PrincipalFrom(ctx)
		if !portable || !ok || !principal.Valid() {
			return resource.ErrForbidden
		}

		decision := accesscheck.From(ctx)
		if decision != nil {
			if err := decision.Check(ctx, accesscheck.AppearanceUpdate); err != nil {
				return err
			}
		}
		if authorize != nil {
			return authorize(ctx, principal)
		}
		if decision == nil {
			return resource.ErrForbidden
		}
		return nil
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

	return project.NewService(appearance.ProjectStore{}, func(ctx context.Context) error {
		if decision := accesscheck.From(ctx); decision != nil {
			if err := decision.Check(ctx, accesscheck.AppearanceUpdate); err != nil {
				return err
			}
		}
		return h.legacy(r)
	})
}

func (h appearanceHandler) save(r *web.Request) *web.Response {
	execute, err := h.webService(r).PrepareSave(r.Context())
	if err != nil {
		return appearanceRejection(r, err)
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

func appearanceRejection(r *web.Request, err error) *web.Response {
	if errors.Is(err, rbac.ErrUnavailable) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if errors.Is(err, resource.ErrForbidden) {
		return panelweb.CodedResponseError(r, http.StatusForbidden, "appearance_forbidden", "You cannot change the project appearance.")
	}
	return web.Fail(err)
}

type projectResponse struct {
	Project      appearance.Project     `json:"project"`
	Notification *panelweb.Notification `json:"notification,omitempty"`
}
