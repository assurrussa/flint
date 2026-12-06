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
	page := pagination.Page{Number: result.Page, Size: result.PageSize, URL: query.PageURL}
	switch query.Strategy {
	case "", datagrid.Counted:
		rows, err := builder.Paginate(ctx, page)
		if err != nil {
			return result, err
		}
		result.Rows, result.Total = rows.Items(), rows.Total()
		// Apply Flint's maximum page to links, not to the reported record count.
		if rows.LastPage() > datagrid.MaxPageNumber {
			rows = pagination.New(rows.Items(), datagrid.MaxPageNumber*page.Size, page)
		}
		result.Navigation = CountedNavigation(rows)
	case datagrid.Simple:
		rows, err := builder.SimplePaginate(ctx, page)
		if err != nil {
			return result, err
		}
		result.Rows = rows.Items()
		result.Navigation.Previous = result.Page > 1
		result.Navigation.Next = result.Page < datagrid.MaxPageNumber && rows.HasMorePages()
		rows = rows.WithQueryString()
		result.Navigation.PreviousURL = rows.PreviousPageURL()
		result.Navigation.Scroll = scrollPage(rows.ScrollMetadata())
		if result.Navigation.Next {
			result.Navigation.NextURL = rows.NextPageURL()
		} else {
			result.Navigation.Scroll.Next = nil
		}
		if len(result.Rows) == 0 && result.Page > 1 {
			result.Navigation.ResetURL = rows.URL(result.Page - 1)
		}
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
		rows = rows.WithQueryString()
		result.Navigation.PreviousURL = rows.PreviousPageURL()
		result.Navigation.NextURL = rows.NextPageURL()
		result.Navigation.Scroll = scrollPage(rows.ScrollMetadata())
		if result.Navigation.Restart && query.PageURL != nil {
			result.Navigation.ResetURL = query.PageURL.String()
		}
	default:
		return result, ErrInvalidQuery
	}
	return result, nil
}

// CountedNavigation projects Laravel's own window, links and scroll metadata.
func CountedNavigation[T any](p *pagination.Paginator[T]) datagrid.Navigation {
	p = p.WithQueryString()
	result := datagrid.Navigation{
		PreviousURL: p.PreviousPageURL(), NextURL: p.NextPageURL(), Scroll: scrollPage(p.ScrollMetadata()),
	}
	if p.CurrentPage() > p.LastPage() {
		result.ResetURL = p.URL(p.LastPage())
	}
	if p.LastPage() > 1 {
		links := p.Links()
		result.Links = make([]datagrid.PageLink, 0, len(links)-2)
		for _, link := range links[1 : len(links)-1] {
			if link.Page == 0 {
				result.Links = append(result.Links, datagrid.PageLink{})
			} else {
				result.Links = append(result.Links, datagrid.PageLink{URL: link.URL, Label: link.Label, Active: link.Active})
			}
		}
	}
	return result
}

func scrollPage(m pagination.ScrollMetadata) datagrid.ScrollPage {
	return datagrid.ScrollPage{Name: m.PageName, Previous: m.PreviousPage, Current: m.CurrentPage, Next: m.NextPage}
}
