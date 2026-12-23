// Package modelfields exposes a private, resource-scoped schema report.
package modelfields

import (
	"errors"
	"maps"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	View     = "model-fields.view"
	moduleID = "flint.model-fields"
	page     = "Flint/ModelFields"
	path     = "/developer/fields"
	flash    = "flintModelFields"
)

type service struct {
	authorize func(*web.Request, string) bool
	resources func(*web.Request) map[string]laravelmodel.Compiled
}

type destination struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

type screen struct {
	Choices []destination         `json:"choices"`
	Report  laravelmodel.FieldMap `json:"report"`
}

// Feature carries the resource metadata disclosure policy attached before panel compilation.
type Feature struct {
	Authorize func(*web.Request, string) bool
}

// New requires an explicit host policy even when no Access module is installed.
func New(allow func(*web.Request, string) bool, models func(*web.Request) map[string]laravelmodel.Compiled) panelweb.Module {
	s := service{allow, models}
	return panelweb.Module{
		ID: moduleID, Permissions: []string{View}, Pages: []string{page},
		Validate: func() error {
			if allow == nil {
				return errors.New("model field diagnostics require an explicit resource policy")
			}
			return nil
		},
		Navigation: []panelweb.Navigation{{
			ID: moduleID, Path: path, Title: "Model fields", Titles: map[string]string{"ru": "Поля моделей"},
			Parent: panelweb.HomeDestination, Order: 88, Authorize: s.anyResource,
		}},
		Routes: []panelweb.Route{
			{Method: http.MethodGet, Path: path, Destination: moduleID, Page: page, Authorize: s.anyResource, Handler: s.show},
			panelweb.Route{Method: http.MethodGet, Path: path + "/{resource}", Page: page, Authorize: s.selected, Handler: s.show}.
				WithNavigation(panelweb.Navigation{
					ID: moduleID + ".resource", Title: "Field map", Titles: map[string]string{"ru": "Карта полей"},
					Parent: moduleID, Hidden: true,
				}),
		},
	}
}

func (s service) anyResource(r *web.Request) error {
	for key := range s.resources(r) {
		if s.authorize(r, key) {
			return nil
		}
	}
	return resource.ErrForbidden
}

func (s service) selected(r *web.Request) error {
	key := r.PathValue("resource")
	if s.resources(r)[key] == nil || !s.authorize(r, key) {
		return resource.ErrForbidden
	}
	return nil
}

func (s service) show(r *web.Request) *web.Response {
	keys := s.resources(r)
	wanted := r.PathValue("resource")
	var selected laravelmodel.Compiled
	var view screen
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if !s.authorize(r, key) {
			continue
		}
		view.Choices = append(view.Choices, destination{Key: key, URL: panelweb.URL(panelweb.BasePath(r), path+"/"+key)})
		if key == wanted || wanted == "" && selected == nil {
			selected = keys[key]
		}
	}
	if selected == nil || !r.HasSession() {
		return web.Abort(http.StatusForbidden)
	}
	view.Report = laravelmodel.InspectFields(r.Context(), selected, true)
	// Keep storage details outside shared props, partial prop merges and history.
	inertia.Flash(r, flash, view)
	response := web.Handler(func(*web.Request) *web.Response { return inertia.Render(page) }).Respond(r)
	if response.Status != http.StatusOK || len(response.Body) == 0 {
		inertia.Flash(r, flash, nil)
	}
	return response.WithHeader("Cache-Control", "private, no-store")
}
