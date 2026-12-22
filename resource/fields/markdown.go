package fields

import "github.com/assurrussa/flint/resource"

// Markdown declares a Markdown text field backed by a lazy-loaded split editor
// and safe AST preview (never executing raw HTML or scripts).
func Markdown(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Markdown, options)
}
