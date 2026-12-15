package fields

import "github.com/assurrussa/flint/resource"

// Date declares a calendar date field backed by go.laravel.com/date.Date or *date.Date.
func Date(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Date, options)
}

// DateTime declares a timestamp field backed by time.Time or *time.Time, transmitted in UTC RFC3339.
func DateTime(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.DateTime, options)
}
