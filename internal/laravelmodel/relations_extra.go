package laravelmodel

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// HasOne declares a read-only display column backed by a Laravel has_one association.
// Scope must only add WHERE predicates to the supplied builder; label formats each loaded record.
func HasOne[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
	options ...fields.Option,
) Relation[T] {
	field := fields.Text(key, title, options...)
	return Relation[T]{
		field: field,
		name:  name,
		virtual: func() (relationBinding[T], error) {
			return bindHasOne[T](name, field, scope, label)
		},
	}
}

// MorphTo declares a read-only display column backed by a Laravel polymorphic morph_to
// interface field. Label formats each loaded concrete target; nil values render as empty.
func MorphTo[T any](
	key, title, name string,
	label func(any) string,
	options ...fields.Option,
) Relation[T] {
	field := fields.Text(key, title, options...)
	return Relation[T]{
		field: field,
		name:  name,
		virtual: func() (relationBinding[T], error) {
			return bindMorphTo[T](name, field, label)
		},
	}
}

func validateReadOnlyRelationField(name string, field *resource.Field) error {
	if !publicKey.MatchString(field.Key) || !publicKey.MatchString(name) || strings.TrimSpace(field.Label) == "" {
		return fmt.Errorf("relation %q requires a valid public key, relation name and label", name)
	}
	if !field.Read || field.Create || field.Update || field.Filter || field.Sortable || field.Searchable ||
		field.Column != "" || field.Component != "" || field.Upload != nil || field.Initial != nil ||
		field.ListText != nil || field.ListLink != nil || field.ToggleFilter.Kind != "" || len(field.Options) != 0 {
		return fmt.Errorf("relation %q is read-only and cannot be editable, filtered, sorted or customized", name)
	}
	if err := validateFieldDisplay(*field); err != nil {
		return err
	}
	field.Labels = maps.Clone(field.Labels)
	field.Badges = resource.CloneBadges(field.Badges)
	if err := validateBadges(*field); err != nil {
		return err
	}
	return nil
}

func bindHasOne[T, R any](
	name string,
	field resource.Field,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
) (_ relationBinding[T], err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel has_one relation %q: %v", name, failure)
		}
	}()
	if scope == nil || label == nil {
		return relationBinding[T]{}, fmt.Errorf("has_one relation %q requires scope and label callbacks", name)
	}
	if err := validateReadOnlyRelationField(name, &field); err != nil {
		return relationBinding[T]{}, err
	}
	model.Query[T]().With(name)
	parent := reflect.TypeFor[T]()
	assoc, ok := parent.FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !assoc.IsExported() || len(assoc.Index) != 1 || assoc.Type != reflect.TypeFor[*R]() {
		return relationBinding[T]{}, fmt.Errorf("relation %q requires a direct *%s has_one field", name, reflect.TypeFor[R]())
	}
	tag, opts, _ := strings.Cut(assoc.Tag.Get("model"), ",")
	if tag != "has_one" {
		return relationBinding[T]{}, fmt.Errorf("relation %q must be has_one", name)
	}
	for option := range strings.SplitSeq(opts, ",") {
		if strings.HasPrefix(option, "scope=") {
			return relationBinding[T]{}, fmt.Errorf(
				"relation %q: pass the model scope to Flint instead of using the scope tag", name,
			)
		}
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return relationBinding[T]{}, err
	}
	key, err := primaryKey(reflect.TypeFor[R](), columns, "")
	if err != nil {
		return relationBinding[T]{}, err
	}
	target := relatedModel[R]{key: key, scope: scope, label: label}
	return relationBinding[T]{
		field:  binding{field: field, relation: true},
		target: reflect.TypeFor[R](),
		load: func(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
			predicates, err := target.predicates(ctx)
			if err != nil {
				return nil, err
			}
			return query.WithQuery(name, predicates), nil
		},
		label: func(row T) any {
			value, _ := reflect.ValueOf(row).FieldByIndex(assoc.Index).Interface().(*R)
			if value == nil {
				return nil
			}
			return label(*value)
		},
	}, nil
}

func bindMorphTo[T any](
	name string,
	field resource.Field,
	label func(any) string,
) (_ relationBinding[T], err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel morph_to relation %q: %v", name, failure)
		}
	}()
	if label == nil {
		return relationBinding[T]{}, fmt.Errorf("morph_to relation %q requires a label callback", name)
	}
	if err := validateReadOnlyRelationField(name, &field); err != nil {
		return relationBinding[T]{}, err
	}
	model.Query[T]().With(name)
	parent := reflect.TypeFor[T]()
	assoc, ok := parent.FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !assoc.IsExported() || len(assoc.Index) != 1 || assoc.Type.Kind() != reflect.Interface {
		return relationBinding[T]{}, fmt.Errorf("relation %q requires a direct interface morph_to field", name)
	}
	tag, _, _ := strings.Cut(assoc.Tag.Get("model"), ",")
	if tag != "morph_to" {
		return relationBinding[T]{}, fmt.Errorf("relation %q must be morph_to", name)
	}
	return relationBinding[T]{
		field: binding{field: field, relation: true},
		load: func(_ context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
			return query.With(name), nil
		},
		label: func(row T) any {
			value := reflect.ValueOf(row).FieldByIndex(assoc.Index)
			if !value.IsValid() || value.IsNil() {
				return nil
			}
			return label(value.Interface())
		},
	}, nil
}
