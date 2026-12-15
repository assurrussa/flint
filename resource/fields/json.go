package fields

import "github.com/assurrussa/flint/resource"

// JSON declares a structured document field backed by go.laravel.com/db.JSON[T] or *db.JSON[T].
// JSON fields enforce size and nesting depth limits and cannot be sorted or filtered directly.
func JSON(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.JSON, options)
}

// MaxJSONBytes sets the maximum JSON payload size in bytes for a JSON field.
func MaxJSONBytes(limit int) Option {
	return func(field *resource.Field) { field.MaxJSONBytes = limit }
}

// MaxJSONDepth sets the maximum nesting depth of objects and arrays for a JSON field.
func MaxJSONDepth(depth int) Option {
	return func(field *resource.Field) { field.MaxJSONDepth = depth }
}
