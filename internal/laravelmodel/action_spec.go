package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// RecordAction binds a typed action once the resource and its reactions are compiled.
type RecordAction[T any] interface {
	bindAction(s *store[T]) (boundAction[T], error)
}

type boundAction[T any] struct {
	info           resource.RecordActionInfo
	permission     string
	feature        string
	authorize      func(context.Context, T) error
	available      func(context.Context, T) string
	disabledLabels map[string]map[string]string
	choiceLoaders  map[string]func(context.Context, string) ([]resource.Choice, error)
	outputs        []binding
	prepare        func(values map[string]any, raw map[string]json.RawMessage) (preparedAction[T], error)
	prepareEffect  func(values map[string]any, raw map[string]json.RawMessage) (preparedEffectAction[T], error)
}

type (
	preparedAction[T any]         = func(context.Context, T) (map[string]any, error)
	preparedEffectAction[T any]   = func(context.Context, T) (resource.ActionEffect, error)
	actionHandler[T, I any]       = func(context.Context, T, I) (map[string]any, error)
	actionEffectHandler[T, I any] = func(context.Context, T, I) (resource.ActionEffect, error)
)

// ActionBuilder shares configuration between commands with and without input.
// H is the exact public callback type selected by the constructor.
type ActionBuilder[T, I, H any] struct {
	info           resource.RecordActionInfo
	permission     string
	permissionSet  bool
	feature        string
	authorize      func(context.Context, T) error
	available      func(context.Context, T) string
	disabledLabels map[string]map[string]string
	choiceLoaders  map[string]func(context.Context, string) ([]resource.Choice, error)
	writes         []string
	withForm       bool
	effectOnly     bool
	fields         []resource.Field
	choiceLabels   map[string]map[string]map[string]string
	rules          map[string]resource.FieldRules
	adapt          func(H) actionHandler[T, I]
	adaptEffect    func(H) actionEffectHandler[T, I]
	handler        actionHandler[T, I]
	effectHandler  actionEffectHandler[T, I]
}

// ActionSpec binds a handler that only takes a context and record.
type ActionSpec[T any] = ActionBuilder[T, struct{}, func(context.Context, T) (map[string]any, error)]

// FormActionSpec binds a handler that also receives the decoded parameter struct.
type FormActionSpec[T, I any] = ActionBuilder[T, I, actionHandler[T, I]]

// EffectActionSpec binds a side-effect handler that does not write model columns.
type EffectActionSpec[T any] = ActionBuilder[T, struct{}, func(context.Context, T) (resource.ActionEffect, error)]

// FormEffectActionSpec binds a side-effect handler with a typed input modal.
type FormEffectActionSpec[T, I any] = ActionBuilder[T, I, actionEffectHandler[T, I]]

// Action creates an action without user-supplied fields.
func Action[T any](key, label string) ActionSpec[T] {
	return ActionSpec[T]{
		info: resource.RecordActionInfo{Key: key, Label: label},
		adapt: func(fn func(context.Context, T) (map[string]any, error)) actionHandler[T, struct{}] {
			if fn == nil {
				return nil
			}
			return func(ctx context.Context, row T, _ struct{}) (map[string]any, error) { return fn(ctx, row) }
		},
	}
}

// FormAction creates an action parameterized by a plain input struct.
func FormAction[T, I any](key, label string) FormActionSpec[T, I] {
	return FormActionSpec[T, I]{
		info: resource.RecordActionInfo{Key: key, Label: label}, withForm: true,
		adapt: func(fn actionHandler[T, I]) actionHandler[T, I] { return fn },
	}
}

// EffectAction creates a side-effect action without user-supplied fields.
func EffectAction[T any](key, label string) EffectActionSpec[T] {
	return EffectActionSpec[T]{
		info:       resource.RecordActionInfo{Key: key, Label: label, SideEffectOnly: true},
		effectOnly: true,
		adaptEffect: func(fn func(context.Context, T) (resource.ActionEffect, error)) actionEffectHandler[T, struct{}] {
			if fn == nil {
				return nil
			}
			return func(ctx context.Context, row T, _ struct{}) (resource.ActionEffect, error) { return fn(ctx, row) }
		},
	}
}

// FormEffectAction creates a side-effect action with a typed input modal.
func FormEffectAction[T, I any](key, label string) FormEffectActionSpec[T, I] {
	return FormEffectActionSpec[T, I]{
		info:        resource.RecordActionInfo{Key: key, Label: label, SideEffectOnly: true},
		withForm:    true,
		effectOnly:  true,
		adaptEffect: func(fn actionEffectHandler[T, I]) actionEffectHandler[T, I] { return fn },
	}
}

// Tooltip adds plain text guidance to permitted action controls.
func (a ActionBuilder[T, I, H]) Tooltip(text string) ActionBuilder[T, I, H] {
	a.info.Tooltip = text
	return a
}

// Primary places this action directly in each authorized row. Only one
// record action per resource may be primary. Confirmation and checks still apply.
func (a ActionBuilder[T, I, H]) Primary() ActionBuilder[T, I, H] {
	a.info.Primary = true
	return a
}

// Icon sets the name of an icon in the panel's icon set.
func (a ActionBuilder[T, I, H]) Icon(name string) ActionBuilder[T, I, H] {
	a.info.Icon = name
	return a
}

// Labels provides localized action names.
func (a ActionBuilder[T, I, H]) Labels(labels map[string]string) ActionBuilder[T, I, H] {
	a.info.Labels = maps.Clone(labels)
	return a
}

// Danger gives a destructive command its warning style.
func (a ActionBuilder[T, I, H]) Danger() ActionBuilder[T, I, H] {
	a.info.Danger = true
	return a
}

// Confirm asks for confirmation in the same dialog as the form, if present.
func (a ActionBuilder[T, I, H]) Confirm(message string) ActionBuilder[T, I, H] {
	a.info.Confirm = message
	return a
}

// ConfirmLabels provides localized confirmation prompts.
func (a ActionBuilder[T, I, H]) ConfirmLabels(labels map[string]string) ActionBuilder[T, I, H] {
	a.info.ConfirmLabels = maps.Clone(labels)
	return a
}

// Authorize requires a policy granting this action on a specific record.
func (a ActionBuilder[T, I, H]) Authorize(check func(context.Context, T) error) ActionBuilder[T, I, H] {
	a.authorize = check
	return a
}

// Available returns a public reason when a permitted action cannot run in
// the current state. The empty string means available.
func (a ActionBuilder[T, I, H]) Available(check func(context.Context, T) string) ActionBuilder[T, I, H] {
	a.available = check
	return a
}

// DisabledLabels translates public reasons returned by Available, keyed by reason.
func (a ActionBuilder[T, I, H]) DisabledLabels(labels map[string]map[string]string) ActionBuilder[T, I, H] {
	a.disabledLabels = copyActionLabels(labels)
	return a
}

// ChoiceLabels translates a select field's options, keyed by value and then language.
func (a ActionBuilder[T, I, H]) ChoiceLabels(field string, labels map[string]map[string]string) ActionBuilder[T, I, H] {
	a.choiceLabels = maps.Clone(a.choiceLabels)
	if a.choiceLabels == nil {
		a.choiceLabels = make(map[string]map[string]map[string]string)
	}
	a.choiceLabels[field] = copyActionLabels(labels)
	return a
}

func copyActionLabels(labels map[string]map[string]string) map[string]map[string]string {
	result := make(map[string]map[string]string, len(labels))
	for key, translated := range labels {
		result[key] = maps.Clone(translated)
	}
	return result
}

// Permission requires this registered role permission in addition to the action policy.
func (a ActionBuilder[T, I, H]) Permission(key string) ActionBuilder[T, I, H] {
	a.permission = key
	a.permissionSet = true
	return a
}

// Feature gates this record action behind a registered go.laravel.com/feature flag.
// When the flag is inactive, the action is hidden from rows and rejected with ErrNotFound.
func (a ActionBuilder[T, I, H]) Feature(name string) ActionBuilder[T, I, H] {
	a.feature = name
	return a
}

// Writes limits the handler's result to the specified public scalar fields.
func (a ActionBuilder[T, I, H]) Writes(keys ...string) ActionBuilder[T, I, H] {
	a.writes = slices.Clone(keys)
	return a
}

// AllowBulk enables atomic execution for the selection using one input.
func (a ActionBuilder[T, I, H]) AllowBulk() ActionBuilder[T, I, H] {
	a.info.Bulk = true
	return a
}

// Fields declares the form's own writable inputs, independent of the resource fields.
func (a ActionBuilder[T, I, H]) Fields(fields ...resource.Field) ActionBuilder[T, I, H] {
	a.fields = slices.Clone(fields)
	for i, f := range a.fields {
		a.fields[i].Labels = maps.Clone(f.Labels)
		a.fields[i].Badges = resource.CloneBadges(f.Badges)
		a.fields[i].Options = slices.Clone(f.Options)
		if f.Initial != nil {
			initial := *f.Initial
			if values, ok := initial.Value.([]string); ok {
				initial.Value = slices.Clone(values)
			}
			a.fields[i].Initial = &initial
		}
	}
	return a
}

// Rules sets conditions on action form inputs.
func (a ActionBuilder[T, I, H]) Rules(rules map[string]resource.FieldRules) ActionBuilder[T, I, H] {
	a.rules = copyActionRules(rules)
	return a
}

// ChoiceLoader registers a server-side search/options callback for a
// DynamicSelect field inside a FormAction modal.
func (a ActionBuilder[T, I, H]) ChoiceLoader(
	field string, load func(context.Context, string) ([]resource.Choice, error),
) ActionBuilder[T, I, H] {
	a.choiceLoaders = maps.Clone(a.choiceLoaders)
	if a.choiceLoaders == nil {
		a.choiceLoaders = make(map[string]func(context.Context, string) ([]resource.Choice, error))
	}
	a.choiceLoaders[field] = load
	return a
}

// Handle supplies the side-effect-free callback that computes the changes
// under the record lock (or the effect callback for EffectAction/FormEffectAction).
func (a ActionBuilder[T, I, H]) Handle(handler H) ActionBuilder[T, I, H] {
	if a.adaptEffect != nil {
		a.effectHandler = a.adaptEffect(handler)
		return a
	}
	if a.adapt != nil {
		a.handler = a.adapt(handler)
	}
	return a
}

// Effect marks this action as a side-effect action that does not write scalar
// model columns and returns a structured [resource.ActionEffect] (notice, local
// redirect, download, or background operation ID). It is mutually exclusive
// with Writes and Handle and never runs during dry-run proposal previews.
func (a ActionBuilder[T, I, H]) Effect(fn func(context.Context, T, I) (resource.ActionEffect, error)) ActionBuilder[T, I, H] {
	a.effectOnly = true
	a.info.SideEffectOnly = true
	a.effectHandler = fn
	return a
}

func (a ActionBuilder[T, I, H]) bindAction(s *store[T]) (boundAction[T], error) {
	var bound boundAction[T]
	if !resourceKey.MatchString(a.info.Key) || strings.TrimSpace(a.info.Label) == "" || a.authorize == nil {
		return bound, fmt.Errorf("action %q requires a valid key, label and policy", a.info.Key)
	}
	if a.effectOnly {
		if a.effectHandler == nil {
			return bound, fmt.Errorf("action %q requires an effect handler", a.info.Key)
		}
		if a.handler != nil || len(a.writes) > 0 {
			return bound, fmt.Errorf("action %q cannot combine Effect with Handle or Writes", a.info.Key)
		}
		a.info.SideEffectOnly = true
	} else if a.handler == nil {
		return bound, fmt.Errorf("action %q requires a valid key, label, policy and handler", a.info.Key)
	}
	if a.permissionSet && !rbac.ValidPermission(a.permission) {
		return bound, fmt.Errorf("invalid action permission %q", a.permission)
	}
	if a.info.Icon != "" && !resourceKey.MatchString(a.info.Icon) {
		return bound, fmt.Errorf("invalid action icon %q", a.info.Icon)
	}
	if (a.info.Confirm != "" || len(a.info.ConfirmLabels) != 0) && strings.TrimSpace(a.info.Confirm) == "" {
		return bound, errors.New("missing confirmation prompt")
	}
	var outputs []binding
	if !a.effectOnly {
		var err error
		outputs, err = s.actionOutputs(a.writes)
		if err != nil {
			return bound, err
		}
	}
	input, dynamicKeys, err := compileActionInput[I](a.withForm, a.fields, a.rules, a.choiceLoaders)
	if err != nil {
		return bound, err
	}
	if err := input.checkActionLabels(a.choiceLabels); err != nil {
		return bound, err
	}
	bound = boundAction[T]{
		info: a.info, permission: a.permission, feature: a.feature, authorize: a.authorize, available: a.available,
		disabledLabels: a.disabledLabels, choiceLoaders: maps.Clone(a.choiceLoaders), outputs: outputs,
	}
	if a.effectOnly {
		bound.prepareEffect = actionEffectPreparer(input, a.effectHandler)
	} else {
		bound.prepare = actionPreparer(input, a.handler)
	}
	if a.withForm {
		bound.info.Form = input.actionForm(a.choiceLabels, dynamicKeys)
	}
	return bound, nil
}
