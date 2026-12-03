package flint

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

const (
	dashboardPage    = "Flint/Dashboard"
	indexPage        = "Flint/Resources/Index"
	resourceIDPrefix = "flint.resource."
	settingsKey      = "settings"
)

// Dashboard supplies the standard landing page and its resource links.
func Dashboard() Module {
	return Module{
		ID: "flint.dashboard", RootPage: dashboardPage, Pages: []string{dashboardPage},
		Share: func(_ *web.Request, state *PanelState) error {
			if state.Destination != HomeDestination {
				return nil
			}
			links := make([]NavigationItem, 0, len(state.Navigation))
			for _, item := range state.Navigation {
				if strings.HasPrefix(item.ID, resourceIDPrefix) {
					links = append(links, item)
				}
			}
			state.Props["resources"] = links

			return nil
		},
	}
}

// CRUD installs the listed model-backed resource registrations.
func CRUD(registrations ...Registration) Module {
	return Module{ID: "flint.crud", Pages: []string{indexPage, formComponent}, resources: slices.Clone(registrations)}
}

func compileResources(module Module, bundle clientBundle) (Module, error) {
	if len(module.resources) == 0 {
		return module, nil
	}
	module = cloneModule(module)
	seen := make(map[string]bool, len(module.resources))
	for order, registration := range module.resources {
		compiled, err := compileResource(registration, bundle, seen)
		if err != nil {
			return Module{}, err
		}
		installResource(&module, compiled, order)
	}

	return module, nil
}

func compileResource(registration Registration, bundle clientBundle, seen map[string]bool) (laravelmodel.Compiled, error) {
	if registration.compile == nil {
		return nil, errors.New("invalid resource registration")
	}
	compiled, err := registration.compile()
	if err != nil {
		return nil, fmt.Errorf("compile resource: %w", err)
	}
	definition := compiled.Definition()
	if definition.Key == settingsKey {
		return nil, fmt.Errorf("resource key %q is reserved for panel settings", settingsKey)
	}
	if seen[definition.Key] {
		return nil, fmt.Errorf("duplicate resource %q", definition.Key)
	}
	if err := bundle.checkComponents(definition); err != nil {
		return nil, err
	}
	seen[definition.Key] = true

	return compiled, nil
}

func installResource(module *Module, compiled laravelmodel.Compiled, order int) {
	definition := compiled.Definition()
	id := resourceIDPrefix + definition.Key
	createID := id + ".create"
	editID := id + ".edit"
	path := "/" + definition.Key
	h := resourceHandler{resource: compiled, base: panelPath + path}
	canList := func(r *web.Request) error { return compiled.Authorize(r, resource.List) }
	module.Navigation = append(module.Navigation,
		Navigation{
			ID: id, Title: definition.Title, Titles: definition.Titles,
			Path: path, Parent: HomeDestination, Order: order, Authorize: canList,
		},
		Navigation{ID: createID, Title: "New record", Titles: map[string]string{"ru": "Создание"}, Parent: id, Hidden: true},
		Navigation{ID: editID, Title: "Edit record", Titles: map[string]string{"ru": "Редактирование"}, Parent: id, Hidden: true},
	)
	module.Routes = append(module.Routes,
		Route{Method: http.MethodGet, Path: path, Page: indexPage, Destination: id, Handler: h.index},
		Route{Method: http.MethodGet, Path: path + "/create", Page: formComponent, Destination: createID, Handler: h.createForm},
		Route{Method: http.MethodGet, Path: path + "/{id}/edit", Page: formComponent, Destination: editID, Handler: h.editForm},
		Route{Method: http.MethodPost, Path: path, Handler: h.create},
		Route{Method: http.MethodPatch, Path: path + "/{id}", Handler: h.update},
		Route{Method: http.MethodDelete, Path: path + "/{id}", Handler: h.delete},
	)
}
