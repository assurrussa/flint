package crud

import "go.laravel.com/model"

// ScopeValue binds a parameterized Laravel model scope to a list filter.
// The factory runs only when the query applies the validated filter.
func ScopeValue[T any, V Value](
	key Key[V], label string, factory func(V) func(*model.Builder[T]) *model.Builder[T],
) Filter[T] {
	if factory == nil {
		return Scope[T, V](string(key), label, nil)
	}
	return Scope(string(key), label, func(q *model.Builder[T], value V) *model.Builder[T] {
		return applyScope(q, factory(value))
	})
}

// ScopeToggle applies a Laravel model scope when the checkbox is enabled.
// An explicit false leaves the query unchanged. Use ScopeValue with a bool
// factory to filter by either value.
func ScopeToggle[T any](key Key[bool], label string, scope func(*model.Builder[T]) *model.Builder[T]) Filter[T] {
	if scope == nil {
		return Toggle[T](string(key), label, nil)
	}
	filter := Toggle(string(key), label, func(q *model.Builder[T], enabled bool) *model.Builder[T] {
		if !enabled {
			return q
		}
		return applyScope(q, scope)
	})
	filter.scopeToggle = true
	return filter
}

// IsScopeToggle reports whether explicit false disables a native scope.
func (f Filter[T]) IsScopeToggle() bool { return f.scopeToggle }

func applyScope[T any](q *model.Builder[T], scope func(*model.Builder[T]) *model.Builder[T]) *model.Builder[T] {
	return q.Scope(func(base *model.Builder[T]) *model.Builder[T] {
		if scope != nil {
			if result := scope(base); result != nil {
				return result
			}
		}
		// A missing condition from host code must never broaden the result.
		return base.WhereRaw("1 = 0")
	})
}
