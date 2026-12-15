package panelweb

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// ResourcePatch extends an existing model-backed resource registration before compilation.
type ResourcePatch struct {
	key       string
	optional  bool
	modelType reflect.Type
	apply     func(target any) error
}

// NewResourcePatch creates a typed resource patch targeting the resource with key.
func NewResourcePatch(key string, modelType reflect.Type, apply func(target any) error) ResourcePatch {
	return ResourcePatch{key: key, modelType: modelType, apply: apply}
}

// Optional marks the patch as ignored when the target resource is not installed.
// A model type mismatch against an installed resource still fails at startup.
func (p ResourcePatch) Optional() ResourcePatch {
	p.optional = true
	return p
}

// PatchKey returns the resource key targeted by p.
func PatchKey(p ResourcePatch) string { return p.key }

// PatchOptional reports whether p is ignored when its target resource is absent.
func PatchOptional(p ResourcePatch) bool { return p.optional }

// PatchModelType returns the expected Go model type for p.
func PatchModelType(p ResourcePatch) reflect.Type { return p.modelType }

// PatchApply invokes the patch callback against a typed resource draft.
func PatchApply(p ResourcePatch, target any) error {
	if p.apply == nil {
		return fmt.Errorf("resource %q: invalid resource patch", p.key)
	}
	return p.apply(target)
}

// Registration binds a typed model declaration to a resource at startup.
type Registration struct {
	key       string
	modelType reflect.Type
	compile   func(map[string]resource.Upload, []ResourcePatch) (laravelmodel.Compiled, error)
}

// NewRegistration builds a two-phase resource registration supporting typed patches.
func NewRegistration(
	key string,
	modelType reflect.Type,
	compile func(map[string]resource.Upload, []ResourcePatch) (laravelmodel.Compiled, error),
) Registration {
	return Registration{key: key, modelType: modelType, compile: compile}
}

// RegistrationKey returns the declared resource key.
func RegistrationKey(r Registration) string { return r.key }

// RegistrationModelType returns the Go model type of r.
func RegistrationModelType(r Registration) reflect.Type { return r.modelType }

// CompileRegistration validates patches and compiles registration into a model resource.
func CompileRegistration(
	registration Registration, profiles map[string]resource.Upload, patches []ResourcePatch,
) (laravelmodel.Compiled, error) {
	if registration.compile == nil {
		return nil, errors.New("invalid resource registration")
	}
	for _, patch := range patches {
		if patch.apply == nil {
			return nil, fmt.Errorf("resource %q: invalid resource patch", registration.key)
		}
		if registration.modelType != nil && patch.modelType != registration.modelType {
			return nil, fmt.Errorf(
				"resource %q: patch model type %v does not match %v",
				registration.key, patch.modelType, registration.modelType,
			)
		}
	}
	compiled, err := registration.compile(profiles, patches)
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
