// Package datagrid defines a portable read-only grid boundary. It does not
// own routes, storage, access policy, or mutation handlers.
package datagrid

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

// Query is a page request supplied by the host after validating its public
// filter and sort keys. A source must scope and filter before paginating.
type Query struct {
	// PageURL is the host-approved relative URL and query for pagination links.
	PageURL  *url.URL
	Page     int
	PageSize int
	Strategy string // empty uses counted offset pagination
	Cursor   string
	Search   string
	Filters  map[string]string
	Sort     string
	Desc     bool
}

// SummaryItem is one computed aggregation displayed in a standalone DataGrid footer cell.
type SummaryItem struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	Value string `json:"value"`
}

// Page reports matching rows and the total, or -1 when it was not counted.
type Page[T any] struct {
	Rows       []T
	Summaries  map[string][]SummaryItem
	Page       int
	PageSize   int
	Total      int
	Navigation Navigation
}

// Source reads rows through host-owned authorization and storage.
type Source[T any] func(context.Context, Query) (Page[T], error)

// RowAction is presentation metadata, not authorization to invoke an operation.
type RowAction struct {
	Tooltip string `json:"tooltip,omitempty"`
	Key     string `json:"key"`
	Label   string `json:"label"`
}

// Action exposes a button for an individual row when its callback allows it.
// An action without a callback is hidden; mutation handlers must authorize again.
type Action[T any] struct {
	RowAction
	Visible func(context.Context, T) (bool, error)
}

// ResolveActions projects only buttons the server allows for this row.
// It preserves declaration order and returns no partial actions on error.
func ResolveActions[T any](ctx context.Context, row T, actions ...Action[T]) ([]RowAction, error) {
	seen := make(map[string]struct{}, len(actions))
	resolved := make([]RowAction, 0, len(actions))
	for _, action := range actions {
		if action.Key == "" || action.Label == "" {
			return nil, errors.New("datagrid: an action needs a key and label")
		}
		if _, exists := seen[action.Key]; exists {
			return nil, fmt.Errorf("datagrid: duplicate action key %q", action.Key)
		}
		seen[action.Key] = struct{}{}
		if action.Visible == nil {
			continue
		}
		visible, err := action.Visible(ctx, row)
		if err != nil {
			return nil, fmt.Errorf("datagrid: determine visibility of %q: %w", action.Key, err)
		}
		if visible {
			resolved = append(resolved, action.RowAction)
		}
	}
	return resolved, nil
}
