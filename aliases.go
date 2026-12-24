package flint

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

// Core re-exports for everyday model resource definitions.
type (
	ResourceOperation = resource.Operation
	FieldPolicy       = resource.FieldPolicy
	FieldAccess       = resource.FieldAccess
	Presentation      = resource.Presentation
	PresentationMode  = resource.PresentationMode
	Choice            = resource.Choice
	Badge             = resource.Badge
)

const (
	// Resource operation constants for Authorize callbacks.
	OpList        = resource.List
	OpExport      = resource.Export
	OpImport      = resource.Import
	OpCreate      = resource.Create
	OpUpdate      = resource.Update
	OpDelete      = resource.Delete
	OpRestore     = resource.Restore
	OpForceDelete = resource.ForceDelete

	// Presentation modes for resource View, Create, and Edit screens.
	ModeFullPage = resource.FullPage
	ModeModal    = resource.Modal
	ModeDrawer   = resource.Drawer
)

var (
	// AllFields starts a dynamic FieldPolicy permitting all static field capabilities.
	AllFields = resource.AllFields
	// NoFields starts a fail-closed dynamic FieldPolicy denying every field.
	NoFields = resource.NoFields

	// ErrForbidden signals a denied resource or panel operation.
	ErrForbidden = resource.ErrForbidden
	// ErrNotFound signals an absent or out-of-scope record.
	ErrNotFound = resource.ErrNotFound
	// ErrInvalidQuery signals an invalid list filter, sort, or pagination parameter.
	ErrInvalidQuery = resource.ErrInvalidQuery
)

// AllRows keeps the supplied Laravel query intact for a shared table.
// Use an explicit restricted scope for tenant or owner boundaries.
// AllRows never grants an operation; Resource.Authorize is still required.
func AllRows[T any](ctx context.Context, query *model.Builder[T]) *model.Builder[T] {
	return crud.AllRows(ctx, query)
}

// ModelScope adapts a native Laravel model scope to Resource.Scope.
func ModelScope[T any](
	scope func(*model.Builder[T]) *model.Builder[T],
) func(context.Context, *model.Builder[T]) *model.Builder[T] {
	return crud.ModelScope(scope)
}
