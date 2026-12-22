package laravelmodel

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

type slugPlan struct {
	target  binding
	sources []binding
}

func cloneSlug(settings *resource.SlugOptions) *resource.SlugOptions {
	if settings == nil {
		return nil
	}
	cloned := *settings
	cloned.Sources = slices.Clone(settings.Sources)
	return &cloned
}

func compileSlugs(fields []binding, presentation *resource.Presentation) ([]slugPlan, error) {
	var plans []slugPlan
	for _, b := range fields {
		opts := b.field.Slug
		if opts == nil {
			continue
		}
		if !reactiveScalar(b) || !b.readablePrimitive() || b.field.Kind != resource.Text ||
			!b.field.Create && !b.field.Update || len(opts.Sources) == 0 {
			return nil, fmt.Errorf("slug %q requires an editable text field and at least one source", b.field.Key)
		}
		if presentation != nil {
			rule := presentation.Rules[b.field.Key]
			if rule.VisibleWhen != nil || rule.EditableWhen != nil {
				return nil, fmt.Errorf("slug %q cannot be conditionally hidden or disabled", b.field.Key)
			}
		}
		if p := opts.Prefix; p != "" && (!strings.HasPrefix(p, "/") || !strings.HasSuffix(p, "/") ||
			strings.Contains(p, "//") || strings.ContainsAny(p, "\\?#\r\n\t")) {
			return nil, fmt.Errorf("slug %q requires a local path prefix ending in /", b.field.Key)
		}
		plan := slugPlan{target: b}
		for i, key := range opts.Sources {
			index := slices.IndexFunc(fields, func(f binding) bool { return f.field.Key == key })
			if index < 0 || slices.Contains(opts.Sources[:i], key) || !slugSource(fields[index], b, presentation) {
				return nil, fmt.Errorf("invalid or duplicate source %q for slug %q", key, b.field.Key)
			}
			plan.sources = append(plan.sources, fields[index])
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func slugSource(b, target binding, presentation *resource.Presentation) bool {
	f := b.field
	if presentation != nil {
		rule := presentation.Rules[f.Key]
		if rule.VisibleWhen != nil || rule.EditableWhen != nil {
			return false
		}
	}
	return reactiveScalar(b) && b.readablePrimitive() && f.Slug == nil && f.Column != target.field.Column &&
		(f.Kind == resource.Text || f.Kind == resource.Integer) && !f.HideOnDetail && (f.Create || f.Update || !f.HideOnIndex)
}

// Use the same authorized draft as other previews. A blank numeric driver
// on create must not become a suggestion of "0".
func slugSuggestionsFor(
	plans []slugPlan, op resource.Operation, row reflect.Value, inputs map[string]json.RawMessage, fp resolvedFieldPolicy,
) map[string]map[string]string {
	out := make(map[string]map[string]string, len(plans))
	for _, plan := range plans {
		if !fp.canWrite(plan.target.field, op) {
			continue
		}
		choices := make(map[string]string, len(plan.sources))
		for _, b := range plan.sources {
			if !fp.canRead(b.field) {
				continue
			}
			raw, ok := inputs[b.field.Key]
			if !ok && op == resource.Create || ok && (string(raw) == "null" || string(raw) == `""`) {
				continue
			}
			value := row.FieldByIndex(b.index)
			choices[b.field.Key] = plan.target.field.Slug.Suggest(importScalar(value))
		}
		out[plan.target.field.Key] = choices
	}
	return out
}

func (p slugPlan) firstSuggestion(value func(binding) string) string {
	for _, b := range p.sources {
		if text := p.target.field.Slug.Suggest(value(b)); text != "" {
			return text
		}
	}
	return ""
}

func supplySlugsFor(plans []slugPlan, values map[string]json.RawMessage, allowed []string, fp resolvedFieldPolicy) error {
	for _, p := range plans {
		f := p.target.field
		// A deliberate clear must survive submission, even if the user
		// edited the source again. Only an omitted field asks for a default.
		if _, supplied := values[f.Key]; !fp.canCreate(f) || supplied || allowed != nil && !slices.Contains(allowed, f.Key) {
			continue
		}
		text := p.firstSuggestion(func(b binding) string {
			value, ok := values[b.field.Key]
			if !ok || !fp.canCreate(b.field) {
				return ""
			}
			v, problem := b.decode(value, true, resource.Create)
			if problem.code != "" {
				return ""
			}
			return importScalar(reflect.ValueOf(v))
		})
		if text != "" {
			encoded, err := json.Marshal(text)
			if err != nil {
				return err
			}
			values[f.Key] = encoded
		}
	}
	return nil
}
