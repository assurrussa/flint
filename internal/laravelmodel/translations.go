package laravelmodel

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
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
		if !contentLocale.MatchString(locale) || slices.ContainsFunc(cfg.Locales[:i], func(tag string) bool {
			return strings.EqualFold(locale, tag)
		}) {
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
		inputFor := func(locale string) *resource.TranslationInput {
			input := &resource.TranslationInput{Locale: locale, Source: base.Key, SourceLocale: cfg.Locales[0]}
			if spec.Fallback != "" && spec.Fallback != locale {
				input.FallbackLocale = spec.Fallback
				input.Fallback = base.Key + suffixes[spec.Fallback]
			}
			return input
		}
		base.TranslationInput = inputFor(cfg.Locales[0])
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
			out = append(out, resource.Field{
				Key: base.Key + suffixes[locale], Column: col, Kind: base.Kind, Label: base.Label + suffix, Labels: labels,
				Read: base.Read, Create: base.Create, Update: base.Update, HideOnIndex: true, HideOnDetail: true,
				Required: slices.Contains(spec.Required, locale), MaxLength: base.MaxLength, StrictLimit: base.StrictLimit,
				Counter: base.Counter, Tooltip: base.Tooltip, TranslationInput: inputFor(locale),
			})
		}
	}
	return out, nil
}

// BrowserVisibility keeps translations inside their source column. Additional
// bindings stay hidden as independent fields in exports, MCP and other readers.
func BrowserVisibility(fields []resource.Field, field *resource.Field) (index, detail bool) {
	if !field.Read {
		return false, false
	}
	if input := field.TranslationInput; input != nil && input.Source != field.Key {
		for i := range fields {
			source := &fields[i]
			if source.Key == input.Source && source.Read && source.TranslationInput != nil &&
				source.TranslationInput.Source == source.Key && source.TranslationInput.Locale == input.SourceLocale {
				return !source.HideOnIndex, !source.HideOnDetail
			}
		}
		return false, false
	}
	return !field.HideOnIndex, !field.HideOnDetail
}

// A full edit sends only changed fields. Check the resulting row as well,
// including existing records that predate a required translation. Independent
// section patches retain their own scope and the host's validation rules.
func (s *store[T]) checkRequiredTranslations(row T) error {
	if s.options.Translations == nil {
		return nil
	}
	var problems map[string]fieldProblem
	for i := range s.fields {
		b := &s.fields[i]
		if !b.field.Update || !b.field.Required || b.field.TranslationInput == nil {
			continue
		}
		value, err := reflect.ValueOf(row).FieldByIndexErr(b.index)
		if err != nil || !reflect.Indirect(value).IsValid() || blankString(value) {
			if problems == nil {
				problems = make(map[string]fieldProblem)
			}
			problems[b.field.Key] = requiredFieldProblem()
		}
	}
	if len(problems) != 0 {
		return codedValidation(problems)
	}
	return nil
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
