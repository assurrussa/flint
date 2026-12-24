// Package backoffice supplies the whole panel while each application keeps
// ownership of its models, migrations, authentication and authorization.
package backoffice

import (
	"context"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// Binding maps stable public keys to one host's physical model.
type Binding[T any] struct {
	NameColumn     string
	RevisionColumn string
	Scope          func(context.Context, *model.Builder[T]) *model.Builder[T]
	Authorize      func(context.Context, resource.Operation, *T) error
}

// New constructs a fresh Laravel package for each host. Pass application
// modules last to add local fields, pages or access policies.
func New[T any](cfg flint.Config, binding Binding[T], extra ...flint.Module) *flint.Panel {
	items := flint.Model(flint.Resource[T]{
		Key: "items", Title: "Items",
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Column(binding.NameColumn), fields.Editable(), fields.Required(), fields.Searchable()),
		},
		Concurrency: flint.Concurrency{RevisionColumn: binding.RevisionColumn},
		Scope:       binding.Scope, Authorize: binding.Authorize,
	})
	modules := append(flint.StandardModules(),
		flint.Locale(), flint.PersonalTheme(), flint.ProjectAppearance(nil), flint.Workspace(), flint.Settings(),
		flint.Module{ID: "backoffice.inventory", Resources: []flint.Registration{items}},
		guide(),
	)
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

func guide() flint.Module {
	const id = "backoffice.guide"
	route := flint.Route{
		Method: http.MethodGet, Path: "/guide", Page: flint.InfoPage,
		Handler: func(r *web.Request) *web.Response {
			if flint.ActionLocale(r) == "ru" {
				return flint.Info(r, "Справка", "Введите название в поиске по списку.")
			}
			return flint.Info(r, "Guide", "Use the search box to find an item.")
		},
	}
	return flint.Module{ID: id, Routes: []flint.Route{
		route.WithNavigation(flint.Navigation{ID: id, Title: "Guide", Titles: map[string]string{"ru": "Справка"}}),
	}}
}
