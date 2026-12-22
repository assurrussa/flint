package fields

import "github.com/assurrussa/flint/resource"

// LimitMode controls editing only. Both modes reject overlong writes.
type LimitMode uint8

const (
	SoftLimit LimitMode = iota
	StrictLimit
)

// Placeholder describes empty input without replacing its label.
func Placeholder(text string) Option {
	return func(f *resource.Field) { f.Placeholder = text }
}

// MaxLength counts Unicode code points, including spaces.
func MaxLength(n int, mode LimitMode) Option {
	return func(f *resource.Field) {
		f.MaxLength, f.StrictLimit = n, mode == StrictLimit
		if n <= 0 || mode > StrictLimit {
			f.MaxLength = -1
		}
	}
}

// Counter shows the current length and the configured maximum.
func Counter() Option {
	return func(f *resource.Field) { f.Counter = true }
}

// Tooltip adds plain text help for a field.
func Tooltip(text string) Option {
	return func(f *resource.Field) { f.Tooltip = text }
}

// TooltipUsing returns public display text for an authorized row. Only return
// information the reader of this field may see.
func TooltipUsing[T any](format func(T) string) Option {
	return func(f *resource.Field) { f.ListTooltip = format }
}
