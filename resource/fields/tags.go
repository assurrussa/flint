package fields

import (
	"slices"

	"github.com/assurrussa/flint/resource"
)

// Tags declares a free-form string tag list backed by db.JSON[[]string].
func Tags(key, label string, options ...Option) resource.Field {
	f := field(key, label, resource.Tags, options)
	if f.Tags == nil {
		f.Tags = &resource.TagsConfig{}
	}
	if f.MaxItems > 0 && f.Tags.MaxItems == 0 {
		f.Tags.MaxItems = f.MaxItems
	}
	return f
}

// TagSuggestions supplies autocomplete suggestions for a Tags field.
func TagSuggestions(suggestions ...string) Option {
	return func(f *resource.Field) {
		if f.Tags == nil {
			f.Tags = &resource.TagsConfig{}
		}
		f.Tags.Suggestions = slices.Clone(suggestions)
	}
}

// MaxTagLength sets the maximum rune length of a single tag in a Tags field.
func MaxTagLength(limit int) Option {
	return func(f *resource.Field) {
		if f.Tags == nil {
			f.Tags = &resource.TagsConfig{}
		}
		f.Tags.MaxTagLength = limit
	}
}
