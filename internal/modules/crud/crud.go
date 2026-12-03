// Package crud installs the panel routes for model-backed resources.
package crud

import (
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	indexPage   = "Flint/Resources/Index"
	settingsKey = "settings"
)

// New installs the listed model-backed resource registrations.
func New(registrations ...panelweb.Registration) panelweb.Module {
	module := panelweb.Module{ID: "flint.crud", Pages: []string{indexPage, formComponent}}
	panelweb.SetModuleResources(&module, slices.Clone(registrations))
	return module
}

// Compile validates resource registrations and adds their routes and navigation.
func Compile(module panelweb.Module, checkComponents func(resource.Descriptor) error) (panelweb.Module, error) {
	registrations := panelweb.ModuleResources(module)
	if len(registrations) == 0 {
		return module, nil
	}
	module = panelweb.CloneModule(module)
	seen := make(map[string]bool, len(registrations))
	for order, registration := range registrations {
		compiled, err := compileResource(registration, checkComponents, seen)
		if err != nil {
			return panelweb.Module{}, err
		}
		installResource(&module, compiled, order)
	}

	return module, nil
}

func compileResource(
	registration panelweb.Registration, checkComponents func(resource.Descriptor) error, seen map[string]bool,
) (laravelmodel.Compiled, error) {
	compiled, err := panelweb.CompileRegistration(registration)
	if err != nil {
		return nil, err
	}
	definition := compiled.Definition()
	if definition.Key == settingsKey {
		return nil, fmt.Errorf("resource key %q is reserved for panel settings", settingsKey)
	}
	if seen[definition.Key] {
		return nil, fmt.Errorf("duplicate resource %q", definition.Key)
	}
	if err := checkComponents(definition); err != nil {
		return nil, err
	}
	seen[definition.Key] = true

	return compiled, nil
}

func installResource(module *panelweb.Module, compiled laravelmodel.Compiled, order int) {
	definition := compiled.Definition()
	id := panelweb.ResourceIDPrefix + definition.Key
	createID := id + ".create"
	editID := id + ".edit"
	path := "/" + definition.Key
	h := resourceHandler{resource: compiled, base: panelweb.PanelPath + path}
	canList := func(r *web.Request) error { return compiled.Authorize(r, resource.List) }
	module.Navigation = append(module.Navigation,
		panelweb.Navigation{
			ID: id, Title: definition.Title, Titles: definition.Titles,
			Path: path, Parent: panelweb.HomeDestination, Order: order, Authorize: canList,
		},
		panelweb.Navigation{ID: createID, Title: "New record", Titles: map[string]string{"ru": "Создание"}, Parent: id, Hidden: true},
		panelweb.Navigation{
			ID: editID, Title: "Edit record", Titles: map[string]string{"ru": "Редактирование"}, Parent: id, Hidden: true,
		},
	)
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodGet, Path: path, Page: indexPage, Destination: id, Handler: h.index},
		panelweb.Route{
			Method: http.MethodGet, Path: path + "/create", Page: formComponent, Destination: createID, Handler: h.createForm,
		},
		panelweb.Route{
			Method: http.MethodGet, Path: path + "/{id}/edit", Page: formComponent, Destination: editID, Handler: h.editForm,
		},
		panelweb.Route{Method: http.MethodPost, Path: path, Handler: h.create},
		panelweb.Route{Method: http.MethodPatch, Path: path + "/{id}", Handler: h.update},
		panelweb.Route{Method: http.MethodDelete, Path: path + "/{id}", Handler: h.delete},
	)
}
