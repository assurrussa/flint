package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// BindImports validates cross-resource references after all modules have registered.
func BindImports(resources map[string]Compiled) error {
	for key, source := range resources {
		binder, ok := source.(importBinder)
		if !ok {
			continue
		}
		if err := binder.bindImportTargets(resources); err != nil {
			return fmt.Errorf("resource %q: %w", key, err)
		}
	}
	return nil
}

func (s *store[T]) bindImportTargets(resources map[string]Compiled) error {
	o := s.options.Import
	if o == nil {
		return nil
	}
	for _, spec := range o.relations {
		c, target := o.columns[spec.key], resources[spec.target]
		i := slices.IndexFunc(s.relations, func(r relationBinding[T]) bool { return r.field.field.Key == spec.key })
		if c == nil || !c.relation || i < 0 || c.resolve != nil || target == nil {
			return fmt.Errorf("invalid import relation %q", spec.key)
		}
		targetBinder, ok := target.(importBinder)
		if !ok {
			return fmt.Errorf("invalid import relation %q", spec.key)
		}
		if conn := s.options.Connection; conn != nil {
			targetConn := targetBinder.ImportConnection()
			if targetConn == nil || targetConn.Pool() != conn.Pool() {
				return fmt.Errorf("import relation %q must use the same resource connection", spec.key)
			}
		}
		resolve, column, err := targetBinder.importLookup(spec.column, s.relations[i].source)
		if err != nil {
			return fmt.Errorf("import relation %q: %w", spec.key, err)
		}
		if slices.Contains(o.match, spec.key) && !importVisible(c.field) {
			name := s.options.Relations[i].name
			if !slices.ContainsFunc(s.fields, func(b binding) bool {
				p := b.projection
				return p != nil && p.name == name && p.column == column && importVisible(b.field)
			}) {
				return fmt.Errorf("import match relation %q must be visible on the resource list", spec.key)
			}
		}
		c.resolve, c.target = resolve, target
	}
	for _, c := range o.columns {
		if c.relation && c.resolve == nil {
			return fmt.Errorf("import relation %q requires ResolveBy", c.key)
		}
	}
	return nil
}

func (s *store[T]) importLookup(key string, source any) (importLookup, string, error) {
	related, ok := source.(relatedModel[T])
	if !ok {
		return nil, "", errors.New("import target and belongs_to types differ")
	}
	for _, b := range s.fields {
		if b.field.Key == key && b.field.Kind == resource.Text && b.readablePrimitive() && !b.field.HideOnIndex {
			return func(ctx context.Context, names []string, lock bool) (map[string]string, error) {
				return s.resolveNames(ctx, related, b, names, lock)
			}, b.field.Column, nil
		}
	}
	return nil, "", fmt.Errorf("expected readable import lookup field %q", key)
}

// Restrict by both the form relation and the related resource. Only the
// final apply preflight locks related rows. Always verify the exact spelling.
func (s *store[T]) resolveNames(
	ctx context.Context, related relatedModel[T], b binding, names []string, lock bool,
) (map[string]string, error) {
	predicates, err := related.predicates(ctx)
	if err != nil {
		return nil, err
	}
	query, err := s.mutationScope(ctx)
	if err != nil {
		return nil, err
	}
	query, err = s.visible(ctx, predicates(s.trashScope(query, false)))
	if err != nil {
		return nil, err
	}
	if lock {
		query = query.OrderBy(s.key.field.Column).LockForUpdate()
	}
	rows, err := query.WhereIn(b.field.Column, names).Limit(importQueryLimit + 1).Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) > importQueryLimit {
		return nil, importing.ErrLimit
	}
	result := make(map[string]string, len(rows))
	for _, row := range rows {
		if err := s.checkAccess(ctx, resource.List, &row); err != nil {
			// Keep a row-level denial indistinguishable from a missing
			// relationship. An unavailable access decision aborts the preview.
			if !errors.Is(err, rbac.ErrUnavailable) && importDenied(err) {
				continue
			}
			return nil, err
		}
		v := reflect.ValueOf(row)
		name := importValue(v, b)
		id, err := s.id(v)
		if err != nil {
			return nil, err
		}
		if _, duplicate := result[name]; duplicate {
			id = ""
		}
		result[name] = id
	}
	return result, nil
}

func importDenied(err error) bool {
	return errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound)
}
