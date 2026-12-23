// Package fields provides short, composable declarations for Flint model resources.
package fields

import (
	"context"
	"maps"
	"slices"

	"go.laravel.com/validation"

	"github.com/assurrussa/flint/resource"
)

// Option customizes a public field declaration.
type Option func(*resource.Field)

// Text declares a single-line text field. For a Laravel model list, a key
// like "category.name" displays a mapped text column from a native relation.
func Text(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Text, options)
}

// Slug declares an editable URL segment. Add SlugFrom and Editable.
func Slug(key, label string, options ...Option) resource.Field {
	f := Text(key, label, options...)
	slugOptions(&f)
	return f
}

func slugOptions(f *resource.Field) *resource.SlugOptions {
	if f.Slug == nil {
		f.Slug = &resource.SlugOptions{}
	}
	return f.Slug
}

// SlugFrom offers one suggestion per readable source. The first nonempty
// suggestion supplies a missing slug on creation.
func SlugFrom(keys ...string) Option {
	sources := slices.Clone(keys)
	return func(f *resource.Field) { slugOptions(f).Sources = slices.Clone(sources) }
}

// SlugUnicode keeps Unicode letters instead of applying ASCII transliteration.
func SlugUnicode() Option {
	return func(f *resource.Field) { slugOptions(f).Unicode = true }
}

// SlugPrefix displays a local path before the segment. Only the segment is saved.
func SlugPrefix(path string) Option {
	return func(f *resource.Field) { slugOptions(f).Prefix = path }
}

// Avatar displays a string URL as a circular image without changing form input.
func Avatar(key, label string, options ...Option) resource.Field {
	result := Text(key, label, options...)
	result.Display = resource.Avatar
	return result
}

// Image displays a string URL as a thumbnail without changing form input.
func Image(key, label string, options ...Option) resource.Field {
	result := Text(key, label, options...)
	result.Display = resource.Image
	return result
}

// Textarea declares a multiline text field.
func Textarea(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Textarea, options)
}

// HTML declares HTML source stored in a string or *string.
// Flint treats the value as text. Configure content validation in the host.
func HTML(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.HTML, options)
}

// RichText declares a Tiptap JSON document stored in a string or *string.
// Lists display plain-text summaries. Pass Editable() to expose the editor.
func RichText(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.RichText, options)
}

// WithRichTextPreset selects the visible toolbar for an editable rich-text field.
func WithRichTextPreset(preset resource.RichTextPreset) Option {
	return func(field *resource.Field) { field.RichTextPreset = preset }
}

// WithRichTextImages enables private media selection on a saved record.
// The source may also return MP4 or WebM attachments with Kind resource.RichTextVideo.
func WithRichTextImages(source resource.RichTextImageSource) Option {
	return func(field *resource.Field) { field.RichTextImages = source }
}

// WithRichTextAttachments connects one editor to a host-owned attachment resource.
// The registered file field owns admission rules and the Laravel disk.
func WithRichTextAttachments(
	upload resource.RichTextAttachmentUpload, source resource.RichTextImageSource, lookup resource.RichTextMediaLookup,
) Option {
	return func(field *resource.Field) {
		field.RichTextUpload, field.RichTextImages, field.RichTextMedia = &upload, source, lookup
	}
}

// WithRichTextAttachmentResource uses the registered resource's relation, file field
// and read policy for its picker and stable attachment lookup.
func WithRichTextAttachmentResource(upload resource.RichTextAttachmentUpload) Option {
	return func(field *resource.Field) { field.RichTextUpload = &upload }
}

// Boolean declares a boolean field.
func Boolean(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Boolean, options)
}

// Integer declares an integer field.
func Integer(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Integer, options)
}

func field(key, label, kind string, options []Option) resource.Field {
	result := resource.Field{Key: key, Label: label, Kind: kind, Read: true}
	for _, option := range options {
		if option != nil {
			option(&result)
		}
	}
	return result
}

// Select declares one choice stored as a string.
func Select(key, label string, choices []resource.Choice, options ...Option) resource.Field {
	result := field(key, label, resource.Select, options)
	result.Options = slices.Clone(choices)
	return result
}

// DynamicSelect declares a string choice supplied by a DynamicChoices rule.
func DynamicSelect(key, label string, options ...Option) resource.Field {
	return field(key, label, resource.Select, options)
}

// MultiSelect declares multiple choices stored as a Laravel db.JSON[[]string].
func MultiSelect(key, label string, choices []resource.Choice, options ...Option) resource.Field {
	result := field(key, label, resource.MultiSelect, options)
	result.Options = slices.Clone(choices)
	return result
}

// LocalChoices enables filtering over the already loaded choices of a multiselect.
func LocalChoices() Option { return func(f *resource.Field) { f.ChoiceMode = "local" } }

// ListChoices presents a multiselect without a search input.
func ListChoices() Option { return func(f *resource.Field) { f.ChoiceMode = "list" } }

// LinkUsing turns the visible field value into a same-origin link in the list
// and record preview. The host must check access to the destination; returning
// an empty path leaves the value as plain text.
func LinkUsing[T any](link func(context.Context, T) string) Option {
	return func(field *resource.Field) {
		field.ListLink = link
		field.ExternalLink = false
	}
}

// ExternalLinkUsing turns the visible field value into an absolute HTTPS link
// in the list and record preview. Credentials are not allowed. An empty or
// invalid URL leaves plain text; returning a URL does not bypass the host's
// authorization to disclose the field.
func ExternalLinkUsing[T any](link func(context.Context, T) string) Option {
	return func(field *resource.Field) {
		field.ListLink = link
		field.ExternalLink = true
	}
}

// DisplayUsing formats a readable field's list value using the loaded model.
// Image and avatar renderers expect a URL. Forms, sorting and filtering
// still use the original mapped column.
func DisplayUsing[T any](format func(T) string) Option {
	return func(field *resource.Field) { field.ListText = format }
}

// Column maps the public key to a different Laravel model column.
func Column(column string) Option {
	return func(field *resource.Field) { field.Column = column }
}

// Precognition adds live validation to a plain string field. The same rules
// run against the candidate on save. Rules must be safe to run without a write.
func Precognition(rules ...validation.Rule) Option {
	return func(field *resource.Field) {
		field.Precognitive = true
		field.LiveRules = slices.Clone(rules)
	}
}

// Editable includes the field in create and edit. It does not authorize writes.
func Editable() Option {
	return func(field *resource.Field) { field.Create, field.Update = true, true }
}

// CreateOnly includes the field on the create form only (immutable after creation).
// It does not authorize writes on its own.
func CreateOnly() Option {
	return func(field *resource.Field) { field.Create, field.Update = true, false }
}

// UpdateOnly includes the field on the edit form only (omitted during creation).
// It does not authorize writes on its own.
func UpdateOnly() Option {
	return func(field *resource.Field) { field.Create, field.Update = false, true }
}

// EditableFields marks every supplied field as editable on create and update
// without repeating fields.Editable() on each declaration. Individual field
// constructors stay fail-closed (read-only) by default.
func EditableFields(list ...resource.Field) []resource.Field {
	result := slices.Clone(list)
	for i := range result {
		result[i].Create, result[i].Update = true, true
	}
	return result
}

// Merge concatenates multiple field slices (such as read-only metadata fields
// and EditableFields(...)) into one ordered slice.
func Merge(groups ...[]resource.Field) []resource.Field {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	result := make([]resource.Field, 0, total)
	for _, group := range groups {
		result = append(result, group...)
	}
	return result
}

// ColSpan sets how many columns (1–3) this field spans inside a multi-column
// form layout or FormSection. Use ColSpanFull to span all available columns.
func ColSpan(span int) Option {
	return func(field *resource.Field) {
		if span >= 1 && span <= 3 {
			field.ColSpan = span
		}
	}
}

// ColSpanFull stretches the field across all columns of its form layout or section.
func ColSpanFull() Option {
	return func(field *resource.Field) { field.ColSpan = -1 }
}

// Summarize opts this readable numeric/scalar column into table footer
// aggregations (SummarySum, SummaryAvg, SummaryMin, SummaryMax, SummaryCount).
func Summarize(kinds ...resource.SummaryKind) Option {
	cloned := slices.Clone(kinds)
	return func(field *resource.Field) {
		field.Summaries = append(field.Summaries, cloned...)
	}
}

// Initial suggests a value on the create form. It accepts strings, signed
// integers, booleans and []string for MultiSelect. Writes still use the input
// supplied by the caller, including when the caller omits the field.
func Initial(value any) Option {
	if keys, ok := value.([]string); ok {
		value = slices.Clone(keys)
	}
	return func(field *resource.Field) {
		field.Initial = &resource.InitialValue{Value: value}
	}
}

// InitialFromFilter preselects a BelongsTo choice from a named list filter.
// The relation's scope must allow the candidate on the create form.
func InitialFromFilter(key string) Option {
	return func(field *resource.Field) {
		field.Initial = &resource.InitialValue{Filter: key}
	}
}

// HideOnIndex omits a readable field from the table. The detail can still show it.
func HideOnIndex() Option {
	return func(field *resource.Field) { field.HideOnIndex = true }
}

// HideOnDetail omits a readable field from the record preview.
func HideOnDetail() Option {
	return func(field *resource.Field) { field.HideOnDetail = true }
}

// Required marks the field as required for the resource's server-side validation.
func Required() Option {
	return func(field *resource.Field) { field.Required = true }
}

// Nullable marks the field (such as a join-table pivot field) as accepting null values.
func Nullable() Option {
	return func(field *resource.Field) { field.Nullable = true }
}

// Searchable includes a readable text field in the resource's list search.
// For a dotted field, Laravel applies the model's native relationship scope.
// Do not opt in if a display-only callback conceals values from the viewer.
func Searchable() Option {
	return func(field *resource.Field) { field.Searchable = true }
}

// SearchChoicesBy adds search to an existing editable BelongsTo input using
// one mapped text column on the related Laravel model.
func SearchChoicesBy(column string) Option {
	return func(field *resource.Field) { field.ChoiceSearchColumn = column }
}

// QuickCreate enables an inline "+ Create" modal on an editable BelongsTo
// selector targeting another registered resource. Optionally pass fieldKeys to
// restrict the modal form to a subset of creatable fields in order.
func QuickCreate(targetResource string, fieldKeys ...string) Option {
	keys := slices.Clone(fieldKeys)
	return func(field *resource.Field) {
		field.QuickCreate = &resource.QuickCreateConfig{
			Resource: targetResource,
			Fields:   slices.Clone(keys),
		}
	}
}

// Filterable adds an exact filter for this field, including a mapped related value.
func Filterable() Option {
	return func(field *resource.Field) { field.Filter = true }
}

// FilterMultiSelect adds a multi-value WHERE col IN (...) filter for this field.
func FilterMultiSelect() Option {
	return func(field *resource.Field) {
		field.Filter = true
		field.FilterMulti = true
	}
}

// MinItems sets the minimum number of items required for multi-value fields.
func MinItems(limit int) Option {
	return func(field *resource.Field) { field.MinItems = limit }
}

// MaxItems sets the maximum number of items allowed for multi-value fields.
func MaxItems(limit int) Option {
	return func(field *resource.Field) { field.MaxItems = limit }
}

// Sortable allows server-side list ordering by this readable field.
func Sortable() Option {
	return func(field *resource.Field) { field.Sortable = true }
}

// ToggleFilter adds a checkbox bound to the boolean field's mapped column.
// The filter key is independent of the field key, so existing links stay valid.
func ToggleFilter(key, label string, labels map[string]string) Option {
	labels = maps.Clone(labels)
	return func(field *resource.Field) {
		field.ToggleFilter = resource.Filter{Key: key, Label: label, Kind: resource.Toggle, Labels: maps.Clone(labels)}
	}
}

// Labels supplies localized presentation labels.
func Labels(labels map[string]string) Option {
	labels = maps.Clone(labels)
	return func(field *resource.Field) { field.Labels = maps.Clone(labels) }
}

// Component selects a separately registered field editor renderer.
func Component(name string) Option {
	return func(field *resource.Field) { field.Component = name }
}

// DisplayComponent selects a registered client component used to render this
// field in both CRUD list table cells and the record detail view.
func DisplayComponent(name string) Option {
	return func(field *resource.Field) { field.DisplayComponent = name }
}

// IndexComponent selects a registered client component used to render this
// field in CRUD list table cells only.
func IndexComponent(name string) Option {
	return func(field *resource.Field) { field.IndexComponent = name }
}

// FileFromProfile declares a file field using a named panel upload profile.
// Pass Column when the database column differs from the public field key.
func FileFromProfile(key, label, profile string, options ...Option) resource.Field {
	result := field(key, label, resource.Text, options)
	result.UploadProfile = &profile
	return result
}

// ConfigureUpload adjusts a copy of a named profile for this field. Overrides
// are resolved once when Flint registers the resource, not on each upload.
func ConfigureUpload(configure func(*resource.Upload)) Option {
	return func(field *resource.Field) { field.ConfigureUpload = configure }
}

// ActionFile declares an inline file input for a FormAction modal backed by
// resource.ActionFileValue (or *resource.ActionFileValue). Pass maxBytes (<= 0
// defaults to 5 MiB), optional allowed MIME media types, and standard field
// options such as Required, Help, or Labels.
func ActionFile(key, label string, maxBytes int64, mediaTypes []string, options ...Option) resource.Field {
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	result := field(key, label, resource.ActionFile, options)
	result.ActionFile = &resource.ActionFileConfig{
		MaxBytes:   maxBytes,
		MediaTypes: slices.Clone(mediaTypes),
	}
	return result
}

// File declares an editable model string that stores a Laravel disk object key.
// Pass Column when the database column differs from the public field key.
func File(key, label string, upload resource.Upload, options ...Option) resource.Field {
	result := field(key, label, resource.Text, options)
	upload.MediaTypes = slices.Clone(upload.MediaTypes)
	if upload.Mode == "" {
		upload.Mode = resource.Multipart
	}
	result.Upload = &upload
	if upload.Preview == resource.Image {
		result.Display = resource.Image
	}
	result.Create, result.Update = upload.Mode != resource.TUS, true
	return result
}
