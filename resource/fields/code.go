package fields

import "github.com/assurrussa/flint/resource"

// Code declares a source-code text field backed by a lazy-loaded editor chunk.
func Code(key, label string, options ...Option) resource.Field {
	f := field(key, label, resource.Code, options)
	if f.Code == nil {
		f.Code = &resource.CodeConfig{LineNumbers: true}
	}
	return f
}

// CodeLanguage sets the syntax highlighting hint (json, yaml, sql, go, ts, html, sh).
func CodeLanguage(language string) Option {
	return func(f *resource.Field) {
		if f.Code == nil {
			f.Code = &resource.CodeConfig{LineNumbers: true}
		}
		f.Code.Language = language
	}
}

// CodeLineNumbers controls whether line numbers are shown in the Code editor.
func CodeLineNumbers(show bool) Option {
	return func(f *resource.Field) {
		if f.Code == nil {
			f.Code = &resource.CodeConfig{}
		}
		f.Code.LineNumbers = show
	}
}

// CodeRows sets the visible row height for the Code editor.
func CodeRows(rows int) Option {
	return func(f *resource.Field) {
		if f.Code == nil {
			f.Code = &resource.CodeConfig{LineNumbers: true}
		}
		f.Code.Rows = rows
	}
}
