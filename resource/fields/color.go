package fields

import "github.com/assurrussa/flint/resource"

// Color declares a hex color field (#RRGGBB) with a visual swatch picker.
func Color(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Color, options)
}
