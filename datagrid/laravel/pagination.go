package laravel

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/assurrussa/flint/datagrid"
)

// ReadPage applies a native Laravel paginator to an already scoped and ordered
// model query. Cursor mode requires a deterministic order over non-null columns.
func ReadPage[T any](ctx context.Context, builder *model.Builder[T], query datagrid.Query) (datagrid.Page[T], error) {
	result := datagrid.Page[T]{Page: max(query.Page, 1), PageSize: query.PageSize, Total: -1}
	if query.Page < 0 || result.Page > datagrid.MaxPageNumber || query.PageSize < 1 || query.PageSize > datagrid.MaxPageSize ||
		len(query.Cursor) > datagrid.MaxCursorLength || (query.Strategy != datagrid.Cursor && query.Cursor != "") {
		return result, ErrInvalidQuery
	}
	page := pagination.Page{Number: result.Page, Size: result.PageSize}
	switch query.Strategy {
	case "", datagrid.Counted:
		rows, err := builder.Paginate(ctx, page)
		if err != nil {
			return result, err
		}
		result.Rows, result.Total = rows.Items(), rows.Total()
	case datagrid.Simple:
		rows, err := builder.SimplePaginate(ctx, page)
		if err != nil {
			return result, err
		}
		result.Rows = rows.Items()
		result.Navigation.Previous = result.Page > 1
		result.Navigation.Next = result.Page < datagrid.MaxPageNumber && rows.HasMorePages()
	case datagrid.Cursor:
		if result.Page > 1 {
			return result, ErrInvalidQuery
		}
		if query.Cursor != "" {
			cursor, err := pagination.ParseCursor(query.Cursor)
			if err != nil {
				return result, ErrInvalidQuery
			}
			page.Cursor = cursor
		}
		rows, err := builder.CursorPaginate(ctx, page)
		if err != nil {
			return result, err
		}
		result.Rows = rows.Items()
		result.Navigation.PreviousCursor = rows.PreviousCursor().String()
		result.Navigation.NextCursor = rows.NextCursor().String()
		result.Navigation.Previous = result.Navigation.PreviousCursor != ""
		result.Navigation.Next = result.Navigation.NextCursor != ""
		result.Navigation.Restart = query.Cursor != "" && len(result.Rows) == 0
	default:
		return result, ErrInvalidQuery
	}
	return result, nil
}
