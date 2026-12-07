package laravelmodel

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func validateHasMany[T, R any](name string) (err error) {
	field, ok := reflect.TypeFor[T]().FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !field.IsExported() || len(field.Index) != 1 || field.Type != reflect.TypeFor[[]R]() {
		return fmt.Errorf("relationship %q requires a direct []%s field", name, reflect.TypeFor[R]())
	}
	tag, _, _ := strings.Cut(field.Tag.Get("model"), ",")
	if tag != "has_many" {
		return fmt.Errorf("relationship %q must be has_many", name)
	}
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel relationship %q: %v", name, failure)
		}
	}()
	var parent T
	_ = model.Related[R](&parent, name)
	return nil
}

// listHasMany serves a read-only projection of an existing child resource.
func listHasMany[T, R any](
	ctx context.Context, parent *store[T], child *store[R], name, id string, query resource.Query,
) (resource.Page, error) {
	row, conn, err := relatedParent(ctx, parent, id)
	if err != nil {
		return resource.Page{}, err
	}
	return child.list(ctx, query, func(ctx context.Context) (*model.Builder[R], error) {
		builder := model.Query[R]().On(conn).Scope(func(query *model.Builder[R]) *model.Builder[R] {
			return child.options.Scope(ctx, query)
		})
		target, err := child.scopeConnection(ctx, builder)
		if err != nil {
			return nil, err
		}
		related := model.Related[R](&row, name)
		relationConnection, err := child.scopeConnection(conn.Context(ctx), related)
		if err != nil {
			return nil, err
		}
		if target != conn || relationConnection != conn {
			return nil, fmt.Errorf("relationship %q requires parent and child scopes to use the same connection", name)
		}
		// Intersect the native relation with the child resource scope. Keep
		// association predicates grouped even when a native model scope uses OR.
		key := child.key.field.Column
		// MySQL does not permit LIMIT directly in an IN subquery. Keep
		// the native relation (including its window) inside a derived table.
		keys := db.TableSub(related.Select(key), "flint_related").Select(key)
		return builder.WhereIn(key, keys), nil
	}, false)
}

func relatedParent[T any](ctx context.Context, parent *store[T], id string) (T, *db.DB, error) {
	var zero T
	if err := parent.Authorize(ctx, resource.List); err != nil {
		return zero, nil, err
	}
	base := parent.scoped(ctx)
	conn, err := parent.scopeConnection(ctx, base)
	if err != nil {
		return zero, nil, err
	}
	row, err := parent.findOn(ctx, parent.trashScope(base, false), id, false, true)
	return row, conn, err
}

// ChildList points a native has_many association at an installed child resource.
type ChildList[T any] struct {
	name string
	key  string
	bind func(*store[T], Compiled) (RelatedList, error)
}

// RelatedList is a scoped, read-only view over a registered resource.
type RelatedList struct {
	Name      string
	Child     Compiled
	Read      func(context.Context, string, resource.Query) (resource.Page, error)
	Authorize func(context.Context, string) error
}

// HasMany declares a native has_many association with a registered child resource.
func HasMany[T, R any](name, childKey string) ChildList[T] {
	return ChildList[T]{name: name, key: childKey, bind: func(parent *store[T], target Compiled) (RelatedList, error) {
		child, ok := target.(*store[R])
		if !ok {
			return RelatedList{}, fmt.Errorf("relationship %q requires a matching resource %q", name, childKey)
		}
		if err := validateHasMany[T, R](name); err != nil {
			return RelatedList{}, err
		}
		read := func(ctx context.Context, id string, query resource.Query) (resource.Page, error) {
			return listHasMany(ctx, parent, child, name, id, query)
		}
		authorize := func(ctx context.Context, id string) error {
			if _, _, err := relatedParent(ctx, parent, id); err != nil {
				return err
			}
			return child.Authorize(ctx, resource.List)
		}
		return RelatedList{Name: name, Child: child, Read: read, Authorize: authorize}, nil
	}}
}

func (s *store[T]) RelatedLists(resources map[string]Compiled) ([]RelatedList, error) {
	lists := make([]RelatedList, 0, len(s.options.HasMany))
	seen := make(map[string]bool, len(s.options.HasMany))
	for _, spec := range s.options.HasMany {
		if !publicKey.MatchString(spec.name) || spec.bind == nil || seen[spec.name] {
			return nil, fmt.Errorf("invalid or duplicate relationship %q", spec.name)
		}
		list, err := spec.bind(s, resources[spec.key])
		if err != nil {
			return nil, err
		}
		lists = append(lists, list)
		seen[spec.name] = true
	}
	return lists, nil
}
