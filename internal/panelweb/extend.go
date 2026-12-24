package panelweb

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modelscope"
	"github.com/assurrussa/flint/resource"
)

// ResourceExtension describes a type-safe, fail-closed extension to a registered resource.
type ResourceExtension[T any] struct {
	Fields           []resource.Field
	Filters          []crud.Option[T]
	Relations        []laravelmodel.Relation[T]
	RelationManagers []laravelmodel.RelationManager[T]
	Repeaters        []laravelmodel.Group[T]
	Reactive         []laravelmodel.Reaction[T]
	Actions          []laravelmodel.RecordAction[T]
	BulkUpdates      []resource.BulkUpdate
	BatchEdit        []string

	// Layout modifications applied to the resource's presentation tabs and sections.
	AddTabs      []resource.FormTab
	AddSections  map[string][]resource.FormSection
	AppendFields map[string][]string

	// Fail-closed hooks composed with the base resource policy and lifecycle.
	// NarrowScope runs in its own AND group after the base Scope and can only restrict rows.
	NarrowScope func(context.Context, *model.Builder[T]) *model.Builder[T]
	// AuthorizeAdd runs after the base Authorize; an operation is permitted only when both return nil.
	AuthorizeAdd func(context.Context, resource.Operation, *T) error
	// NarrowFields runs after the base AuthorizeFields and intersects both policies.
	NarrowFields func(context.Context) (resource.FieldPolicy, error)
	// NarrowRecordFields runs after the base AuthorizeRecordFields and intersects both policies.
	NarrowRecordFields func(context.Context, T) (resource.FieldPolicy, error)
	ValidateCreate     func(context.Context, T) (validation.Errors, error)
	ValidateUpdate     func(context.Context, T) (validation.Errors, error)
	AfterWrite         func(context.Context, resource.Operation, T) error
}

type resourceDraft[T any] struct {
	definition resource.Definition[T]
	options    laravelmodel.Options[T]
}

// ExtendResource creates a patch for the registered resource key.
// By default startup fails if key is not registered; call Optional on the returned patch to allow absence.
func ExtendResource[T any](key string, configure func(*ResourceExtension[T])) ResourcePatch {
	return NewResourcePatch(key, reflect.TypeFor[T](), func(raw any) error {
		if configure == nil {
			return fmt.Errorf("resource %q: extension callback is nil", key)
		}
		draft, ok := raw.(*resourceDraft[T])
		if !ok || draft == nil {
			return fmt.Errorf("resource %q: extension target does not match %v", key, reflect.TypeFor[T]())
		}
		var ext ResourceExtension[T]
		configure(&ext)
		return applyResourceExtension(draft, ext)
	})
}

func cloneResourceDraft[T any](definition resource.Definition[T], options laravelmodel.Options[T]) resourceDraft[T] {
	definition.Titles = maps.Clone(definition.Titles)
	if cloned := laravelmodel.ClonePresentation(&definition.Presentation); cloned != nil {
		definition.Presentation = *cloned
	} else {
		definition.Presentation = resource.Presentation{}
	}
	definition.BulkUpdates = cloneBulkUpdates(definition.BulkUpdates)
	definition.BatchEdit = slices.Clone(definition.BatchEdit)
	definition.Fields = cloneFields(definition.Fields)
	definition.OverflowActions = slices.Clone(definition.OverflowActions)

	options.Filters = slices.Clone(options.Filters)
	options.DefaultFilters = maps.Clone(options.DefaultFilters)
	options.Relations = slices.Clone(options.Relations)
	options.RelationManagers = slices.Clone(options.RelationManagers)
	options.Reactive = slices.Clone(options.Reactive)
	options.Actions = slices.Clone(options.Actions)
	options.Repeaters = slices.Clone(options.Repeaters)

	return resourceDraft[T]{definition: definition, options: options}
}

func cloneFields(fields []resource.Field) []resource.Field {
	cloned := slices.Clone(fields)
	for i, field := range cloned {
		cloned[i].Badges = resource.CloneBadges(field.Badges)
		if field.UploadProfile != nil {
			name := *field.UploadProfile
			cloned[i].UploadProfile = &name
		}
		cloned[i].Labels = maps.Clone(field.Labels)
		cloned[i].Options = slices.Clone(field.Options)
		cloned[i].Tree = resource.CloneTree(field.Tree)
		cloned[i].Gallery = resource.CloneGalleryUpload(field.Gallery)
		cloned[i].ToggleFilter.Labels = maps.Clone(field.ToggleFilter.Labels)
	}
	return cloned
}

func cloneBulkUpdates(updates []resource.BulkUpdate) []resource.BulkUpdate {
	cloned := slices.Clone(updates)
	for i := range cloned {
		cloned[i].Labels = maps.Clone(cloned[i].Labels)
		cloned[i].Values = maps.Clone(cloned[i].Values)
	}
	return cloned
}

func applyResourceExtension[T any](draft *resourceDraft[T], ext ResourceExtension[T]) error {
	draft.definition.Fields = append(draft.definition.Fields, cloneFields(ext.Fields)...)
	draft.definition.BulkUpdates = append(draft.definition.BulkUpdates, cloneBulkUpdates(ext.BulkUpdates)...)
	draft.definition.BatchEdit = append(draft.definition.BatchEdit, ext.BatchEdit...)

	draft.options.Filters = append(draft.options.Filters, ext.Filters...)
	draft.options.Relations = append(draft.options.Relations, ext.Relations...)
	draft.options.RelationManagers = append(draft.options.RelationManagers, ext.RelationManagers...)
	draft.options.Repeaters = append(draft.options.Repeaters, ext.Repeaters...)
	draft.options.Reactive = append(draft.options.Reactive, ext.Reactive...)
	draft.options.Actions = append(draft.options.Actions, ext.Actions...)

	err := applyPresentationExtension(
		&draft.definition.Presentation, ext.AddTabs, ext.AddSections, ext.AppendFields,
	)
	if err != nil {
		return fmt.Errorf("resource %q: %w", draft.definition.Key, err)
	}

	chainResourceHooks(&draft.options, ext)
	return nil
}

func chainResourceHooks[T any](opts *laravelmodel.Options[T], ext ResourceExtension[T]) {
	// Leave missing base policies unset so resource compilation rejects them.
	if ext.NarrowScope != nil && opts.Scope != nil {
		prev := opts.Scope
		narrow := ext.NarrowScope
		opts.Scope = func(ctx context.Context, query *model.Builder[T]) *model.Builder[T] {
			query = modelscope.Apply(ctx, query, prev)
			return modelscope.Apply(ctx, query, narrow)
		}
	}
	if ext.AuthorizeAdd != nil && opts.Authorize != nil {
		prev := opts.Authorize
		add := ext.AuthorizeAdd
		opts.Authorize = func(ctx context.Context, op resource.Operation, record *T) error {
			if err := prev(ctx, op, record); err != nil {
				return err
			}
			return add(ctx, op, record)
		}
	}
	chainFieldPolicies(opts, ext)
	opts.ValidateCreate = chainResourceValidator(opts.ValidateCreate, ext.ValidateCreate)
	opts.ValidateUpdate = chainResourceValidator(opts.ValidateUpdate, ext.ValidateUpdate)
	if ext.AfterWrite != nil {
		prev := opts.AfterWrite
		after := ext.AfterWrite
		opts.AfterWrite = func(ctx context.Context, op resource.Operation, record T) error {
			if prev != nil {
				if err := prev(ctx, op, record); err != nil {
					return err
				}
			}
			return after(ctx, op, record)
		}
	}
}

func chainFieldPolicies[T any](opts *laravelmodel.Options[T], ext ResourceExtension[T]) {
	if ext.NarrowFields != nil {
		prev := opts.AuthorizeFields
		narrow := ext.NarrowFields
		opts.AuthorizeFields = func(ctx context.Context) (resource.FieldPolicy, error) {
			next, err := narrow(ctx)
			if err != nil {
				return resource.NoFields(), err
			}
			if prev == nil {
				return next, nil
			}
			base, err := prev(ctx)
			if err != nil {
				return resource.NoFields(), err
			}
			return base.Intersect(next), nil
		}
	}
	if ext.NarrowRecordFields != nil {
		prev := opts.AuthorizeRecordFields
		narrow := ext.NarrowRecordFields
		opts.AuthorizeRecordFields = func(ctx context.Context, record T) (resource.FieldPolicy, error) {
			next, err := narrow(ctx, record)
			if err != nil {
				return resource.NoFields(), err
			}
			if prev == nil {
				return next, nil
			}
			base, err := prev(ctx, record)
			if err != nil {
				return resource.NoFields(), err
			}
			return base.Intersect(next), nil
		}
	}
}

func chainResourceValidator[T any](
	prev, next func(context.Context, T) (validation.Errors, error),
) func(context.Context, T) (validation.Errors, error) {
	if next == nil {
		return prev
	}
	if prev == nil {
		return next
	}
	return func(ctx context.Context, record T) (validation.Errors, error) {
		first, err := prev(ctx, record)
		if err != nil {
			return nil, err
		}
		second, err := next(ctx, record)
		if err != nil {
			return nil, err
		}
		if len(first) == 0 {
			return second, nil
		}
		if len(second) == 0 {
			return first, nil
		}
		merged := make(validation.Errors, 0, len(first)+len(second))
		merged = append(merged, first...)
		merged = append(merged, second...)
		return merged, nil
	}
}

func applyPresentationExtension(
	p *resource.Presentation,
	addTabs []resource.FormTab,
	addSections map[string][]resource.FormSection,
	appendFields map[string][]string,
) error {
	if len(addTabs) == 0 && len(addSections) == 0 && len(appendFields) == 0 {
		return nil
	}
	targets := presentationTabTargets(p)
	if len(addTabs) > 0 {
		for _, target := range targets {
			*target = append(*target, cloneFormTabs(addTabs)...)
		}
	}
	if err := applyAddedSections(targets, addSections); err != nil {
		return err
	}
	return applyAppendedFields(targets, appendFields)
}

func presentationTabTargets(p *resource.Presentation) []*[]resource.FormTab {
	var targets []*[]resource.FormTab
	if len(p.Tabs) > 0 {
		targets = append(targets, &p.Tabs)
	}
	for _, layout := range []*resource.FormLayout{p.ViewLayout, p.CreateLayout, p.EditLayout} {
		if layout != nil && len(layout.Tabs) > 0 {
			targets = append(targets, &layout.Tabs)
		}
	}
	if len(targets) == 0 {
		targets = append(targets, &p.Tabs)
	}
	return targets
}

func applyAddedSections(targets []*[]resource.FormTab, addSections map[string][]resource.FormSection) error {
	for _, tabKey := range slices.Sorted(maps.Keys(addSections)) {
		sections := cloneFormSections(addSections[tabKey])
		if len(sections) == 0 {
			continue
		}
		matched := false
		for _, target := range targets {
			tabs := *target
			if tabKey == "" {
				if len(tabs) == 0 {
					*target = append(*target, resource.FormTab{
						Key:      "general",
						Title:    "General",
						Titles:   map[string]string{"ru": "Основное"},
						Sections: cloneFormSections(sections),
					})
					matched = true
					continue
				}
				if len(tabs) > 1 {
					return errors.New("AddSections requires an explicit tab key when multiple tabs are configured")
				}
				tabs[0].Sections = append(tabs[0].Sections, cloneFormSections(sections)...)
				matched = true
				continue
			}
			for i := range tabs {
				if tabs[i].Key == tabKey {
					tabs[i].Sections = append(tabs[i].Sections, cloneFormSections(sections)...)
					matched = true
				}
			}
		}
		if !matched {
			return fmt.Errorf("AddSections references unknown tab %q", tabKey)
		}
	}
	return nil
}

func applyAppendedFields(targets []*[]resource.FormTab, appendFields map[string][]string) error {
	for _, key := range slices.Sorted(maps.Keys(appendFields)) {
		fields := appendFields[key]
		if len(fields) == 0 {
			continue
		}
		matched := false
		for _, target := range targets {
			tabs := *target
			for i := range tabs {
				for j := range tabs[i].Sections {
					if tabs[i].Sections[j].Key != "" && tabs[i].Sections[j].Key == key {
						tabs[i].Sections[j].Fields = append(tabs[i].Sections[j].Fields, fields...)
						matched = true
					}
				}
				if tabs[i].Key == key {
					tabs[i].Fields = append(tabs[i].Fields, fields...)
					matched = true
				}
			}
		}
		if !matched {
			return fmt.Errorf("AppendFields references unknown tab or section %q", key)
		}
	}
	return nil
}

func cloneFormTabs(tabs []resource.FormTab) []resource.FormTab {
	cloned := slices.Clone(tabs)
	for i := range cloned {
		cloned[i].Fields = slices.Clone(cloned[i].Fields)
		cloned[i].Titles = maps.Clone(cloned[i].Titles)
		cloned[i].Sections = cloneFormSections(cloned[i].Sections)
	}
	return cloned
}

func cloneFormSections(sections []resource.FormSection) []resource.FormSection {
	cloned := slices.Clone(sections)
	for i := range cloned {
		cloned[i].Fields = slices.Clone(cloned[i].Fields)
		cloned[i].Titles = maps.Clone(cloned[i].Titles)
	}
	return cloned
}

// Model builds a registration with a fresh draft for each compilation.
func Model[T any](definition resource.Definition[T], options laravelmodel.Options[T]) Registration {
	base := cloneResourceDraft(definition, options)

	return NewRegistration(
		base.definition.Key,
		reflect.TypeFor[T](),
		func(profiles map[string]resource.Upload, patches []ResourcePatch) (laravelmodel.Compiled, error) {
			draft := cloneResourceDraft(base.definition, base.options)
			for _, patch := range patches {
				if err := PatchApply(patch, &draft); err != nil {
					return nil, err
				}
			}
			resolved, err := laravelmodel.ResolveUploadProfiles(
				draft.definition.Fields, profiles, draft.definition.UploadDirectory,
			)
			if err != nil {
				return nil, fmt.Errorf("resource %s: %w", draft.definition.Key, err)
			}
			draft.definition.Fields = resolved
			return laravelmodel.Compile(draft.definition, draft.options)
		},
	)
}
