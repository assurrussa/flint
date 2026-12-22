package fields

import "github.com/assurrussa/flint/resource"

// KeyValue declares a string dictionary field backed by db.JSON[map[string]string].
func KeyValue(key, label string, options ...Option) resource.Field {
	f := field(key, label, resource.KeyValue, options)
	if f.KeyValue == nil {
		f.KeyValue = &resource.KeyValueConfig{}
	}
	return f
}

// KeyValueLabels customizes the column headings for a KeyValue field.
func KeyValueLabels(keyLabel, valueLabel string) Option {
	return func(f *resource.Field) {
		if f.KeyValue == nil {
			f.KeyValue = &resource.KeyValueConfig{}
		}
		f.KeyValue.KeyLabel = keyLabel
		f.KeyValue.ValueLabel = valueLabel
	}
}

// KeyValuePlaceholders customizes the input placeholders for a KeyValue field.
func KeyValuePlaceholders(keyPlaceholder, valuePlaceholder string) Option {
	return func(f *resource.Field) {
		if f.KeyValue == nil {
			f.KeyValue = &resource.KeyValueConfig{}
		}
		f.KeyValue.KeyPlaceholder = keyPlaceholder
		f.KeyValue.ValuePlaceholder = valuePlaceholder
	}
}

// MaxPairs limits the number of entries in a KeyValue field.
func MaxPairs(limit int) Option {
	return func(f *resource.Field) {
		if f.KeyValue == nil {
			f.KeyValue = &resource.KeyValueConfig{}
		}
		f.KeyValue.MaxPairs = limit
	}
}

// KeyValueLimits sets per-key and per-value rune limits for a KeyValue field.
func KeyValueLimits(maxKeyLength, maxValueLength int) Option {
	return func(f *resource.Field) {
		if f.KeyValue == nil {
			f.KeyValue = &resource.KeyValueConfig{}
		}
		f.KeyValue.MaxKeyLength = maxKeyLength
		f.KeyValue.MaxValueLength = maxValueLength
	}
}
