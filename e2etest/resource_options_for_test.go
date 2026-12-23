package e2etest_test

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

type modelOptions[T any] struct {
	Translations          *resource.TranslationColumns
	Wizard                *flint.Wizard[T]
	Connection            *db.DB
	Scope                 func(context.Context, *model.Builder[T]) *model.Builder[T]
	MediaScope            func(*model.Builder[T]) *model.Builder[T]
	Authorize             func(context.Context, resource.Operation, *T) error
	AuthorizeEdit         func(context.Context, T) error
	AuthorizeFields       func(context.Context) (resource.FieldPolicy, error)
	AuthorizeRecordFields func(context.Context, T) (resource.FieldPolicy, error)
	Actions               []flint.RecordAction[T]
	History               *history.Options[T]
	Export                *operations.ExportOptions[T]
	Import                *operations.ImportOptions[T]
	AccessScopes          func(ctx context.Context, row T) ([]access.ScopeRef, error)
	AccessScopeQuery      func(ctx context.Context, grants []access.ScopeRef) (*db.Query, error)
	ValidateCreate        func(context.Context, T) (validation.Errors, error)
	ValidateUpdate        func(context.Context, T) (validation.Errors, error)
	ValidateUpdateWith    func(context.Context, flint.UpdateCheck[T]) (validation.Errors, error)
	ValidateDelete        func(context.Context, resource.Operation, T) error
	Create                func(context.Context, *T) error
	Update                func(context.Context, *T, db.Values) error
	Delete                func(context.Context, *T) error
	AfterWrite            func(context.Context, resource.Operation, T) error
	TitleAction           func(context.Context, resource.ListContext) (resource.ListTitleAction, error)
	Filters               []crud.Option[T]
	DefaultFilters        map[string]string
	ListScope             func(ctx context.Context, filters map[string]string) (crud.Predicate[T], error)
	Relations             []flint.Relation[T]
	RelationManagers      []flint.RelationManager[T]
	Reactive              []flint.Reaction[T]
	Repeaters             []flint.Group[T]
}

func withOptions[T any](res flint.Resource[T], opts modelOptions[T]) flint.Resource[T] {
	res.Translations = opts.Translations
	res.Wizard = opts.Wizard
	res.Connection = opts.Connection
	res.Scope = opts.Scope
	res.MediaScope = opts.MediaScope
	res.Authorize = opts.Authorize
	res.AuthorizeEdit = opts.AuthorizeEdit
	res.AuthorizeFields = opts.AuthorizeFields
	res.AuthorizeRecordFields = opts.AuthorizeRecordFields
	res.Actions = opts.Actions
	res.History = opts.History
	res.Export = opts.Export
	res.Import = opts.Import
	res.AccessScopes = opts.AccessScopes
	res.AccessScopeQuery = opts.AccessScopeQuery
	res.ValidateCreate = opts.ValidateCreate
	res.ValidateUpdate = opts.ValidateUpdate
	res.ValidateUpdateWith = opts.ValidateUpdateWith
	res.ValidateDelete = opts.ValidateDelete
	res.Create = opts.Create
	res.Update = opts.Update
	res.Delete = opts.Delete
	res.AfterWrite = opts.AfterWrite
	res.TitleAction = opts.TitleAction
	res.Filters = opts.Filters
	res.DefaultFilters = opts.DefaultFilters
	res.ListScope = opts.ListScope
	res.Relations = opts.Relations
	res.RelationManagers = opts.RelationManagers
	res.Reactive = opts.Reactive
	res.Repeaters = opts.Repeaters
	return res
}
