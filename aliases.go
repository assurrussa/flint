package flint

import (
	"context"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/resource"
)

// Ergonomic re-exports for declaring typed model resources without importing
// flint/resource or flint/crud separately for everyday definitions.
type (
	ResourceOperation  = resource.Operation
	FieldPolicy        = resource.FieldPolicy
	Presentation       = resource.Presentation
	PresentationMode   = resource.PresentationMode
	FormLayout         = resource.FormLayout
	FormTab            = resource.FormTab
	FormSection        = resource.FormSection
	GridPresentation   = resource.GridPresentation
	GridFilterLinks    = resource.GridFilterLinks
	GridLayout         = resource.GridLayout
	ResourceGridColumn = resource.GridColumn
	GridView           = resource.GridView
	GridEmptyState     = resource.GridEmptyState
	ResourceNavigation = resource.Navigation
	Choice             = resource.Choice
	Badge              = resource.Badge
	When               = resource.When
	FieldRules         = resource.FieldRules
	SummaryKind        = resource.SummaryKind
	SummaryItem        = resource.SummaryItem
	TrashedMode        = resource.TrashedMode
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

	// Table footer summary aggregation kinds for fields.Summarize.
	SummarySum   = resource.SummarySum
	SummaryAvg   = resource.SummaryAvg
	SummaryMin   = resource.SummaryMin
	SummaryMax   = resource.SummaryMax
	SummaryCount = resource.SummaryCount

	// Trashed filter modes for soft-deletable resources.
	TrashedWithout = resource.TrashedWithout
	TrashedWith    = resource.TrashedWith
	TrashedOnly    = resource.TrashedOnly
)

var (
	// ErrForbidden signals a denied resource or panel operation.
	ErrForbidden = resource.ErrForbidden
	// ErrNotFound signals an absent or out-of-scope record.
	ErrNotFound = resource.ErrNotFound
	// ErrInvalidQuery signals an invalid list filter, sort, or pagination parameter.
	ErrInvalidQuery = resource.ErrInvalidQuery
)

// Conditional When helpers for resource Presentation.Rules.
var (
	Equal    = resource.Equal
	NotEqual = resource.NotEqual
	In       = resource.In
	NotIn    = resource.NotIn
	Empty    = resource.Empty
	NotEmpty = resource.NotEmpty
	All      = resource.All
	Any      = resource.Any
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
