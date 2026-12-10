package panelweb

import (
	"errors"
	"fmt"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// Registration binds a typed model declaration to a resource at startup.
type Registration struct {
	compile func(map[string]resource.Upload) (laravelmodel.Compiled, error)
}

func NewRegistration(compile func(map[string]resource.Upload) (laravelmodel.Compiled, error)) Registration {
	return Registration{compile: compile}
}

func CompileRegistration(registration Registration, profiles map[string]resource.Upload) (laravelmodel.Compiled, error) {
	if registration.compile == nil {
		return nil, errors.New("invalid resource registration")
	}
	compiled, err := registration.compile(profiles)
	if err != nil {
		return nil, fmt.Errorf("compile resource: %w", err)
	}
	return compiled, nil
}

// NewCRUDModule declares the module that serves resource pages for the panel.
func NewCRUDModule(registrations []Registration, pages ...string) Module {
	return Module{ID: "flint.crud", Pages: pages, Resources: slices.Clone(registrations), providesCRUD: true}
}

func ProvidesCRUD(module Module) bool { return module.providesCRUD }
