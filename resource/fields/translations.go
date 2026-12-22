package fields

import (
	"slices"

	"github.com/assurrussa/flint/resource"
)

// Translatable enables separate text values using the host's column mapping.
func Translatable() Option {
	return func(f *resource.Field) {
		if f.Translation == nil {
			f.Translation = &resource.Translation{}
		}
	}
}

// FallbackLocale displays another language as a hint when a translation is missing.
func FallbackLocale(locale string) Option {
	return func(f *resource.Field) { f.Translation = &resource.Translation{Fallback: locale} }
}

// ShowMissing explicitly identifies absent translations.
func ShowMissing() Option {
	return func(f *resource.Field) { f.Translation = &resource.Translation{} }
}

// RequiredLocales requires a nonblank value in each listed language.
func RequiredLocales(locales ...string) Option {
	return func(f *resource.Field) { f.Translation = &resource.Translation{Required: slices.Clone(locales)} }
}
