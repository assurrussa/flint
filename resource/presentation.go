package resource

// PresentationMode selects the container for a single resource action.
type PresentationMode string

const (
	// FullPage opens the regular create or edit page.
	FullPage PresentationMode = "page"
	// Modal opens a centered dialog.
	Modal PresentationMode = "modal"
	// Drawer opens a side panel.
	Drawer PresentationMode = "drawer"
)

// Presentation configures the built-in resource UI. Direct form links always
// work as standalone pages. Omit a mode to retain that action's default.
type Presentation struct {
	// Tooltip describes the list heading. RowActionTooltips customize permitted built-in controls.
	Tooltip           string               `json:"tooltip,omitempty"`
	RowActionTooltips map[RowAction]string `json:"rowActionTooltips,omitempty"`
	// LazyDetail loads the readable detail projection when opening a live
	// record. Only versioned resources support this opt-in behavior.
	LazyDetail bool `json:"lazyDetail,omitempty"`
	// Grid configures the resource list independently of its forms.
	Grid *GridPresentation `json:"grid,omitempty"`
	// Optional layouts override the common tabs for one operation.
	ViewLayout   *FormLayout `json:"viewLayout,omitempty"`
	CreateLayout *FormLayout `json:"createLayout,omitempty"`
	EditLayout   *FormLayout `json:"editLayout,omitempty"`
	// Rules are checked on the candidate model as well as in the editor.
	Rules map[string]FieldRules `json:"rules,omitempty"`
	// Inline opts readable, versioned scalar fields into in-place editing.
	Inline []string `json:"-"`
	// Duplicate is an explicit allowlist of initial values for Create from record.
	Duplicate []string `json:"-"`
	// View accepts Modal (default) or Drawer.
	View PresentationMode `json:"view,omitempty"`
	// Create and Edit accept FullPage (default), Modal or Drawer.
	Create PresentationMode `json:"create,omitempty"`
	Edit   PresentationMode `json:"edit,omitempty"`
	// TitleField names a readable text field to use as a record heading.
	TitleField string `json:"titleField,omitempty"`
	// PreviewField identifies a readable image upload for the larger preview.
	PreviewField string `json:"previewField,omitempty"`
	// Tabs group existing form controls. Omit for a single uninterrupted form.
	Tabs []FormTab `json:"tabs,omitempty"`
}

// FormTab groups public field keys, including native relationship fields.
// The editor shows only the controls available for the current operation.
type FormTab struct {
	Tooltip  string            `json:"tooltip,omitempty"`
	Sections []FormSection     `json:"sections,omitempty"`
	Key      string            `json:"key"`
	Title    string            `json:"title"`
	Titles   map[string]string `json:"titles,omitempty"`
	Fields   []string          `json:"fields"`
}

// FormLayout overrides the available fields' arrangement. Size is one of
// sm, md, lg, xl, full. Columns defaults to one and cannot exceed three.
type FormLayout struct {
	Size    string    `json:"size,omitempty"`
	Columns int       `json:"columns,omitempty"`
	Tabs    []FormTab `json:"tabs,omitempty"`
}

// FormSection groups a tab's remaining fields below its ungrouped controls.
type FormSection struct {
	Tooltip string `json:"tooltip,omitempty"`
	// Inline opens this group in place, with its own Save and Cancel controls.
	Inline bool `json:"inline,omitempty"`
	// Key identifies the section across locales. Independent saving requires
	// a unique key in the resource's EditLayout.
	Key string `json:"key,omitempty"`
	// SaveIndependently enables a partial update of this saved record.
	SaveIndependently bool              `json:"saveIndependently,omitempty"`
	Title             string            `json:"title"`
	Titles            map[string]string `json:"titles,omitempty"`
	Fields            []string          `json:"fields"`
	Columns           int               `json:"columns,omitempty"`
	Collapsible       bool              `json:"collapsible,omitempty"`
	Collapsed         bool              `json:"collapsed,omitempty"`
}

// SectionDescriptor is the authorized edit state of one saved record section.
// Submit changed fields to SaveURL with this Snapshot. The URL grants no access.
type SectionDescriptor struct {
	Tooltip         string              `json:"tooltip,omitempty"`
	Relations       map[string][]string `json:"relations,omitempty"`
	LockedRatings   map[string]bool     `json:"lockedRatings,omitempty"`
	RelationChoices map[string][]Choice `json:"relationChoices,omitempty"`
	Key             string              `json:"key"`
	SaveURL         string              `json:"saveUrl"`
	Snapshot        string              `json:"snapshot"`
	Values          map[string]any      `json:"values"`
}

// SectionForm pairs an independent section's state with the ordered controls
// needed to render it on a custom page. TargetKey is the canonical record ID.
// A successful save refreshes the descriptor while this schema stays in place.
type SectionForm struct {
	SectionDescriptor
	Inline    bool                `json:"inline,omitempty"`
	Title     string              `json:"title,omitempty"`
	Titles    map[string]string   `json:"titles,omitempty"`
	SearchURL string              `json:"searchUrl,omitempty"`
	TargetKey string              `json:"targetKey"`
	Fields    []Field             `json:"fields"`
	Choices   map[string][]Choice `json:"choices,omitempty"`
}

// When compares a scalar field against its public string representation,
// or groups comparisons with All or Any.
type When struct {
	Field    string   `json:"field,omitempty"`
	Operator string   `json:"op,omitempty"`
	Equals   string   `json:"equals,omitempty"`
	Values   []string `json:"values,omitempty"`
	All      []*When  `json:"all,omitempty"`
	Any      []*When  `json:"any,omitempty"`
}

// Equal compares a field's public value to value.
func Equal(field, value string) *When { return &When{Field: field, Equals: value} }

// NotEqual matches when a field's public value differs from value.
func NotEqual(field, value string) *When { return &When{Field: field, Operator: "neq", Equals: value} }

// In matches when a field's public value equals any of the provided values.
func In(field string, values ...string) *When {
	return &When{Field: field, Operator: "in", Values: append([]string{}, values...)}
}

// NotIn matches when a field's public value does not equal any of the provided values.
func NotIn(field string, values ...string) *When {
	return &When{Field: field, Operator: "not_in", Values: append([]string{}, values...)}
}

// Empty matches when a field's value is nil, empty string, or whitespace.
func Empty(field string) *When { return &When{Field: field, Operator: "empty"} }

// NotEmpty matches when a field's value is present and non-blank.
func NotEmpty(field string) *When { return &When{Field: field, Operator: "not_empty"} }

// All matches when every condition in a nonempty group is satisfied.
func All(tests ...*When) *When { return &When{All: append([]*When{}, tests...)} }

// Any matches when at least one condition in a nonempty group is satisfied.
func Any(tests ...*When) *When { return &When{Any: append([]*When{}, tests...)} }

// FieldRules restrict an otherwise writable field. Nil tests are omitted.
type FieldRules struct {
	VisibleWhen  *When `json:"visibleWhen,omitempty"`
	EditableWhen *When `json:"editableWhen,omitempty"`
	RequiredWhen *When `json:"requiredWhen,omitempty"`
}
