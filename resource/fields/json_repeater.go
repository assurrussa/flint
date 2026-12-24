package fields

import (
	"slices"

	"github.com/assurrussa/flint/resource"
)

// JSONRepeater declares an inline structured repeater backed by db.JSON[[]Item].
func JSONRepeater[Item any](key, label string, subfields []resource.Field, options ...Option) resource.Field {
	f := field(key, label, resource.JSONRepeater, options)
	if f.JSONRepeater == nil {
		f.JSONRepeater = &resource.JSONRepeaterConfig{}
	}
	f.JSONRepeater.Fields = slices.Clone(subfields)
	for _, sf := range subfields {
		if len(sf.Options) > 0 {
			if f.JSONRepeater.Choices == nil {
				f.JSONRepeater.Choices = make(map[string][]resource.Choice)
			}
			f.JSONRepeater.Choices[sf.Key] = slices.Clone(sf.Options)
		}
	}
	if f.MinItems > 0 && f.JSONRepeater.MinItems == 0 {
		f.JSONRepeater.MinItems = f.MinItems
	}
	if f.MaxItems > 0 && f.JSONRepeater.MaxItems == 0 {
		f.JSONRepeater.MaxItems = f.MaxItems
	}
	return f
}

// RepeaterReorderable enables moving rows up and down in a JSONRepeater field.
func RepeaterReorderable() Option {
	return func(f *resource.Field) {
		if f.JSONRepeater == nil {
			f.JSONRepeater = &resource.JSONRepeaterConfig{}
		}
		f.JSONRepeater.Reorderable = true
	}
}

// RepeaterAddLabel customizes the add-row button text for a JSONRepeater field.
func RepeaterAddLabel(label string) Option {
	return func(f *resource.Field) {
		if f.JSONRepeater == nil {
			f.JSONRepeater = &resource.JSONRepeaterConfig{}
		}
		f.JSONRepeater.AddLabel = label
	}
}
