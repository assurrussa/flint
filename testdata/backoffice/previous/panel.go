// Package backoffice is the frozen 1.0.0 fixture. Its item table predates
// the searchable Name column and the localized guide added in 1.1.0.
package backoffice

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type Binding[T any] struct {
	NameColumn     string
	RevisionColumn string
	Scope          func(context.Context, *model.Builder[T]) *model.Builder[T]
	Authorize      func(context.Context, resource.Operation, *T) error
}

func New[T any](cfg flint.Config, binding Binding[T], extra ...flint.Module) *flint.Panel {
	item := flint.Model(flint.Resource[T]{
		Key: "items", Title: "Items", Concurrency: flint.Concurrency{RevisionColumn: binding.RevisionColumn},
		Fields: []flint.Field{fields.Text("name", "Name", fields.Column(binding.NameColumn), fields.Editable(), fields.Required())},
		Scope:  binding.Scope, Authorize: binding.Authorize,
	})
	modules := append(flint.StandardModules(), flint.Locale(), flint.PersonalTheme(), flint.ProjectAppearance(nil),
		flint.Workspace(), flint.Settings(), flint.Module{ID: "backoffice.inventory", Resources: []flint.Registration{item}})
	return flint.New(cfg, append(modules, extra...)...)
}

// Staff admits the owner verified by the host and members assigned in Flint.
// Bootstrap grants only access management. Grants for items remain explicit.
func Staff(verifyOwner func(context.Context, flint.Principal) error) flint.Module {
	return access.Module(access.Config{
		Headless: true, VerifyBootstrapTarget: verifyOwner,
		Policies: &access.Policies{
			Admission: func(ctx context.Context, req access.AdmissionRequest, view access.SnapshotView) (access.AdmissionDecision, error) {
				if verifyOwner == nil {
					return access.AdmissionDecision{}, access.ErrDenied
				}
				err := verifyOwner(ctx, req.Principal)
				if err == nil {
					return access.AdmissionDecision{Allowed: true}, nil
				}
				// Only the explicit non-owner result permits a membership check.
				// A joined failure may also match ErrAccessDenied.
				if err != access.ErrDenied {
					return access.AdmissionDecision{}, err
				}
				member, err := view.Member()
				return access.AdmissionDecision{Allowed: member}, err
			},
		},
	})
}
