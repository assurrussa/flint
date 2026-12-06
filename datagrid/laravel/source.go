// Package laravel adapts Laravel Go models to the standalone datagrid.
// Its callers own admission and row scope. It never registers CRUD routes.
package laravel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/datagrid"
)

const (
	defaultSize = 25
	maxSize     = 100
	maxPage     = 100_000
	maxSearch   = 254
)

var (
	identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// ErrInvalidQuery means the host received an unsupported public query.
	ErrInvalidQuery = errors.New("datagrid: invalid query")
	// ErrInvalidOptions means a model source cannot be registered safely.
	ErrInvalidOptions = errors.New("datagrid: invalid Laravel model options")
)

// Options explicitly allowlists public sort/filter keys. Values name the
// corresponding model fields. Scope must authorize and restrict the reading
// principal by adding predicates to the provided group. Key must identify a
// stable, unique model column.
type Options[T any] struct {
	Key           string
	Scope         func(context.Context, *model.Builder[T]) (*model.Builder[T], error)
	SearchColumns []string
	SortColumns   map[string]string
	FilterColumns map[string]string
}

// Model constructs a read-only source that scopes and filters before applying
// stable pagination. Text filter values use equality; search uses Laravel's LIKE.
func Model[T any](options Options[T]) (datagrid.Source[T], error) {
	if options.Scope == nil || !identifier.MatchString(options.Key) || !validColumns(options) {
		return nil, ErrInvalidOptions
	}
	if err := validateModelColumns(options); err != nil {
		return nil, err
	}
	options.SearchColumns = slices.Clone(options.SearchColumns)
	options.SortColumns = maps.Clone(options.SortColumns)
	options.FilterColumns = maps.Clone(options.FilterColumns)
	return options.read, nil
}

// AllRows returns an explicit unrestricted predicate. Apply it only after
// authorizing access to the whole table in the host's scope callback.
func AllRows[T any](query *model.Builder[T]) *model.Builder[T] {
	return query.WhereRaw("1 = 1")
}

func validColumns[T any](options Options[T]) bool {
	for _, column := range options.SearchColumns {
		if !identifier.MatchString(column) {
			return false
		}
	}
	for _, columns := range []map[string]string{options.SortColumns, options.FilterColumns} {
		for key, column := range columns {
			if !identifier.MatchString(key) || !identifier.MatchString(column) {
				return false
			}
		}
	}
	return true
}

// Laravel validates mapped names in Select without connecting to a database.
func validateModelColumns[T any](options Options[T]) (err error) {
	columns := append([]string{options.Key}, options.SearchColumns...)
	for _, mapping := range []map[string]string{options.SortColumns, options.FilterColumns} {
		for _, key := range slices.Sorted(maps.Keys(mapping)) {
			columns = append(columns, mapping[key])
		}
	}
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("%w: %v", ErrInvalidOptions, failure)
		}
	}()
	model.Query[T]().Select(columns...)
	return nil
}

func (o Options[T]) read(ctx context.Context, query datagrid.Query) (datagrid.Page[T], error) {
	page := datagrid.Page[T]{Page: max(query.Page, 1), PageSize: query.PageSize}
	if query.PageSize == 0 {
		page.PageSize = defaultSize
	}
	if query.Page < 0 || page.Page > maxPage || page.PageSize < 1 || page.PageSize > maxSize {
		return page, ErrInvalidQuery
	}
	search := strings.TrimSpace(query.Search)
	if len(search) > maxSearch || (search != "" && len(o.SearchColumns) == 0) {
		return page, ErrInvalidQuery
	}
	sortColumn := o.Key
	if query.Sort != "" {
		var allowed bool
		sortColumn, allowed = o.SortColumns[query.Sort]
		if !allowed {
			return page, ErrInvalidQuery
		}
	} else if query.Desc {
		return page, ErrInvalidQuery
	}
	for filter := range query.Filters {
		if _, allowed := o.FilterColumns[filter]; !allowed {
			return page, ErrInvalidQuery
		}
	}
	builder, err := o.scope(ctx)
	if err != nil {
		return page, err
	}
	if search != "" {
		builder = builder.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
			for i, column := range o.SearchColumns {
				if i == 0 {
					group = group.WhereLike(column, "%"+search+"%", false)
				} else {
					group = group.OrWhereLike(column, "%"+search+"%", false)
				}
			}
			return group
		})
	}
	for _, filter := range slices.Sorted(maps.Keys(query.Filters)) {
		builder = builder.WhereEq(o.FilterColumns[filter], query.Filters[filter])
	}
	total, err := builder.Count(ctx)
	if err != nil {
		return page, err
	}
	page.Total = total
	builder = builder.Reorder()
	if query.Desc {
		builder = builder.OrderByDesc(sortColumn)
	} else {
		builder = builder.OrderBy(sortColumn)
	}
	if sortColumn != o.Key {
		builder = builder.OrderBy(o.Key)
	}
	page.Rows, err = builder.Offset((page.Page - 1) * page.PageSize).Limit(page.PageSize).Get(ctx)
	return page, err
}

func (o Options[T]) scope(ctx context.Context) (*model.Builder[T], error) {
	var scopeErr error
	base := model.Query[T]()
	builder := base.WhereGroup(func(group *model.Builder[T]) *model.Builder[T] {
		scoped, err := o.Scope(ctx, group)
		switch {
		case err != nil:
			scopeErr = err
			return group
		case scoped == nil:
			scopeErr = ErrInvalidOptions
			return group
		default:
			return scoped
		}
	})
	if scopeErr != nil {
		return nil, scopeErr
	}
	// Laravel Go removes empty WHERE groups. Compare the compiled queries
	// before adding public filters so a no-op scope never reads every row.
	unscopedSQL, _, err := base.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	scopedSQL, _, err := builder.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	if scopedSQL == unscopedSQL {
		return nil, ErrInvalidOptions
	}
	return builder, nil
}
