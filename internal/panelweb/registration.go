package panelweb

import (
	"errors"
	"fmt"

	"github.com/assurrussa/flint/internal/laravelmodel"
)

// Registration binds a typed model declaration to a resource at startup.
type Registration struct {
	compile func() (laravelmodel.Compiled, error)
}

func NewRegistration(compile func() (laravelmodel.Compiled, error)) Registration {
	return Registration{compile: compile}
}

func CompileRegistration(registration Registration) (laravelmodel.Compiled, error) {
	if registration.compile == nil {
		return nil, errors.New("invalid resource registration")
	}
	compiled, err := registration.compile()
	if err != nil {
		return nil, fmt.Errorf("compile resource: %w", err)
	}
	return compiled, nil
}

func ModuleResources(module Module) []Registration { return module.resources }

func SetModuleResources(module *Module, resources []Registration) { module.resources = resources }
