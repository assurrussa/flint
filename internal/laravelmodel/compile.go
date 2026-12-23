// Package laravelmodel compiles Flint resources into Laravel ORM operations.
package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"mime"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// Options connects resource operations to application scopes and policies.
type Options[T any] struct {
	Translations *resource.TranslationColumns
	// Wizard enables step checks for a model's create layout.
	Wizard *Wizard[T]
	// Connection optionally selects one Laravel database for this resource.
	// Single-pool writes, batch edits, actions, relation managers on the same
	// pool, and repeaters run in one transaction on its writer while policies
	// and RBAC continue reading the calling application connection. Deletion
	// requires SoftDelete or a Delete callback. Leave this nil for the app connection.
	Connection *db.DB
	// Scope defines which rows the active principal may see. Add predicates
	// to the supplied query and return it. Flint groups these predicates
	// separately from record IDs and user-supplied filters.
	Scope func(context.Context, *model.Builder[T]) *model.Builder[T]
	// MediaScope adds record liveness predicates for the background reader and
	// publisher of an admitted upload. Use the supplied query and its writer;
	// the worker does not have a request or a current principal.
	MediaScope func(*model.Builder[T]) *model.Builder[T]
	// Authorize grants an operation by returning nil. Export, Import and Create receive
	// no record; List receives nil for collection access and *T for single-record reads.
	// Return resource.ErrForbidden for an ordinary denial.
	Authorize func(context.Context, resource.Operation, *T) error
	// AuthorizeEdit further restricts ordinary editing and legacy updates.
	// Actions still require Update and their own action policy.
	AuthorizeEdit func(context.Context, T) error
	// AuthorizeFields narrows static field visibility and editability once per
	// request across lists, filters, sorting, search, forms, exports, imports,
	// batch edits and MCP. Returning an error fails closed. The zero FieldPolicy
	// denies every field; start from resource.NoFields() or resource.AllFields().
	AuthorizeFields func(context.Context) (resource.FieldPolicy, error)
	// AuthorizeRecordFields further narrows field visibility and editability for
	// one specific record across details, edit forms, updates, independent
	// sections, batch edits, exports, history and MCP. The effective permission
	// is the intersection of static field flags, AuthorizeFields and this policy.
	AuthorizeRecordFields func(context.Context, T) (resource.FieldPolicy, error)
	// Actions are typed, explicitly authorized transitions on a saved record.
	Actions []RecordAction[T]
	// History declares the subset of the record that may enter the application journal.
	History *HistoryOptions[T]
	// Export declares the readable scalar columns and allowed formats for full-list downloads.
	Export *ExportOptions[T]
	// Import enables spreadsheet previews. Writing additionally requires AllowApply.
	Import *ImportOptions[T]
	// AccessScopes resolves a stored row or a write candidate with validated fields
	// to its exact scope followed by verified ancestors. Omit for panel-wide records.
	AccessScopes func(ctx context.Context, row T) ([]rbac.ScopeRef, error)
	// AccessScopeQuery builds a correlated EXISTS subquery for the typed scopes
	// granted to the current reader. It must match AccessScopes for the queried model.
	AccessScopeQuery func(ctx context.Context, grants []rbac.ScopeRef) (*db.Query, error)
	// ValidateCreate and ValidateUpdate accept a prospective model inside the
	// write transaction. Return validation.Validate results for public field keys.
	// Update includes existing values for fields omitted from the patch.
	ValidateCreate func(context.Context, T) (validation.Errors, error)
	ValidateUpdate func(context.Context, T) (validation.Errors, error)
	// ValidateUpdateWith receives Original, Candidate, Changed keys and IsPatch
	// so partial updates (sections, inline edits, batch edits) can check only
	// touched fields while preserving untouched values for cross-field rules.
	ValidateUpdateWith func(context.Context, UpdateCheck[T]) (validation.Errors, error)
	// ValidateDelete runs inside the locked transaction before Delete, Restore,
	// or ForceDelete. Return a *resource.ValidationError (e.g. flint.DeleteDenied)
	// to roll back and surface an HTTP 422 message.
	ValidateDelete func(context.Context, resource.Operation, T) error
	// Create replaces model.Create. It must populate the stored ID.
	Create func(context.Context, *T) error
	// Update replaces model.Update. It receives validated changed columns,
	// including any new revision, and must update the supplied model.
	Update func(context.Context, *T, db.Values) error
	// Delete replaces model.Delete.
	Delete func(context.Context, *T) error
	// AfterWrite runs in the same Laravel database transaction as the write.
	AfterWrite func(context.Context, resource.Operation, T) error
	// TitleAction can replace the default create button with an authorized
	// local link or hint. A zero result retains the standard list header.
	TitleAction func(context.Context, resource.ListContext) (resource.ListTitleAction, error)
	// Filters adds to or excludes filters inherited from fields and the model.
	Filters []crud.Option[T]
	// DefaultFilters supplies server-side fallbacks for absent list filters.
	// A request can override these values. Keep access restrictions in Scope.
	DefaultFilters map[string]string
	// ListScope adds a condition group after validating the effective list
	// filters. The map is private to this call. Return nil for no extra condition.
	ListScope func(ctx context.Context, filters map[string]string) (crud.Predicate[T], error)
	// Relations declares native belongs_to and belongs_to_many form selectors.
	Relations []Relation[T]
	// RelationManagers adds collection tabs to the saved record's viewer and editor.
	RelationManagers []RelationManager[T]
	// Reactive resolves choices and derived fields using the authorized draft.
	Reactive []Reaction[T]
	// Repeaters binds child collections saved in the parent transaction.
	Repeaters []Group[T]
}

// Compiled provides core model-backed resource operations. Optional capabilities
// such as export, import, audit history, sections, actions, reactive forms,
// relation managers, and media handling are exposed via narrow capability interfaces.
type Compiled interface {
	resource.Compiled
	ReadRecord(ctx context.Context, id string) (resource.RecordDetail, error)
	FocusedRecord(ctx context.Context, id string) (resource.Record, error)
	DuplicateForm(ctx context.Context, id string, filters map[string]string) (resource.Record, error)
	CreateForm(ctx context.Context, filters map[string]string) (resource.Record, error)
	ListTitleAction(ctx context.Context, view resource.ListContext) (resource.ListTitleAction, error)
	ValidateListQuery(query resource.Query) error
	Count(ctx context.Context) (int, error)
	Pagination() datagrid.Pagination
	ModelType() reflect.Type
	SearchChoices(ctx context.Context, id string, op resource.Operation, key, term string) ([]resource.Choice, error)
	UpdateWithOutcome(ctx context.Context, id string, mutation resource.Mutation) (resource.UpdateOutcome, error)
	UpdateRecord(ctx context.Context, id string, command resource.UpdateCommand) (resource.UpdateOutcome, error)
	Restore(ctx context.Context, id, revision string) error
	RestoreMany(ctx context.Context, records []resource.RevisionedID) error
	TrashMany(ctx context.Context, records []resource.RevisionedID) error
}

type binding struct {
	projection *relationProjection
	field      resource.Field
	index      []int
	typ        reflect.Type
	relation   bool
	aggregate  bool
	ruleDriver bool
	custom     bool
	choices    map[string]string
}

type store[T any] struct {
	wizard             *wizardPlan
	observe            func(context.Context, string) context.Context
	slugs              []slugPlan
	sections           map[string]editSection
	reactive           *reactivePlan[T]
	parentFields       map[string]binding
	groups             []boundGroup[T]
	initialValues      map[string]any
	inlineVideos       map[string]resource.Upload
	pagination         datagrid.Pagination
	descriptor         resource.Descriptor
	knownFields        map[string]bool
	fields             []binding
	relations          []relationBinding[T]
	many               []manyBinding[T]
	morphs             []morphBinding[T]
	managers           []boundManager[T]
	listTooltips       []listFormatter[T]
	listText           []listFormatter[T]
	listLinks          []listLink[T]
	projectedRelations []string
	aggregates         []aggregateSpec
	filters            []filterBinding[T]
	key                binding
	revision           binding
	options            Options[T]
	bulkUpdates        []resource.BulkUpdate
	batchEdit          []binding
	galleries          map[string]*boundGallery
	recordActions      []boundAction[T]
	lastWriteWins      bool
	deletedAt          binding
}

var (
	publicKey   = identifier.Field
	resourceKey = identifier.Resource
	textID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
)

// Compile validates a resource against Laravel's field mappings and policies.
func Compile[T any](def resource.Definition[T], options Options[T]) (Compiled, error) {
	if !resourceKey.MatchString(def.Key) || strings.TrimSpace(def.Title) == "" {
		return nil, fmt.Errorf("resource %q requires a route-safe key and title", def.Key)
	}
	if options.Scope == nil || options.Authorize == nil {
		return nil, fmt.Errorf("resource %q requires a scope and authorization policy", def.Key)
	}
	if (options.AccessScopes == nil) != (options.AccessScopeQuery == nil) {
		return nil, fmt.Errorf("resource %q requires both RBAC scope adapters", def.Key)
	}
	if err := validateChoiceSearchFields(def.Fields); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	compiled, err := compileModel(def, options)
	if err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}

	if err := compiled.compileForm(nil); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.compileWizard(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.compileSections(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.bindRecordActions(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.compileBatchEdit(def.BatchEdit); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.bindHistory(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.bindExport(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	if err := compiled.bindImport(); err != nil {
		return nil, fmt.Errorf("resource %s: %w", def.Key, err)
	}
	return compiled, nil
}

func validateCursorSortFields(paging datagrid.Pagination, fields []binding) error {
	if paging.Strategy != datagrid.Cursor {
		return nil
	}
	for _, field := range fields {
		if field.field.Sortable && (field.field.Nullable || field.typ.Kind() == reflect.Pointer || len(field.index) != 1) {
			return fmt.Errorf("cursor pagination requires non-null direct sort fields: %s", field.field.Key)
		}
	}
	return nil
}

func buildResourceDescriptor[T any](
	def resource.Definition[T], versioned bool, fields []binding,
	galleries map[string]*boundGallery, galleryPositions []int, filters []filterBinding[T],
) resource.Descriptor {
	descriptor := resource.Descriptor{
		Snapshot:        def.Concurrency.Snapshot,
		BulkRestore:     def.BulkRestore,
		BulkTrash:       def.BulkTrash,
		ForceDelete:     def.ForceDelete,
		BulkForceDelete: def.BulkForceDelete,
		CompactActions:  def.CompactActions,
		Key:             def.Key, Title: def.Title, DirectView: def.DirectView, Versioned: versioned, SoftDelete: def.SoftDelete,
		Titles: maps.Clone(def.Titles), Fields: make([]resource.Field, 0, len(fields)+len(galleryPositions)),
		Filters: make([]resource.Filter, 0, len(filters)), Navigation: def.Navigation,
	}
	for _, field := range fields {
		metadata := field.field
		metadata.Initial = nil
		metadata.ListTooltip = nil
		metadata.ListText = nil
		metadata.ListLink = nil
		metadata.Options = nil
		descriptor.Fields = append(descriptor.Fields, metadata)
	}
	for _, idx := range galleryPositions {
		descriptor.Fields = append(descriptor.Fields, galleries[def.Fields[idx].Key].field)
	}
	for _, filter := range filters {
		descriptor.Filters = append(descriptor.Filters, filter.descriptor)
	}
	if def.SoftDelete {
		descriptor.Filters = append(descriptor.Filters, resource.Filter{
			Key:    trashKey,
			Kind:   resource.Select,
			Label:  "Deleted",
			Labels: map[string]string{"ru": "Удалённые"},
			Choices: []resource.Choice{
				{Value: string(resource.TrashedWith), Label: "With deleted"},
				{Value: string(resource.TrashedOnly), Label: "Deleted only"},
			},
		})
	}
	return descriptor
}

func compileModel[T any](def resource.Definition[T], options Options[T]) (*store[T], error) {
	typ := reflect.TypeFor[T]()
	columns, err := mappedColumns(typ)
	if err != nil {
		return nil, err
	}
	key, err := primaryKey(typ, columns, def.PrimaryKeyColumn)
	if err != nil {
		return nil, err
	}
	revision, err := revisionField(typ, def.Concurrency, columns, key)
	if err != nil {
		return nil, err
	}
	def.Fields, err = translationFields(def, options.Translations)
	if err != nil {
		return nil, err
	}
	regularFields, galleries, galleryPositions, err := extractGalleryFields(def.Fields, revision.typ != nil)
	if err != nil {
		return nil, err
	}
	fields, aggregates, err := compileFieldsWithAggregates[T](
		withRelationFields(regularFields, options.Relations, columns), columns, key, revision,
	)
	if err != nil {
		return nil, err
	}
	if err := bindPrecognition(fields, &options, def.Presentation); err != nil {
		return nil, err
	}
	if err := validateResourceConnection(def, options, fields); err != nil {
		return nil, err
	}
	if err := validateWriteMode(def, options, fields); err != nil {
		return nil, err
	}
	filters, err := compileFilters(fields, options.Filters, options.DefaultFilters)
	if err != nil {
		return nil, err
	}
	if err := validateDefaultFilters(filters, options.DefaultFilters); err != nil {
		return nil, err
	}
	options.DefaultFilters = maps.Clone(options.DefaultFilters)
	deletedAt, err := compileTrash(def, options, columns, fields, filters, revision)
	if err != nil {
		return nil, err
	}
	paging, err := def.Pagination.Normalize()
	if err != nil {
		return nil, err
	}
	if err := validateCursorSortFields(paging, fields); err != nil {
		return nil, err
	}
	if err := validateFieldSummaries(fields); err != nil {
		return nil, err
	}
	bulkUpdates, err := compileBulkUpdates(def.BulkUpdates, fields, revision.typ != nil, options.Update != nil)
	if err != nil {
		return nil, err
	}
	listTooltips, err := compileTooltips[T](fields)
	if err != nil {
		return nil, err
	}
	listText, err := compileListFormatters[T](fields)
	if err != nil {
		return nil, err
	}
	listLinks, err := compileListLinks[T](fields)
	if err != nil {
		return nil, err
	}
	descriptor := buildResourceDescriptor(def, revision.typ != nil, fields, galleries, galleryPositions, filters)

	relations, many, morphs, err := compileSelectors(&descriptor, key.field.Column, options.Relations, fields, columns, bulkUpdates)
	if err != nil {
		return nil, err
	}
	if err := checkMorphRevisionCollisions(morphs, revision.field.Column); err != nil {
		return nil, err
	}
	if err := compileFormPresentation(&descriptor, def.Presentation, def.OverflowActions, options.Repeaters); err != nil {
		return nil, err
	}
	if err := validateGridQueries(descriptor, paging); err != nil {
		return nil, err
	}
	if err := validateFormFeatures(descriptor, fields); err != nil {
		return nil, err
	}
	slugs, err := compileSlugs(fields, descriptor.Presentation)
	if err != nil {
		return nil, err
	}
	initial, err := compileInitialValues(fields, filters)
	if err != nil {
		return nil, err
	}

	knownFields := make(map[string]bool, len(descriptor.Fields))
	for _, field := range descriptor.Fields {
		knownFields[field.Key] = true
		for _, pf := range field.PivotFields {
			knownFields[field.Key+"."+pf.Key] = true
		}
	}

	return &store[T]{
		slugs:         slugs,
		initialValues: initial, many: many, morphs: morphs, galleries: galleries,
		pagination: paging, descriptor: descriptor, knownFields: knownFields, fields: fields, relations: relations,
		listTooltips: listTooltips, listText: listText, listLinks: listLinks,
		key: key, revision: revision, options: options, filters: filters, bulkUpdates: bulkUpdates,
		projectedRelations: projectedRelationNames(fields),
		aggregates:         aggregates,
		lastWriteWins:      def.Concurrency.LastWriteWins, deletedAt: deletedAt,
	}, nil
}

func mappedColumns(typ reflect.Type) (columns map[string]binding, err error) {
	if typ.Kind() != reflect.Struct {
		return nil, fmt.Errorf("model %s must be a struct", typ)
	}
	// db.Fields panics for malformed db:"...,embed" tags.
	defer func() {
		if failure := recover(); failure != nil {
			columns, err = nil, fmt.Errorf("invalid Laravel model mapping: %v", failure)
		}
	}()
	columns = make(map[string]binding)
	for _, field := range db.Fields(typ) {
		if _, exists := columns[field.Column]; exists {
			return nil, fmt.Errorf("column %q is mapped more than once", field.Column)
		}
		columns[field.Column] = binding{
			field: resource.Field{Column: field.Column}, index: field.Index, typ: typ.FieldByIndex(field.Index).Type,
		}
	}

	return columns, nil
}

func hasPointerStep(typ reflect.Type, index []int) bool {
	curr := typ
	for _, step := range index[:len(index)-1] {
		f := curr.Field(step)
		if f.Type.Kind() == reflect.Pointer {
			return true
		}
		curr = f.Type
	}
	return false
}

func primaryKey(typ reflect.Type, columns map[string]binding, pkColumn string) (binding, error) {
	id, hasID := typ.FieldByName("ID")
	if pkColumn != "" {
		column, exists := columns[pkColumn]
		if !exists {
			return binding{}, fmt.Errorf("primary key column %q is not mapped on %s", pkColumn, typ)
		}
		if hasPointerStep(typ, column.index) {
			return binding{}, fmt.Errorf("primary key column %q on %s cannot traverse an embedded pointer", pkColumn, typ)
		}
		if column.typ.Kind() != reflect.String && !signedInteger(column.typ.Kind()) {
			return binding{}, fmt.Errorf("primary key column %q on %s must be a signed integer or string", pkColumn, typ)
		}
		column.custom = !hasID || !slices.Equal(column.index, id.Index)
		return column, nil
	}
	if !hasID {
		return binding{}, fmt.Errorf("model %s requires an ID field", typ)
	}
	if hasPointerStep(typ, id.Index) {
		return binding{}, fmt.Errorf("model %s ID field cannot traverse an embedded pointer", typ)
	}
	for _, column := range columns {
		if slices.Equal(column.index, id.Index) &&
			(column.typ.Kind() == reflect.String || signedInteger(column.typ.Kind())) {
			return column, nil
		}
	}

	return binding{}, fmt.Errorf("model %s requires an ID mapped as a signed integer or string", typ)
}

func revisionField(typ reflect.Type, mode resource.Concurrency, columns map[string]binding, key binding) (binding, error) {
	if mode.RevisionColumn == "" {
		return binding{}, nil
	}
	revision, exists := columns[mode.RevisionColumn]
	if mode.LastWriteWins || !exists || revision.typ.Kind() != reflect.Int64 || hasPointerStep(typ, revision.index) ||
		mode.RevisionColumn == key.field.Column {
		return binding{}, fmt.Errorf("revision %q requires its own int64 column without embedded pointers", mode.RevisionColumn)
	}

	return revision, nil
}

func validateWriteMode[T any](def resource.Definition[T], options Options[T], fields []binding) error {
	if def.Concurrency.Snapshot {
		if def.Concurrency.RevisionColumn != "" || def.Concurrency.LastWriteWins ||
			options.Delete != nil || len(options.Repeaters) != 0 {
			return errors.New("snapshot requires ordinary edits without another concurrency mode, deletion or repeaters")
		}
		return nil
	}
	if def.Concurrency.RevisionColumn != "" || def.Concurrency.LastWriteWins || options.Update != nil && options.Delete != nil {
		return nil
	}
	for _, field := range fields {
		if field.field.Update {
			return fmt.Errorf("field %q requires an explicit write concurrency policy", field.field.Key)
		}
	}

	return nil
}

func compileFields[T any](
	fields []resource.Field, columns map[string]binding, key, revision binding,
) ([]binding, error) {
	bound, _, err := compileFieldsWithAggregates[T](fields, columns, key, revision)
	return bound, err
}

func compileFieldsWithAggregates[T any](
	fields []resource.Field, columns map[string]binding, key, revision binding,
) ([]binding, []aggregateSpec, error) {
	aggMap, aggErrs := aggregateFields(reflect.TypeFor[T]())
	result := make([]binding, 0, len(fields))
	var aggregates []aggregateSpec
	seen := make(map[string]bool, len(fields))
	writable := make(map[string]bool, len(fields))
	for _, declared := range fields {
		if seen[declared.Key] {
			return nil, nil, fmt.Errorf("field %q must have a unique public key", declared.Key)
		}
		seen[declared.Key] = true
		colKey := declared.Column
		if colKey == "" {
			colKey = declared.Key
		}
		if _, isPhysical := columns[colKey]; !isPhysical {
			if aggErr, hasErr := aggErrs[colKey]; hasErr {
				return nil, nil, fmt.Errorf("field %q: %w", declared.Key, aggErr)
			}
			if spec, isAgg := aggMap[colKey]; isAgg {
				field, bound, err := compileAggregateField(declared, spec)
				if err != nil {
					return nil, nil, fmt.Errorf("field %q: %w", declared.Key, err)
				}
				result = append(result, field)
				aggregates = append(aggregates, bound)
				continue
			}
		}
		field, err := compileResourceField[T](declared, columns, key, revision)
		if err != nil {
			return nil, nil, fmt.Errorf("field %q: %w", declared.Key, err)
		}
		if err := compileRating[T](&field); err != nil {
			return nil, nil, fmt.Errorf("field %q: %w", declared.Key, err)
		}
		if declared.Create || declared.Update {
			if writable[field.field.Column] {
				return nil, nil, fmt.Errorf("field %q duplicates writable column %q", declared.Key, field.field.Column)
			}
			writable[field.field.Column] = true
		}
		result = append(result, field)
	}

	if err := validateUploadFilenameFields(result); err != nil {
		return nil, nil, err
	}
	return result, aggregates, nil
}

func compileField(declared resource.Field, columns map[string]binding, key, revision binding) (binding, error) {
	if declared.Column == "" {
		declared.Column = declared.Key
	}
	column, exists := columns[declared.Column]
	if !exists {
		return binding{}, fmt.Errorf("column %q is not mapped by the Laravel model. "+
			"Check its db tag or use fields.Column to keep the public key", declared.Column)
	}
	if declared.Create || declared.Update {
		if declared.Column == key.field.Column || declared.Column == revision.field.Column {
			return binding{}, fmt.Errorf("column %q belongs to record identity or revision", declared.Column)
		}
	}
	if err := validateFieldAccessFlags(declared); err != nil {
		return binding{}, err
	}
	if declared.Label == "" {
		declared.Label = declared.Key
	}
	declared.Labels = maps.Clone(declared.Labels)
	declared.Slug = cloneSlug(declared.Slug)
	if declared.ToggleFilter.DefaultChecked {
		return binding{}, errors.New("default checked state requires a scope toggle and a resource default filter")
	}
	if toggle := declared.ToggleFilter; toggle.Kind != "" || toggle.Key != "" || toggle.Label != "" || len(toggle.Labels) != 0 {
		if !declared.Read || declared.Kind != resource.Boolean {
			return binding{}, errors.New("toggle filter requires a readable boolean field")
		}
		if toggle.Kind != resource.Toggle || !publicKey.MatchString(toggle.Key) || strings.TrimSpace(toggle.Label) == "" {
			return binding{}, errors.New("toggle filter requires a valid key and label")
		}
		declared.ToggleFilter.Labels = maps.Clone(toggle.Labels)
	}

	typ := column.typ
	declared.Nullable = typ.Kind() == reflect.Pointer
	if declared.Nullable {
		typ = typ.Elem()
	}
	choices, err := compileChoiceOptions(declared, typ)
	if err != nil {
		return binding{}, err
	}
	column.choices = choices
	declared.Options = slices.Clone(declared.Options)
	declared.Badges = resource.CloneBadges(declared.Badges)
	if err := validateBadges(declared); err != nil {
		return binding{}, err
	}
	if !validTextLimit(declared) {
		return binding{}, fmt.Errorf("field %q: MaxLength requires a positive limit on a text input", declared.Key)
	}
	if err := validateRichTextField(declared); err != nil {
		return binding{}, err
	}
	if err := validateFieldDisplay(declared); err != nil {
		return binding{}, err
	}
	if err := normalizeUpload(&declared, typ); err != nil {
		return binding{}, err
	}
	column.field = declared

	return column, nil
}

func checkMorphRevisionCollisions[T any](morphs []morphBinding[T], revCol string) error {
	if revCol == "" {
		return nil
	}
	for _, m := range morphs {
		if m.typeCol.field.Column == revCol || m.idCol.field.Column == revCol {
			return fmt.Errorf("morph_to %q cannot collide with revision column %q", m.field.Key, revCol)
		}
	}
	return nil
}

func validateFieldAccessFlags(declared resource.Field) error {
	if declared.Filter && !declared.Read {
		return errors.New("filtering requires read access")
	}
	if declared.Sortable && !declared.Read {
		return errors.New("sorting requires read access")
	}
	if declared.ColSpan != 0 && declared.ColSpan != -1 && (declared.ColSpan < 1 || declared.ColSpan > 3) {
		return fmt.Errorf("ColSpan must be 1, 2, 3, or -1 (full), got %d", declared.ColSpan)
	}
	return nil
}

func validTextLimit(f resource.Field) bool {
	if f.MaxLength == 0 {
		return !f.Counter && !f.StrictLimit
	}
	return f.MaxLength > 0 &&
		(f.Kind == resource.Text || f.Kind == resource.Textarea || f.Kind == resource.Markdown || f.Kind == resource.Code) &&
		f.Upload == nil && f.Component == ""
}

func normalizeUpload(field *resource.Field, typ reflect.Type) error {
	if field.Upload == nil {
		return nil
	}
	if typ != reflect.TypeFor[string]() {
		return errors.New("file fields require string or *string")
	}
	settings := *field.Upload
	settings.MediaTypes = slices.Clone(settings.MediaTypes)
	if settings.Mode == "" {
		settings.Mode = resource.Multipart
	}
	switch settings.Mode {
	case resource.Multipart:
		if settings.Resumable != nil {
			return errors.New("ordinary file uploads cannot use a TUS provider")
		}
	case resource.TUS:
		if settings.Resumable == nil || settings.Directory == "" || field.Create || !field.Update {
			return errors.New("TUS requires an upload provider, a storage prefix and an existing record")
		}
	default:
		return errors.New("unsupported file upload mode")
	}
	if field.Kind != resource.Text || (!field.Create && !field.Update) ||
		field.Sortable || field.Searchable || field.Filter {
		return errors.New("a file field requires a writable string and cannot be searched, filtered or sorted")
	}
	switch settings.Preview {
	case "", "image", "audio", "video", resource.PreviewMedia:
	default:
		return errors.New("unsupported file preview")
	}
	if settings.MaxBytes <= 0 || len(settings.MediaTypes) == 0 {
		return errors.New("a file field requires a size limit and explicit media types")
	}
	if !validUploadDirectory(settings.Directory) {
		return errors.New("file directory must be a normalized disk-relative prefix")
	}
	if err := validateUploadMedia(settings.MediaTypes, settings.Preview); err != nil {
		return err
	}
	field.Upload = &settings
	return nil
}

func validateUploadMedia(types []string, preview string) error {
	for _, value := range types {
		kind, params, err := mime.ParseMediaType(value)
		if err != nil || kind != value || len(params) != 0 || !strings.Contains(kind, "/") || strings.Contains(kind, "*") {
			return fmt.Errorf("invalid file media type %q", value)
		}
		if preview != "" && preview != resource.PreviewMedia &&
			(!strings.HasPrefix(kind, preview+"/") || kind == "image/svg+xml") {
			return fmt.Errorf("file media type %q does not support the requested preview", value)
		}
	}
	return nil
}

func validUploadDirectory(name string) bool {
	return name == "" || (name != "." && fs.ValidPath(name) &&
		!strings.Contains(name, "\\") && !strings.ContainsFunc(name, unicode.IsControl))
}

func validateFieldDisplay(field resource.Field) error {
	switch field.Display {
	case "":
		return nil
	case resource.Avatar, resource.Image:
		if field.Read && field.Kind == resource.Text {
			return nil
		}
	}
	return fmt.Errorf("display %q requires a readable text field and a supported display type", field.Display)
}

func compatibleKind(kind string, goKind reflect.Kind) error {
	switch kind {
	case resource.Text, resource.Textarea, resource.HTML, resource.Select, resource.RichText,
		resource.Color, resource.Markdown, resource.Code:
		if goKind == reflect.String {
			return nil
		}
	case resource.Boolean:
		if goKind == reflect.Bool {
			return nil
		}
	case resource.Integer:
		if signedInteger(goKind) {
			return nil
		}
	}

	return fmt.Errorf("kind %q does not support Go type %s", kind, goKind)
}

func signedInteger(kind reflect.Kind) bool {
	return kind >= reflect.Int && kind <= reflect.Int64
}

func (s *store[T]) Definition() resource.Descriptor {
	descriptor := s.descriptor
	descriptor.Presentation = clonePresentation(descriptor.Presentation)
	descriptor.Titles = maps.Clone(descriptor.Titles)
	descriptor.Fields = slices.Clone(descriptor.Fields)
	for i := range descriptor.Fields {
		descriptor.Fields[i].Slug = cloneSlug(descriptor.Fields[i].Slug)
		descriptor.Fields[i].LiveRules = slices.Clone(descriptor.Fields[i].LiveRules)
		descriptor.Fields[i].Labels = maps.Clone(descriptor.Fields[i].Labels)
		descriptor.Fields[i].Summaries = slices.Clone(descriptor.Fields[i].Summaries)
		descriptor.Fields[i].Badges = resource.CloneBadges(descriptor.Fields[i].Badges)
		descriptor.Fields[i].Tree = resource.CloneTree(descriptor.Fields[i].Tree)
		descriptor.Fields[i].Gallery = resource.CloneGalleryUpload(descriptor.Fields[i].Gallery)
		if af := descriptor.Fields[i].ActionFile; af != nil {
			cloned := *af
			cloned.MediaTypes = slices.Clone(af.MediaTypes)
			descriptor.Fields[i].ActionFile = &cloned
		}
		if len(descriptor.Fields[i].MorphTargets) > 0 {
			targets := slices.Clone(descriptor.Fields[i].MorphTargets)
			for j := range targets {
				targets[j].Labels = maps.Clone(targets[j].Labels)
			}
			descriptor.Fields[i].MorphTargets = targets
		}
		if kv := descriptor.Fields[i].KeyValue; kv != nil {
			cloned := *kv
			descriptor.Fields[i].KeyValue = &cloned
		}
		if codeCfg := descriptor.Fields[i].Code; codeCfg != nil {
			cloned := *codeCfg
			descriptor.Fields[i].Code = &cloned
		}
		if rep := descriptor.Fields[i].JSONRepeater; rep != nil {
			descriptor.Fields[i].JSONRepeater = cloneJSONRepeaterConfig(rep)
		}
		if tagsCfg := descriptor.Fields[i].Tags; tagsCfg != nil {
			cloned := *tagsCfg
			cloned.Suggestions = slices.Clone(tagsCfg.Suggestions)
			descriptor.Fields[i].Tags = &cloned
		}
		if len(descriptor.Fields[i].PivotFields) > 0 {
			descriptor.Fields[i].PivotFields = clonePivotFields(descriptor.Fields[i].PivotFields)
		}
		if qc := descriptor.Fields[i].QuickCreate; qc != nil {
			cloned := *qc
			cloned.Fields = slices.Clone(qc.Fields)
			descriptor.Fields[i].QuickCreate = &cloned
		}
		if input := descriptor.Fields[i].TranslationInput; input != nil {
			cloned := *input
			descriptor.Fields[i].TranslationInput = &cloned
		}
		if settings := descriptor.Fields[i].RichTextUpload; settings != nil {
			binding := *settings
			descriptor.Fields[i].RichTextUpload = &binding
		}
		if settings := descriptor.Fields[i].Upload; settings != nil {
			upload := *settings
			upload.MediaTypes = slices.Clone(settings.MediaTypes)
			descriptor.Fields[i].Upload = &upload
		}
		descriptor.Fields[i].ToggleFilter.Labels = maps.Clone(descriptor.Fields[i].ToggleFilter.Labels)
	}
	descriptor.Filters = slices.Clone(descriptor.Filters)
	descriptor.BatchEdit = slices.Clone(descriptor.BatchEdit)
	for i := range descriptor.Filters {
		descriptor.Filters[i].Labels = maps.Clone(descriptor.Filters[i].Labels)
		descriptor.Filters[i].Choices = slices.Clone(descriptor.Filters[i].Choices)
	}

	return descriptor
}

func cloneJSONRepeaterConfig(rep *resource.JSONRepeaterConfig) *resource.JSONRepeaterConfig {
	cloned := *rep
	cloned.Fields = make([]resource.Field, len(rep.Fields))
	var choices map[string][]resource.Choice
	if len(rep.Choices) > 0 {
		choices = make(map[string][]resource.Choice, len(rep.Choices))
		for k, list := range rep.Choices {
			choices[k] = slices.Clone(list)
		}
	}
	for j, sf := range rep.Fields {
		sf.Labels = maps.Clone(sf.Labels)
		sf.Options = slices.Clone(sf.Options)
		if len(sf.Options) > 0 {
			if choices == nil {
				choices = make(map[string][]resource.Choice)
			}
			if _, exists := choices[sf.Key]; !exists {
				choices[sf.Key] = slices.Clone(sf.Options)
			}
		}
		cloned.Fields[j] = sf
	}
	cloned.Choices = choices
	return &cloned
}

func (s *store[T]) Pagination() datagrid.Pagination {
	p := s.pagination
	p.Sizes = slices.Clone(p.Sizes)
	return p
}
