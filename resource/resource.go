// Package resource declares Flint resources independently of HTTP and storage.
package resource

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"go.laravel.com/str"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/datagrid"
)

// Operation identifies a server-side resource permission.
type Operation string

const (
	// List permits viewing the scoped collection.
	List Operation = "list"
	// Export permits downloading the explicitly configured collection fields.
	Export Operation = "export"
	// Import permits previewing explicitly declared input fields.
	Import Operation = "import"
	// Create permits creating a record.
	Create Operation = "create"
	// Update permits viewing an edit form and changing its record.
	Update Operation = "update"
	// Delete permits removing a record.
	Delete Operation = "delete"
	// Restore permits recovering a soft-deleted record.
	Restore Operation = "restore"
	// ForceDelete permits permanently deleting a soft-deleted record from trash.
	ForceDelete Operation = "force_delete"
)

// SummaryKind selects a table footer aggregation computed for a readable field.
type SummaryKind string

const (
	SummarySum   SummaryKind = "sum"
	SummaryAvg   SummaryKind = "avg"
	SummaryMin   SummaryKind = "min"
	SummaryMax   SummaryKind = "max"
	SummaryCount SummaryKind = "count"
)

// SummaryItem is one computed aggregation displayed in a table footer cell.
type SummaryItem struct {
	Kind  SummaryKind `json:"kind"`
	Label string      `json:"label,omitempty"`
	Value string      `json:"value"`
}

// TrashedMode selects soft-delete visibility in a resource list query.
type TrashedMode string

const (
	// TrashedWithout returns only active (non-deleted) records (default).
	TrashedWithout TrashedMode = "without"
	// TrashedWith returns both active and soft-deleted records.
	TrashedWith TrashedMode = "with"
	// TrashedOnly returns only soft-deleted records.
	TrashedOnly TrashedMode = "only"
)

const (
	// Text is a single-line string field.
	Text = "text"
	// Textarea is a multiline string field.
	Textarea = "textarea"
	// HTML stores HTML source as plain text. The host owns content validation.
	HTML = "html"
	// RichText stores a restricted Tiptap JSON document as text.
	RichText = "richtext"
	// Boolean is a boolean field.
	Boolean = "boolean"
	// Integer is a signed integer field, represented as decimal text in clients.
	Integer = "integer"
	// Date is a calendar date without a time of day (go.laravel.com/date.Date).
	Date = "date"
	// DateTime is a timestamp stored in time.Time and transmitted as UTC RFC3339.
	DateTime = "datetime"
	// Decimal is an exact arbitrary-precision decimal (go.laravel.com/numeric.Decimal).
	Decimal = "decimal"
	// Float is an opt-in IEEE 754 float64 field rejecting NaN and Inf.
	Float = "float"
	// JSON is a structured document backed by go.laravel.com/db.JSON[T].
	JSON = "json"
	// KeyValue stores a string-to-string dictionary in a Laravel db.JSON[map[string]string] column.
	KeyValue = "keyvalue"
	// Color stores a validated #RRGGBB hex color string.
	Color = "color"
	// Markdown stores Markdown text edited in a lazy-loaded split editor with safe preview.
	Markdown = "markdown"
	// Code stores source code text edited in a lazy-loaded code editor.
	Code = "code"
	// JSONRepeater stores a structured slice of items in a single db.JSON[[]Item] column.
	JSONRepeater = "json_repeater"
	// Tags stores free-form string tag chips in a db.JSON[[]string] column.
	Tags = "tags"
	// ActionFile uploads a validated inline file into a FormAction modal.
	ActionFile = "action_file"
	// MorphToKind marks an editable polymorphic MorphToSelect relation field.
	MorphToKind = "morph_to"
	// Select stores one configured string key.
	Select = "select"
	// MultiSelect stores configured string keys in a Laravel JSON column.
	MultiSelect = "multiselect"
	// Search is the resource-wide text search rendered above the list.
	Search = "search"
	// Toggle is a boolean filter rendered as an optional checkbox.
	Toggle = "toggle"
	// IntRange filters an integer column by an inclusive "min..max" range.
	IntRange = "int_range"
	// DateRange filters a date or timestamp column by an inclusive "from..to" range.
	DateRange = "date_range"
	// DecimalRange filters a decimal column by an inclusive "min..max" range.
	DecimalRange = "decimal_range"
	// NumberRange filters a floating-point column by an inclusive "min..max" range.
	NumberRange = "number_range"
	// Avatar displays a text URL as a circular image.
	Avatar = "avatar"
	// Image displays a text URL as a thumbnail.
	Image = "image"
)

// RichTextPreset controls the toolbar only; it does not restrict stored documents.
type RichTextPreset string

const (
	// RichTextCompact preserves the standard formatting controls.
	RichTextCompact RichTextPreset = "compact"
	// RichTextArticle adds a smaller heading, block quotes, tables and code blocks.
	RichTextArticle RichTextPreset = "article"
)

// InitialValue prepopulates a create form from a constant or a list filter.
// It never supplies omitted values to a write.
type InitialValue struct {
	Value  any
	Filter string
}

// SlugOptions describes ordered source field keys and a display-only path prefix.
type SlugOptions struct {
	Sources []string `json:"sources"`
	Unicode bool     `json:"unicode,omitempty"`
	Prefix  string   `json:"prefix,omitempty"`
}

// Suggest normalizes a single source value using Laravel's slug rules.
func (s SlugOptions) Suggest(text string) string {
	if !s.Unicode {
		text = str.ASCII(text)
	}
	return str.Slug(text)
}

// KeyValueConfig configures a KeyValue map editor field.
type KeyValueConfig struct {
	KeyLabel         string `json:"keyLabel,omitempty"`
	ValueLabel       string `json:"valueLabel,omitempty"`
	KeyPlaceholder   string `json:"keyPlaceholder,omitempty"`
	ValuePlaceholder string `json:"valuePlaceholder,omitempty"`
	MaxPairs         int    `json:"maxPairs,omitempty"`
	MaxKeyLength     int    `json:"maxKeyLength,omitempty"`
	MaxValueLength   int    `json:"maxValueLength,omitempty"`
}

// CodeConfig configures a lazy-loaded code editor field.
type CodeConfig struct {
	Language    string `json:"language,omitempty"`
	LineNumbers bool   `json:"lineNumbers"`
	Rows        int    `json:"rows,omitempty"`
}

// JSONRepeaterConfig configures an inline JSON array repeater backed by db.JSON[[]Item].
type JSONRepeaterConfig struct {
	Fields      []Field             `json:"fields"`
	Choices     map[string][]Choice `json:"choices,omitempty"`
	MinItems    int                 `json:"minItems,omitempty"`
	MaxItems    int                 `json:"maxItems,omitempty"`
	Reorderable bool                `json:"reorderable,omitempty"`
	AddLabel    string              `json:"addLabel,omitempty"`
}

// TagsConfig configures free-form string tags backed by db.JSON[[]string].
type TagsConfig struct {
	MaxItems     int      `json:"maxItems,omitempty"`
	MaxTagLength int      `json:"maxTagLength,omitempty"`
	Suggestions  []string `json:"suggestions,omitempty"`
}

// QuickCreateConfig declares an inline creation modal for a BelongsTo selector.
type QuickCreateConfig struct {
	Resource string   `json:"resource"`
	Fields   []string `json:"fields,omitempty"`
}

// ActionFileConfig limits an inline file uploaded into a FormAction modal.
type ActionFileConfig struct {
	MaxBytes   int64    `json:"maxBytes,omitempty"`
	MediaTypes []string `json:"mediaTypes,omitempty"`
}

// MorphTargetOption describes one allowed polymorphic target type for MorphToSelect.
type MorphTargetOption struct {
	Type   string            `json:"type"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
}

// Field declares a public form, list, or filter field. Column defaults to Key.
type Field struct {
	Translation      *Translation      `json:"-"`
	TranslationInput *TranslationInput `json:"translationInput,omitempty"`
	Placeholder      string            `json:"placeholder,omitempty"`
	MaxLength        int               `json:"maxLength,omitempty,omitzero"`
	StrictLimit      bool              `json:"strictLimit,omitempty,omitzero"`
	Counter          bool              `json:"counter,omitempty,omitzero"`
	Tooltip          string            `json:"tooltip,omitempty"`
	ListTooltip      any               `json:"-"`
	Rating           *RatingOptions    `json:"rating,omitempty"`
	Slug             *SlugOptions      `json:"slug,omitempty"`
	ChoiceMode       string            `json:"choiceMode,omitempty"`
	// RelationMany is a form selection backed by native pivot rows, never a JSON column.
	RelationMany bool `json:"relationMany,omitempty"`
	// PivotFields declares editable attributes stored on a belongs_to_many join table.
	PivotFields []Field `json:"pivotFields,omitempty"`
	// QuickCreate enables an inline "+ Create" modal on an editable BelongsTo selector.
	QuickCreate      *QuickCreateConfig  `json:"quickCreate,omitempty"`
	MinItems         int                 `json:"minItems,omitempty"`
	MaxItems         int                 `json:"maxItems,omitempty"`
	Initial          *InitialValue       `json:"-"`
	RichTextImages   RichTextImageSource `json:"-"`
	RichTextMedia    RichTextMediaLookup `json:"-"`
	RichTextPreset   RichTextPreset      `json:"richTextPreset,omitempty"`
	Upload           *Upload             `json:"upload,omitempty"`
	Key              string              `json:"key"`
	Label            string              `json:"label"`
	Kind             string              `json:"kind"`
	Component        string              `json:"component,omitempty"`
	DisplayComponent string              `json:"displayComponent,omitempty"`
	IndexComponent   string              `json:"indexComponent,omitempty"`
	Display          string              `json:"display,omitempty"`
	Currency         string              `json:"currency,omitempty"`
	Badges           map[string]Badge    `json:"badges,omitempty"`
	Read             bool                `json:"read"`
	// HideOnIndex and HideOnDetail change presentation only. Read controls disclosure.
	HideOnIndex  bool          `json:"hideOnIndex,omitempty"`
	HideOnDetail bool          `json:"hideOnDetail,omitempty"`
	ColSpan      int           `json:"colSpan,omitempty"`
	Summaries    []SummaryKind `json:"summaries,omitempty"`
	Create       bool          `json:"create"`
	Update       bool          `json:"update"`
	Filter       bool          `json:"filter"`
	Sortable     bool          `json:"sortable,omitempty"`
	Required     bool          `json:"required"`
	Nullable     bool          `json:"nullable"`
	Column       string        `json:"-"`

	// Precognitive fields share native validation rules between live checks and writes.
	Precognitive bool              `json:"precognitive,omitempty"`
	LiveRules    []validation.Rule `json:"-"`

	// RichTextUpload reuses an attachment resource; only the authorized form receives its actions.
	RichTextUpload *RichTextAttachmentUpload `json:"-"`
	// UploadProfile and ConfigureUpload are host-only declarations resolved during panel startup.
	UploadProfile   *string       `json:"-"`
	ConfigureUpload func(*Upload) `json:"-"`
	// Searchable opts a mapped text value into server-side list search.
	Searchable bool `json:"-"`
	// ChoiceSearchColumn opts an editable relation's existing choices into search.
	ChoiceSearchColumn string `json:"-"`
	// Tree configures an editable BelongsTo or BelongsToMany relation as a hierarchical picker.
	Tree *Tree `json:"tree,omitempty"`
	// Gallery binds this virtual field to an ordered attachment resource.
	Gallery *GalleryUpload `json:"gallery,omitempty"`
	// KeyValue configures a KeyValue field backed by db.JSON[map[string]string].
	KeyValue *KeyValueConfig `json:"keyValue,omitempty"`
	// Code configures a lazy-loaded Code editor field.
	Code *CodeConfig `json:"code,omitempty"`
	// JSONRepeater configures a JSONRepeater field backed by db.JSON[[]Item].
	JSONRepeater *JSONRepeaterConfig `json:"jsonRepeater,omitempty"`
	// Tags configures a free-form Tags field backed by db.JSON[[]string].
	Tags *TagsConfig `json:"tags,omitempty"`
	// ActionFile configures an inline file upload inside a FormAction modal.
	ActionFile *ActionFileConfig `json:"actionFile,omitempty"`
	// MorphTargets lists allowed polymorphic target types for an editable MorphToSelect field.
	MorphTargets []MorphTargetOption `json:"morphTargets,omitempty"`
	// FilterMulti enables multi-value WHERE col IN (...) filtering for this field.
	FilterMulti bool `json:"-"`
	// ListText is the typed server formatter set by fields.DisplayUsing.
	ListText any `json:"-"`
	// ListLink is the typed, context-aware link configured by fields.LinkUsing
	// or fields.ExternalLinkUsing.
	ListLink any `json:"-"`
	// ExternalLink opts this field into absolute HTTPS links instead of panel paths.
	ExternalLink bool `json:"externalLink,omitempty"`
	// Options are the static choices for Select and MultiSelect.
	Options []Choice          `json:"-"`
	Labels  map[string]string `json:"labels,omitempty"`
	// ToggleFilter optionally projects this readable boolean field as a named checkbox.
	// Only the compiled filter descriptor is sent to clients.
	ToggleFilter Filter `json:"-"`
	// MaxJSONBytes limits the encoded byte size of a JSON field (default 64 KiB).
	MaxJSONBytes int `json:"-"`
	// MaxJSONDepth limits the container nesting depth of a JSON field (default 16).
	MaxJSONDepth int `json:"-"`
}

// Concurrency selects a revision, a state snapshot or explicit last-write-wins updates.
type Concurrency struct {
	// Snapshot compares editable columns and related IDs without a revision column.
	Snapshot       bool
	RevisionColumn string
	LastWriteWins  bool
}

// RowAction names a built-in resource list action.
type RowAction string

const (
	RowView        RowAction = "view"
	RowEdit        RowAction = "edit"
	RowRestore     RowAction = "restore"
	RowDelete      RowAction = "delete"
	RowForceDelete RowAction = "force_delete"
)

// Navigation places the resource's list in the panel without changing its URL
// or access policy. The zero value keeps the default placement.
type Navigation struct {
	Tooltip string `json:"tooltip,omitempty"`
	// Parent is a destination ID, including a group or another resource. Defaults to Home.
	Parent string
	// Order sorts destinations in ascending order. Zero keeps registration order.
	Order int
	// Hidden omits the link from the sidebar and page search, retaining breadcrumbs.
	Hidden bool
	// Icon sets a built-in sidebar icon for the list.
	Icon string
}

// Definition binds a resource declaration to its application model.
type Definition[T any] struct {
	Key    string
	Title  string
	Titles map[string]string
	// PrimaryKeyColumn optionally overrides the column used for record identity,
	// lookup and routing. Leave empty to use the model's ID field (including an
	// ID promoted from an embedded value struct).
	PrimaryKeyColumn string
	Navigation       Navigation
	Fields           []Field
	Concurrency      Concurrency
	Pagination       datagrid.Pagination
	// UploadDirectory is the default disk-relative prefix for this resource’s file fields.
	// An explicit field or profile directory takes precedence.
	UploadDirectory string
	// SoftDelete opts a resource with a nullable deleted_at into the trash lifecycle.
	SoftDelete bool
	// BulkRestore adds atomic recovery from a paginated trash list.
	BulkRestore bool
	// BulkTrash adds atomic removal from a paginated live list.
	BulkTrash bool
	// ForceDelete enables permanent deletion of trashed records (checked with ForceDelete operation).
	ForceDelete bool
	// BulkForceDelete enables atomic permanent deletion of selected trashed records.
	BulkForceDelete bool
	// BulkUpdates opts a versioned resource into named, server-declared batch updates.
	BulkUpdates []BulkUpdate
	// BatchEdit opts a versioned resource into per-row multi-cell batch editing of scalar columns.
	BatchEdit []string
	// CompactActions groups a resource's row actions in a popover.
	CompactActions bool
	// OverflowActions explicitly selects which allowed actions go into the row
	// menu. Nil uses CompactActions; an empty slice keeps all actions inline.
	OverflowActions []RowAction
	// DirectView enables the read-only /{id}/view document for this resource.
	DirectView bool
	// Presentation configures the built-in viewer and editor without changing permissions.
	Presentation Presentation
}

// Descriptor is the renderer-independent metadata exposed by a resource.
type Descriptor struct {
	Snapshot        bool              `json:"-"`
	DirectView      bool              `json:"-"`
	Navigation      Navigation        `json:"-"`
	Key             string            `json:"key"`
	Title           string            `json:"title"`
	Fields          []Field           `json:"fields"`
	Filters         []Filter          `json:"filters"`
	SoftDelete      bool              `json:"softDelete,omitempty"`
	ForceDelete     bool              `json:"forceDelete,omitempty"`
	BulkRestore     bool              `json:"-"`
	BulkTrash       bool              `json:"-"`
	BulkForceDelete bool              `json:"-"`
	BatchEdit       []string          `json:"batchEdit,omitempty"`
	CompactActions  bool              `json:"compactActions,omitempty"`
	OverflowActions *[]RowAction      `json:"overflowActions,omitempty"`
	Presentation    *Presentation     `json:"presentation,omitempty"`
	Versioned       bool              `json:"versioned"`
	Titles          map[string]string `json:"titles,omitempty"`
}

// BulkUpdate applies fixed values through the ordinary Resource update policy
// and model lifecycle. Values are declared by the host, never supplied by clients.
type BulkUpdate struct {
	Tooltip string `json:"tooltip,omitempty"`
	Key     string
	Label   string
	Labels  map[string]string
	Values  map[string]any
}

// RevisionedID identifies an existing versioned row for an explicit batch action.
type RevisionedID struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

// Filter describes an allowlisted list control.
type Filter struct {
	Tooltip string            `json:"tooltip,omitempty"`
	Key     string            `json:"key"`
	Label   string            `json:"label"`
	Kind    string            `json:"kind"`
	Labels  map[string]string `json:"labels,omitempty"`
	Choices []Choice          `json:"choices,omitempty"`
	// DefaultChecked marks a scope checkbox whose unchecked state must submit false.
	DefaultChecked bool `json:"defaultChecked,omitempty,omitzero"`
}

// Sort selects a readable, explicitly sortable field by public key.
type Sort struct {
	Key       string `json:"key"`
	Direction string `json:"direction"`
}

const (
	// Ascending orders smaller values first.
	Ascending = "ascending"
	// Descending orders larger values first.
	Descending = "descending"
)

// Query describes allowlisted filters, optional ordering, and a one-based page.
type Query struct {
	// View carries a presentation choice across pagination and form return links.
	// It never supplies predicates, sorting, authorization or a redirect destination.
	View string
	// PageURL is the host-approved relative URL and query for pagination links.
	PageURL  *url.URL
	PageSize int
	Cursor   string
	Filters  map[string]string
	Page     int
	Sort     Sort
}

// Page carries scoped rows and pagination metadata.
type Page struct {
	Records    []Record                 `json:"records"`
	Summaries  map[string][]SummaryItem `json:"summaries,omitempty"`
	Page       int                      `json:"page"`
	Total      int                      `json:"total"`
	PageSize   int                      `json:"pageSize"`
	CanCreate  bool                     `json:"canCreate"`
	Navigation datagrid.Navigation      `json:"navigation,omitzero"`
}

// Choice is a permitted option returned for a resource form.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// RecordDetail contains the display values of one visible record. The Values
// map uses public field keys and omits uploads and fields hidden on detail.
// Nullable fields use nil for null. Use the edit form for update inputs.
type RecordDetail struct {
	ID     string         `json:"id"`
	Values map[string]any `json:"values"`
}

// Record exposes only fields approved for a particular operation.
type Record struct {
	LockedRatings     map[string]bool                      `json:"lockedRatings,omitempty"`
	Snapshot          string                               `json:"snapshot,omitempty"`
	FieldTooltips     map[string]string                    `json:"-"`
	FieldLinks        map[string]string                    `json:"-"`
	CanViewHistory    bool                                 `json:"-"`
	RecordActions     []RecordActionState                  `json:"-"`
	Repeaters         map[string][]FormRow                 `json:"repeaters,omitempty"`
	InlineValues      map[string]any                       `json:"-"`
	BatchEditValues   map[string]any                       `json:"-"`
	RichTextImages    map[string][]RichTextImage           `json:"-"`
	RichTextDocs      map[string]string                    `json:"-"`
	Choices           map[string][]Choice                  `json:"-"`
	SearchableChoices []string                             `json:"-"`
	TreeFields        []string                             `json:"-"`
	ID                string                               `json:"id"`
	Revision          string                               `json:"revision,omitempty"`
	Values            map[string]any                       `json:"values"`
	Pivot             map[string]any                       `json:"pivot,omitempty"`
	PivotValues       map[string]map[string]map[string]any `json:"pivotValues,omitempty"`
	CanUpdate         bool                                 `json:"canUpdate"`
	CanDelete         bool                                 `json:"canDelete"`
	CanRestore        bool                                 `json:"canRestore,omitempty"`
	CanForceDelete    bool                                 `json:"canForceDelete,omitempty"`
	Trashed           bool                                 `json:"trashed,omitempty"`
}

// Mutation retains presence, null, and zero-value distinctions.
// An explicit null detaches an optional file on a versioned model update,
// without deleting the stored bytes. Only StoredFiles may supply a disk key.
type Mutation struct {
	// WizardRevision is the opaque precondition for a create with a saved draft.
	WizardRevision string `json:"wizardRevision,omitempty"`
	Snapshot       string `json:"snapshot,omitempty"`
	// Repeaters contains complete edited groups. Omitting a group preserves it.
	Repeaters map[string][]RowInput      `json:"repeaters,omitempty"`
	Removed   map[string][]RevisionedID  `json:"removed,omitempty"`
	Expected  map[string]json.RawMessage `json:"expected,omitempty"`
	// StoredFiles is server-owned and never decoded from a JSON request.
	StoredFiles map[string]string `json:"-"`
	// ProcessFiles records the choice verified by the resumable upload provider.
	ProcessFiles map[string]bool `json:"-"`
	// ProcessMultipartFiles records a validated choice for an actual multipart file.
	ProcessMultipartFiles map[string]bool                                  `json:"-"`
	Uploads               map[string]string                                `json:"uploads,omitempty"`
	Values                map[string]json.RawMessage                       `json:"values"`
	PivotValues           map[string]map[string]map[string]json.RawMessage `json:"pivotValues,omitempty"`
	Revision              string                                           `json:"revision,omitempty"`
}

// UpdateCommand changes the supplied public fields. Keys with nil values
// explicitly clear nullable fields. An omitted key leaves its field unchanged.
// Supported values are strings for text, bools, and signed integers. For a
// field with a custom JSON or text decoder, supply its exact model scalar type
// after decoding it in the caller's transport.
type UpdateCommand struct {
	Snapshot string
	Values   map[string]any
	Revision string
}

// UpdateOutcome reports the current record and whether the update wrote it.
type UpdateOutcome struct {
	Record  Record
	Changed bool
}

// Compiled is a validated resource ready to serve HTTP operations.
type Compiled interface {
	Definition() Descriptor
	Authorize(ctx context.Context, operation Operation) error
	List(ctx context.Context, query Query) (Page, error)
	Form(ctx context.Context, id string, operation Operation) (Record, error)
	Create(ctx context.Context, mutation Mutation) (Record, error)
	Update(ctx context.Context, id string, mutation Mutation) (Record, error)
	Delete(ctx context.Context, id string, revision string) error
}

var (
	// ErrForbidden describes a denied operation.
	ErrForbidden = errors.New("resource access denied")
	// ErrNotFound describes an absent or out-of-scope record.
	ErrNotFound = errors.New("record not found")
	// ErrInvalidQuery describes an invalid list filter, order or page.
	ErrInvalidQuery = errors.New("invalid resource query")
)

// ValidationError contains safe messages keyed by public field name.
type ValidationError struct {
	Fields map[string]string
}

func (*ValidationError) Error() string { return "invalid resource input" }

// ConflictError reports a stale revision and provides fresh authorized values.
type ConflictError struct {
	Current Record
}

func (*ConflictError) Error() string { return "record changed since it was opened" }
