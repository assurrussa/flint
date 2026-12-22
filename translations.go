package flint

import (
	"slices"

	"github.com/assurrussa/flint/resource"
)

// Translations maps each additional language to an explicit Laravel model
// column. The first locale uses the existing field and its normal column.
func Translations(column func(field, locale string) string, locales ...string) *resource.TranslationColumns {
	return &resource.TranslationColumns{Column: column, Locales: slices.Clone(locales)}
}
