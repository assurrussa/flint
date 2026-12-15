package laravelmodel

import (
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

const (
	belongsToKind = "belongs_to"
	hasManyKind   = "has_many"
)

// DeveloperResource describes static declarations, never a row or an authorization decision.
type DeveloperResource struct {
	Key          string                `json:"key"`
	Title        string                `json:"title"`
	Versioned    bool                  `json:"versioned"`
	SoftDelete   bool                  `json:"softDelete"`
	Fields       []DeveloperField      `json:"fields"`
	Repeaters    []DeveloperRepeater   `json:"repeaters,omitempty"`
	Filters      []DeveloperFilter     `json:"filters,omitempty"`
	Relations    []DeveloperRelation   `json:"relations,omitempty"`
	Presentation DeveloperPresentation `json:"presentation"`
}

// DeveloperField deliberately excludes column names, choices, initial values and condition operands.
type DeveloperField struct {
	Key                   string `json:"key"`
	Label                 string `json:"label"`
	Kind                  string `json:"kind"`
	Component             string `json:"component,omitempty"`
	Currency              string `json:"currency,omitempty"`
	MinorUnits            bool   `json:"minorUnits,omitempty"`
	HideOnIndex           bool   `json:"hideOnIndex,omitempty"`
	HideOnDetail          bool   `json:"hideOnDetail,omitempty"`
	Create                bool   `json:"create"`
	Update                bool   `json:"update"`
	Required              bool   `json:"required"`
	Nullable              bool   `json:"nullable"`
	Sortable              bool   `json:"sortable"`
	Searchable            bool   `json:"searchable"`
	Filterable            bool   `json:"filterable"`
	Upload                bool   `json:"upload,omitempty"`
	Preview               string `json:"preview,omitempty"`
	SavedFileStatus       bool   `json:"savedFileStatus,omitempty"`
	Relation              bool   `json:"relation,omitempty"`
	RelationKind          string `json:"relationKind,omitempty"`
	Target                string `json:"target,omitempty"`
	ChoiceSearch          bool   `json:"choiceSearch,omitempty"`
	Computed              bool   `json:"computed,omitempty"`
	DynamicChoices        bool   `json:"dynamicChoices,omitempty"`
	ConditionalVisibility bool   `json:"conditionalVisibility,omitempty"`
	ConditionalEdit       bool   `json:"conditionalEdit,omitempty"`
	ConditionalRequired   bool   `json:"conditionalRequired,omitempty"`
}

// DeveloperRepeater contains the declared row structure without materializing a draft.
type DeveloperRepeater struct {
	Key         string           `json:"key"`
	Label       string           `json:"label"`
	Min         int              `json:"min"`
	Max         int              `json:"max"`
	Reorderable bool             `json:"reorderable"`
	Fields      []DeveloperField `json:"fields"`
}

// DeveloperRelation describes a registered collection tab.
type DeveloperRelation struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

// DeveloperFilter describes a public filter without its accepted values or predicate.
type DeveloperFilter struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

// FieldComponents returns the custom controls on fields disclosed in this description.
func (d DeveloperResource) FieldComponents() []string {
	var ids []string
	add := func(fields []DeveloperField) {
		for _, field := range fields {
			if field.Component != "" {
				ids = append(ids, field.Component)
			}
		}
	}
	add(d.Fields)
	for _, group := range d.Repeaters {
		add(group.Fields)
	}
	return ids
}

// DeveloperPlan is an immutable snapshot of public declarations for one panel.
// Describe checks the resource and every linked target against the current grant.
type DeveloperPlan interface {
	Describe(allowed func(string) bool, clientContract bool) DeveloperResource
}

type developerPlan struct {
	data DeveloperResource
}

// CompileDeveloper resolves links against all registered models before any grant is applied.
// A narrower grant must never turn an ambiguous model into a unique target.
func CompileDeveloper(source Compiled, all map[string]Compiled) DeveloperPlan {
	model, ok := source.(interface {
		developerPlan(all map[string]Compiled) DeveloperPlan
	})
	if !ok {
		return nil
	}
	return model.developerPlan(all)
}

func (s *store[T]) developerPlan(all map[string]Compiled) DeveloperPlan {
	d := s.descriptor
	data := DeveloperResource{
		Key: d.Key, Title: d.Title, Versioned: d.Versioned, SoftDelete: d.SoftDelete,
		Fields: s.developerFields(all), Presentation: developerPresentation(d.Presentation),
	}
	for _, group := range s.groups {
		data.Repeaters = append(data.Repeaters, group.developerGroup(all))
	}
	for _, m := range s.managers {
		if target := developerTarget(all, m.Target().ModelType()); target != "" {
			data.Relations = append(data.Relations, DeveloperRelation{Key: m.Key(), Target: target, Kind: m.developerKind()})
		}
	}
	for _, f := range d.Filters {
		if s.developerFilterVisible(f.Key) {
			data.Filters = append(data.Filters, DeveloperFilter{Key: f.Key, Label: f.Label, Kind: f.Kind})
		}
	}
	return &developerPlan{data: data}
}

// A filter key, including the shared search key, may coincide with a private field.
func (s *store[T]) developerFilterVisible(key string) bool {
	return !slices.ContainsFunc(s.descriptor.Fields, func(field resource.Field) bool {
		return field.Key == key && !field.Read
	})
}

func developerTarget(all map[string]Compiled, target reflect.Type) string {
	var key string
	for candidate, source := range all {
		if source.ModelType() == target {
			if key != "" {
				return ""
			}
			key = candidate
		}
	}
	return key
}

func (s *store[T]) developerFields(all map[string]Compiled) []DeveloperField {
	fields := make([]DeveloperField, 0, len(s.fields))
	searchVisible := s.developerFilterVisible(resource.Search)
	for _, b := range s.fields {
		if !b.field.Read {
			continue
		}
		f := developerField(b)
		f.Searchable = b.field.Searchable && searchVisible
		f.Filterable = slices.ContainsFunc(s.filters, func(filter filterBinding[T]) bool {
			return filter.fieldKey == f.Key && s.developerFilterVisible(filter.descriptor.Key)
		})
		if b.relation {
			for _, rel := range s.relations {
				if rel.field.field.Key == f.Key {
					f.Target = developerTarget(all, rel.target)
					f.RelationKind = belongsToKind
				}
			}
		}
		if b.projection != nil {
			f.Target, f.RelationKind = developerProjection[T](all, b.projection)
		}
		s.developerConditions(&f)
		fields = append(fields, f)
	}
	return fields
}

func developerField(b binding) DeveloperField {
	f := b.field
	out := DeveloperField{
		Key: f.Key, Label: f.Label, Kind: f.Kind, Component: f.Component,
		Currency: f.Currency, MinorUnits: f.Currency != "", HideOnIndex: f.HideOnIndex, HideOnDetail: f.HideOnDetail,
		Create: f.Create, Update: f.Update, Required: f.Required, Nullable: f.Nullable,
		Sortable: f.Sortable,
		Relation: b.relation || b.projection != nil, ChoiceSearch: f.ChoiceSearchColumn != "",
	}
	if f.Upload != nil {
		out.Upload, out.Preview = true, f.Upload.Preview
		out.SavedFileStatus = f.Upload.Processing != nil
	}
	return out
}

func (s *store[T]) developerConditions(field *DeveloperField) {
	if p := s.descriptor.Presentation; p != nil {
		rule := p.Rules[field.Key]
		field.ConditionalVisibility = rule.VisibleWhen != nil
		field.ConditionalEdit = rule.EditableWhen != nil
		field.ConditionalRequired = rule.RequiredWhen != nil
	}
	if s.reactive != nil {
		for _, step := range s.reactive.steps {
			if step.key == field.Key {
				field.Computed, field.DynamicChoices = step.compute != nil, step.choices != nil
				return
			}
		}
	}
}

func developerProjection[T any](all map[string]Compiled, p *relationProjection) (key, kind string) {
	association := reflect.TypeFor[T]().FieldByIndex(p.index)
	target := association.Type.Elem()
	if target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	key = developerTarget(all, target)
	if key == "" {
		return "", ""
	}
	// A public alias for a private column cannot disclose its underlying name.
	for _, field := range all[key].Definition().Fields {
		if field.Key == p.column && field.Column == p.column && field.Read && field.Upload == nil {
			kind, _, _ = strings.Cut(association.Tag.Get("model"), ",")
			switch kind {
			case belongsToKind, hasOneKind, hasManyKind, belongsToManyKind:
				return key, kind
			default:
				return "", ""
			}
		}
	}
	return "", ""
}

func (g *groupBinding[T, R]) developerGroup(all map[string]Compiled) DeveloperRepeater {
	spec := g.spec
	fields := g.child.developerFields(all)
	// The row editor places its relationship selectors before the ordinary controls.
	split := len(fields) - len(spec.relations)
	return DeveloperRepeater{
		Key: spec.key, Label: spec.label, Min: spec.min, Max: spec.max, Reorderable: spec.position != "",
		Fields: slices.Concat(fields[split:], fields[:split]),
	}
}

func developerFieldsFor(fields []DeveloperField, allowed func(string) bool, clientContract bool) []DeveloperField {
	out := make([]DeveloperField, 0, len(fields))
	for _, f := range fields {
		if f.Target == "" || !allowed(f.Target) {
			if strings.Contains(f.Key, ".") {
				continue
			}
			f.Target = ""
		}
		if !clientContract {
			f.Component = ""
		}
		out = append(out, f)
	}
	return out
}

func (p *developerPlan) Describe(allowed func(string) bool, clientContract bool) DeveloperResource {
	data := p.data
	if allowed == nil || !allowed(data.Key) {
		return DeveloperResource{}
	}
	data.Fields = developerFieldsFor(data.Fields, allowed, clientContract)
	data.Repeaters = slices.Clone(data.Repeaters)
	for i, group := range data.Repeaters {
		data.Repeaters[i].Fields = developerFieldsFor(group.Fields, allowed, clientContract)
	}
	data.Relations = slices.DeleteFunc(slices.Clone(data.Relations), func(r DeveloperRelation) bool {
		return !allowed(r.Target)
	})
	data.Filters = slices.DeleteFunc(slices.Clone(data.Filters), func(filter DeveloperFilter) bool {
		if filter.Kind == resource.Search {
			// A standalone Search scope has no searchable fields.
			searchable := func(field DeveloperField) bool { return field.Searchable }
			return slices.ContainsFunc(p.data.Fields, searchable) && !slices.ContainsFunc(data.Fields, searchable)
		}
		return strings.Contains(filter.Key, ".") && !slices.ContainsFunc(data.Fields, func(f DeveloperField) bool {
			return f.Key == filter.Key
		})
	})
	data.Presentation = data.arrange()
	return data
}
