package resource

import "encoding/json"

// ReactiveField describes a public form control resolved by the server.
type ReactiveField struct {
	Key        string `json:"key"`
	Computed   bool   `json:"computed,omitempty"`
	Searchable bool   `json:"searchable,omitempty"`
}

// FormSearch restricts the choices of one field on one draft row.
type FormSearch struct {
	Field string `json:"field"`
	Group string `json:"group,omitempty"`
	Index int    `json:"index,omitempty"`
	Term  string `json:"term,omitempty"`
}

// FormPreview contains presentation data only. No write is performed.
type FormPreview struct {
	SlugSuggestions map[string]map[string]string `json:"slugSuggestions,omitempty"`
	Choices         map[string][]Choice          `json:"choices,omitempty"`
	Computed        map[string]any               `json:"computed,omitempty"`
	Invalid         map[string]string            `json:"invalid,omitempty"`
	Disabled        []string                     `json:"disabled,omitempty"`
	Rows            map[string][]FormRow         `json:"rows,omitempty"`
}

// FormRow identifies a saved item by its exact ID and revision. New items have neither.
type FormRow struct {
	FormPreview
	ID       string         `json:"id,omitempty"`
	Revision string         `json:"revision,omitempty"`
	Values   map[string]any `json:"values"`
}

// RowInput contains only submitted controls. Expected values are compared, never written.
type RowInput struct {
	ID       string                     `json:"id,omitempty"`
	Revision string                     `json:"revision,omitempty"`
	Values   map[string]json.RawMessage `json:"values"`
	Expected map[string]json.RawMessage `json:"expected,omitempty"`
}

// Repeater describes an ordered, parent-owned group of fields.
type Repeater struct {
	Key           string                `json:"key"`
	Label         string                `json:"label"`
	Labels        map[string]string     `json:"labels,omitempty"`
	Min           int                   `json:"min"`
	Max           int                   `json:"max"`
	Reorderable   bool                  `json:"reorderable"`
	Fields        []Field               `json:"fields"`
	Reactive      []ReactiveField       `json:"reactive"`
	Rules         map[string]FieldRules `json:"rules,omitempty"`
	InitialValues map[string]any        `json:"initialValues,omitempty"`
}

// ReactiveForm is sent only to an authorized create or edit form.
type ReactiveForm struct {
	URL          string          `json:"url"`
	Dependencies []string        `json:"dependencies"`
	Fields       []ReactiveField `json:"fields"`
	Repeaters    []Repeater      `json:"repeaters"`
	Initial      FormPreview     `json:"initial"`
}
