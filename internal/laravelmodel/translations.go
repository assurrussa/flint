package laravelmodel

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

var contentLocale = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Compile translations into ordinary, independently addressable bindings.
// They go through the same policy, revision check, validation and transaction.
// No persisted fallback and no implicit mutation of other locales.
func translationFields[T any](def resource.Definition[T], cfg *resource.TranslationColumns) ([]resource.Field, error) {
	if cfg == nil {
		return def.Fields, nil
	}
	if len(cfg.Locales) < 2 || cfg.Column == nil {
		return nil, errors.New("translations require a column mapping and at least two locales")
	}
	suffixes := make(map[string]string)
	for i, locale := range cfg.Locales {
		if !contentLocale.MatchString(locale) || slices.Contains(cfg.Locales[:i], locale) {
			return nil, fmt.Errorf("invalid or duplicate content locale %q", locale)
		}
		if i != 0 {
			suffixes[locale] = "_" + strings.ToLower(strings.ReplaceAll(locale, "-", "_"))
		}
	}
	out := make([]resource.Field, 0, len(def.Fields))
	for _, base := range def.Fields {
		spec := base.Translation
		if spec == nil {
			out = append(out, base)
			continue
		}
		if err := validateTranslation(def, cfg, base); err != nil {
			return nil, err
		}
		base.Translation = nil
		base.Required = base.Required || slices.Contains(spec.Required, cfg.Locales[0])
		out = append(out, base)
		for _, locale := range cfg.Locales[1:] {
			col := cfg.Column(base.Key, locale)
			if col == "" {
				return nil, fmt.Errorf("field %q: missing column for %q", base.Key, locale)
			}
			suffix := " (" + strings.ToUpper(locale) + ")"
			labels := maps.Clone(base.Labels)
			for lang, label := range labels {
				labels[lang] = label + suffix
			}
			input := &resource.TranslationInput{Locale: locale, Source: base.Key, SourceLocale: cfg.Locales[0]}
			if spec.Fallback != "" && spec.Fallback != locale {
				input.FallbackLocale = spec.Fallback
				input.Fallback = base.Key + suffixes[spec.Fallback]
			}
			out = append(out, resource.Field{
				Key: base.Key + suffixes[locale], Column: col, Kind: base.Kind, Label: base.Label + suffix, Labels: labels,
				Read: base.Read, Create: base.Create, Update: base.Update, HideOnIndex: true, HideOnDetail: true,
				Required: slices.Contains(spec.Required, locale), MaxLength: base.MaxLength, StrictLimit: base.StrictLimit,
				Counter: base.Counter, Tooltip: base.Tooltip, TranslationInput: input,
			})
		}
	}
	return out, nil
}

func validateTranslation[T any](def resource.Definition[T], cfg *resource.TranslationColumns, base resource.Field) error {
	spec := base.Translation
	_, conditional := def.Presentation.Rules[base.Key]
	if !base.Read || (base.Kind != resource.Text && base.Kind != resource.Textarea) ||
		base.Component != "" || base.Slug != nil || base.Upload != nil || conditional {
		return fmt.Errorf("field %q: translations require an unconditional readable text field", base.Key)
	}
	for _, locale := range spec.Required {
		if !slices.Contains(cfg.Locales, locale) {
			return fmt.Errorf("field %q: unknown required locale %q", base.Key, locale)
		}
	}
	if spec.Fallback != "" && !slices.Contains(cfg.Locales, spec.Fallback) {
		return fmt.Errorf("field %q: unknown fallback %q", base.Key, spec.Fallback)
	}
	return nil
}
