// Package crud installs the panel routes for model-backed resources.
package crud

import (
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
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

// CompileWithResources validates the registrations and returns the installed routes and their stores.
func CompileWithResources(
	module panelweb.Module, checkComponents func(resource.Descriptor) error,
) (panelweb.Module, map[string]laravelmodel.Compiled, error) {
	registrations := panelweb.ModuleResources(module)
	if len(registrations) == 0 {
		return module, nil, nil
	}
	module = panelweb.CloneModule(module)
	resources := make(map[string]laravelmodel.Compiled, len(registrations))
	ordered := make([]laravelmodel.Compiled, 0, len(registrations))
	for _, registration := range registrations {
		compiled, err := panelweb.CompileRegistration(registration)
		if err != nil {
			return panelweb.Module{}, nil, err
		}
		definition := compiled.Definition()
		if err := checkResource(definition, checkComponents, resources); err != nil {
			return panelweb.Module{}, nil, err
		}
		resources[definition.Key] = compiled
		ordered = append(ordered, compiled)
	}
	for order, compiled := range ordered {
		definition := compiled.Definition()
		related, err := compiled.RelatedLists(resources)
		if err != nil {
			return panelweb.Module{}, nil, fmt.Errorf("resource %s: %w", definition.Key, err)
		}
		installResource(&module, compiled, definition, order, related)
		for _, list := range related {
			installRelatedList(&module, definition.Key, list)
		}
	}

	return module, resources, nil
}

func checkResource(
	definition resource.Descriptor, checkComponents func(resource.Descriptor) error, resources map[string]laravelmodel.Compiled,
) error {
	if definition.Key == settingsKey {
		return fmt.Errorf("resource key %q is reserved for panel settings", settingsKey)
	}
	if _, duplicate := resources[definition.Key]; duplicate {
		return fmt.Errorf("duplicate resource %q", definition.Key)
	}

	return checkComponents(definition)
}

func installResource(
	module *panelweb.Module, compiled laravelmodel.Compiled, definition resource.Descriptor,
	order int, related []laravelmodel.RelatedList,
) {
	id := panelweb.ResourceIDPrefix + definition.Key
	createID := id + ".create"
	editID := id + ".edit"
	path := "/" + definition.Key
	h := resourceHandler{resource: compiled, base: path, related: related}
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
		panelweb.Route{Method: http.MethodGet, ReadOnlyView: true, Path: path, Page: indexPage, Destination: id, Handler: h.index},
		panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/create", Page: formComponent,
			Destination: createID, Handler: h.createForm,
		},
		panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}/edit", Page: formComponent,
			Destination: editID, Handler: h.editForm,
		},
		panelweb.Route{Method: http.MethodPost, Path: path, Handler: h.create},
		panelweb.Route{Method: http.MethodPatch, Path: path + "/{id}", Handler: h.update},
		panelweb.Route{Method: http.MethodDelete, Path: path + "/{id}", Handler: h.delete},
	)
	if definition.BulkRestore && compiled.Pagination().Style != datagrid.LoadMore {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPost, Path: path + "/bulk-restore", Handler: h.restoreMany,
		})
	}
	if len(compiled.BulkUpdates()) != 0 {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPost, Path: path + "/bulk-update/{action}", Handler: h.updateMany,
		})
	}
	if definition.SoftDelete {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodPatch, Path: path + "/{id}/restore", Handler: h.restore})
	}
}

func installRelatedList(module *panelweb.Module, parent string, list laravelmodel.RelatedList) {
	parentID := panelweb.ResourceIDPrefix + parent
	id := parentID + ".related." + list.Name
	path := "/" + parent + "/{id}/related/" + list.Name
	definition := list.Child.Definition()
	module.Navigation = append(module.Navigation, panelweb.Navigation{
		ID: id, Title: definition.Title, Titles: definition.Titles, Parent: parentID, Hidden: true,
	})
	module.Routes = append(module.Routes, panelweb.Route{
		Method: http.MethodGet, ReadOnlyView: true, Path: path, Page: indexPage, Destination: id,
		Handler: func(r *web.Request) *web.Response {
			recordID := r.PathValue("id")
			h := resourceHandler{resource: list.Child, base: relatedPath(parent, recordID, list.Name)}
			return h.renderIndex(r, func(query resource.Query) (resource.Page, error) {
				return list.Read(r, recordID, query)
			}, func() error { return list.Authorize(r, recordID) }, false)
		},
	})
}
