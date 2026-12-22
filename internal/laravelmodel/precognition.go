package laravelmodel

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/assurrussa/flint/resource"
)

// Precognitive resolves the authorized model and the writer used by its validation rules.
type Precognitive interface {
	PrecognitionContext(ctx context.Context, op resource.Operation, id string) (context.Context, error)
	PrecognitionFieldContext(ctx context.Context, op resource.Operation, id, fieldKey string) (context.Context, error)
}

func (s *store[T]) PrecognitionContext(ctx context.Context, op resource.Operation, id string) (context.Context, error) {
	return s.PrecognitionFieldContext(ctx, op, id, "")
}

func (s *store[T]) PrecognitionFieldContext(
	ctx context.Context, op resource.Operation, id, fieldKey string,
) (context.Context, error) {
	// Keep the policy on the calling panel's connection. Only the validation
	// queries (e.g. Exists) should follow the form onto its business writer.
	var row *T
	switch op {
	case resource.Create:
		if err := s.Authorize(ctx, op); err != nil {
			return nil, err
		}
	case resource.Update:
		found, err := s.find(ctx, id, false)
		if err != nil {
			return nil, err
		}
		if err := s.authorize(ctx, op, &found); err != nil {
			return nil, err
		}
		row = &found
	default:
		return nil, resource.ErrForbidden
	}
	if fieldKey != "" {
		f, ok := s.fieldByKey(fieldKey)
		if !ok {
			return nil, resource.ErrNotFound
		}
		fp, err := s.effectiveFieldPolicy(ctx, row)
		if err != nil {
			return nil, err
		}
		if !fp.canWrite(f, op) {
			return nil, resource.ErrForbidden
		}
	}
	return s.formContext(ctx)
}

// LiveText is the small request DTO shared by the live and final checks.
// A client cannot pass other model fields, relationships or stored file keys.
type LiveText struct {
	Value string `json:"value"`
}

func (v *LiveText) RulesFor(field resource.Field) validation.FieldRules {
	return rule.Field(&v.Value, field.LiveRules...).Label(field.Label)
}

func bindPrecognition[T any](fields []binding, options *Options[T], presentation resource.Presentation) error {
	var live []binding
	for i, b := range fields {
		f := b.field
		_, conditional := presentation.Rules[f.Key]
		if f.MaxLength > 0 && b.typ.Kind() == reflect.String && len(b.index) == 1 && !b.relation &&
			f.Read && (f.Create || f.Update) && !conditional {
			f.Precognitive = true
			f.LiveRules = append(slices.Clone(f.LiveRules), rule.Max(f.MaxLength))
			fields[i].field.Precognitive = true
		}
		if !f.Precognitive {
			continue
		}
		if (f.Kind != resource.Text && f.Kind != resource.Textarea) || b.typ.Kind() != reflect.String ||
			len(b.index) != 1 || b.relation || f.Upload != nil || !f.Read || (!f.Create && !f.Update) || conditional {
			return fmt.Errorf("field %q: Precognition requires a readable, editable plain string", f.Key)
		}
		rules := slices.Clone(f.LiveRules)
		if f.Required {
			rules = append([]validation.Rule{rule.Required}, rules...)
		}
		if len(rules) == 0 || slices.ContainsFunc(rules, func(r validation.Rule) bool { return r == nil }) {
			return fmt.Errorf("field %q: Precognition requires validation rules", f.Key)
		}
		fields[i].field.LiveRules = rules
		// The common decoder already enforces MaxLength on submitted fields.
		// Do not reject unrelated patches to records predating a new limit.
		if b.field.Precognitive {
			if b.field.Required {
				b.field.LiveRules = append([]validation.Rule{rule.Required}, b.field.LiveRules...)
			}
			live = append(live, b)
		}
	}
	if len(live) != 0 {
		options.ValidateCreate = withLiveRules(live, resource.Create, options.ValidateCreate)
		options.ValidateUpdate = withLiveRules(live, resource.Update, options.ValidateUpdate)
	}
	return nil
}

func withLiveRules[T any](
	fields []binding, op resource.Operation, next func(context.Context, T) (validation.Errors, error),
) func(context.Context, T) (validation.Errors, error) {
	return func(ctx context.Context, row T) (validation.Errors, error) {
		fp := resolvedFieldPolicyFrom(ctx)
		var problems validation.Errors
		for _, b := range fields {
			if !fp.canWrite(b.field, op) {
				continue
			}
			input := LiveText{Value: reflect.ValueOf(row).FieldByIndex(b.index).String()}
			failed, err := validation.Validate(ctx, &input, input.RulesFor(b.field))
			if err != nil {
				return nil, err
			}
			for _, message := range failed.Messages("value") {
				problems.Add(b.field.Key, message)
			}
		}
		if next == nil || len(problems) > 0 {
			return problems, nil
		}
		return next(ctx, row)
	}
}
