package fields

import "github.com/assurrussa/flint/resource"

// Badges displays a text field using the label and tone for its stored value.
// Tones are neutral, info, warning, success and danger.
func Badges(values map[string]resource.Badge) Option {
	return func(f *resource.Field) { f.Badges = resource.CloneBadges(values) }
}
