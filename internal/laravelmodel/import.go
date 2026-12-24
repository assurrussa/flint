package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/telemetry"
)

type (
	importAlias      struct{ key, projection string }
	importResolution struct{ key, target, column string }
	importLength     struct {
		key   string
		chars int
	}
	importLookup func(context.Context, []string, bool) (map[string]string, error)
)

type importColumn struct {
	key string
	binding
	target      Compiled
	resolve     importLookup
	maxChars    int
	createMatch *binding
}

// ImportOptions declares a bounded model-backed preview. Configuration is frozen at registration.
type ImportOptions[T any] struct {
	observer              telemetry.ImportObserver
	derivedSlugs          []slugPlan
	planFields            []string
	fields, match, unique []string
	aliases               []importAlias
	relations             []importResolution
	lengths               []importLength
	create, update, apply bool
	queue                 bool
	createMatches         []importAlias
	formats               []excel.Format
	policy                func(context.Context) error
	maxRows               int
	maxBytes              int64
	limitsSet             bool
	columns               map[string]*importColumn
}

// Observe measures reads, batch validation and writes for this import.
func (o *ImportOptions[T]) Observe(observer telemetry.ImportObserver) *ImportOptions[T] {
	o.observer = observer
	return o
}

// Fields declares required public input keys in display order.
func (o *ImportOptions[T]) Fields(keys ...string) *ImportOptions[T] {
	o.fields = slices.Clone(keys)
	return o
}

// MatchField binds a match-only key to a readable has_one text projection.
func (o *ImportOptions[T]) MatchField(key, projection string) *ImportOptions[T] {
	o.aliases = append(o.aliases, importAlias{key, projection})
	return o
}

// ResolveBy looks up an explicit belongs-to field by an exact, readable text field of the target resource.
func (o *ImportOptions[T]) ResolveBy(key, target, field string) *ImportOptions[T] {
	o.relations = append(o.relations, importResolution{key, target, field})
	return o
}

// MatchBy identifies one existing record by the combined values of these keys.
func (o *ImportOptions[T]) MatchBy(keys ...string) *ImportOptions[T] {
	o.match = slices.Clone(keys)
	return o
}

// Unique requires each listed field to be individually unique, including records in the trash.
func (o *ImportOptions[T]) Unique(keys ...string) *ImportOptions[T] {
	o.unique = slices.Clone(keys)
	return o
}

// MaxLength limits one or more text inputs by character count after normalization.
func (o *ImportOptions[T]) MaxLength(chars int, keys ...string) *ImportOptions[T] {
	for _, key := range keys {
		o.lengths = append(o.lengths, importLength{key, chars})
	}
	return o
}

// AllowCreate permits predicting a create when there is no match.
func (o *ImportOptions[T]) AllowCreate() *ImportOptions[T] {
	o.create = true
	return o
}

// AllowUpdate permits predicting an update for a single authorized match.
func (o *ImportOptions[T]) AllowUpdate() *ImportOptions[T] {
	o.update = true
	return o
}

// AllowApply opts into confirmed, transactional writes. The model must have
// revisions, history and database uniqueness for the declared match key.
func (o *ImportOptions[T]) AllowApply() *ImportOptions[T] {
	o.apply = true
	return o
}

// AllowQueue enables background previews and, with AllowApply, confirmed
// writes. Separate writers need the execution table from ImportMigrations.
func (o *ImportOptions[T]) AllowQueue() *ImportOptions[T] {
	o.queue = true
	return o
}

// CreateMatchField initializes the nullable text column underlying a read-only
// MatchField projection on creation only. It never enables general form writes.
func (o *ImportOptions[T]) CreateMatchField(key, column string) *ImportOptions[T] {
	o.createMatches = append(o.createMatches, importAlias{key, column})
	return o
}

// Formats restricts the input formats. The default accepts CSV and XLSX.
func (o *ImportOptions[T]) Formats(formats ...excel.Format) *ImportOptions[T] {
	o.formats = append([]excel.Format{}, formats...)
	return o
}

// Authorize adds a host policy. This is required when Access is absent.
func (o *ImportOptions[T]) Authorize(policy func(context.Context) error) *ImportOptions[T] {
	o.policy = policy
	return o
}

// Limits sets the maximum number of data rows and encoded file bytes.
func (o *ImportOptions[T]) Limits(rows int, size int64) *ImportOptions[T] {
	o.maxRows, o.maxBytes, o.limitsSet = rows, size, true
	return o
}

func (s *store[T]) bindImport() error {
	if s.options.Import == nil {
		return nil
	}
	o := *s.options.Import
	if s.HasReactiveForm() {
		return errors.New("import requires a resource without reactive fields or repeaters")
	}
	if err := o.defaults(); err != nil {
		return err
	}
	o.fields, o.match, o.unique = slices.Clone(o.fields), slices.Clone(o.match), slices.Clone(o.unique)
	o.relations, o.aliases = slices.Clone(o.relations), slices.Clone(o.aliases)
	o.columns = make(map[string]*importColumn, len(o.fields))
	s.options.Import = &o
	for _, key := range o.fields {
		b, ok := s.importField(key)
		if !ok || !publicKey.MatchString(key) || o.columns[key] != nil {
			return fmt.Errorf("invalid or duplicate import field %q", key)
		}
		o.columns[key] = &importColumn{key: key, binding: b}
	}
	o.planFields = slices.Clone(o.fields)
	for _, p := range s.slugs {
		key := p.target.field.Key
		if !o.create || !p.target.field.Create || o.columns[key] != nil ||
			!slices.ContainsFunc(p.sources, func(b binding) bool { return o.columns[b.field.Key] != nil }) {
			continue
		}
		o.derivedSlugs = append(o.derivedSlugs, p)
		o.columns[key] = &importColumn{key: key, binding: p.target}
		o.planFields = append(o.planFields, key)
	}
	if err := o.validateKeys(); err != nil {
		return err
	}
	if err := s.bindImportApply(); err != nil {
		return err
	}
	for _, limit := range o.lengths {
		c := o.columns[limit.key]
		if c == nil || c.maxChars != 0 || limit.chars < 1 || c.field.Kind != resource.Text && c.field.Kind != resource.Textarea {
			return fmt.Errorf("invalid import length limit for %q", limit.key)
		}
		c.maxChars = limit.chars
	}
	o.lengths = nil
	for _, b := range s.fields {
		if o.create && b.field.Create && b.field.Required && o.columns[b.field.Key] == nil {
			return fmt.Errorf("missing required import field %q", b.field.Key)
		}
	}
	return nil
}

func (o *ImportOptions[T]) defaults() error {
	if len(o.fields) == 0 || len(o.fields) > 64 || len(o.match) == 0 || (!o.create && !o.update) {
		return errors.New("import requires 1–64 fields, a match key and at least one operation")
	}
	if !o.limitsSet {
		o.maxRows, o.maxBytes = 5000, 5<<20
	}
	if o.maxRows < 1 || o.maxBytes < 1 || o.maxBytes > 1<<30 {
		return errors.New("invalid import limits")
	}
	if o.formats == nil {
		o.formats = []excel.Format{excel.CSV, excel.XLSX}
	}
	if len(o.formats) == 0 {
		return errors.New("missing import formats")
	}
	for i, format := range o.formats {
		if format != excel.CSV && format != excel.XLSX || slices.Contains(o.formats[:i], format) {
			return fmt.Errorf("invalid or duplicate import format %q", format)
		}
	}
	o.formats = slices.Clone(o.formats)
	return nil
}

func (s *store[T]) importField(key string) (binding, bool) {
	o := s.options.Import
	for _, alias := range o.aliases {
		if alias.key == key {
			if slices.ContainsFunc(s.fields, func(b binding) bool { return b.field.Key == key }) {
				return binding{}, false
			}
			return s.importProjection(alias.projection)
		}
	}
	for _, b := range s.fields {
		if b.field.Key != key {
			continue
		}
		writable := (!o.create || b.field.Create) && (!o.update || b.field.Update)
		supported := b.relation || b.field.Kind == resource.Text || b.field.Kind == resource.Integer ||
			b.field.Kind == resource.Select || b.field.Kind == resource.Boolean || b.field.Kind == resource.Textarea
		return b, writable && supported && !b.customInitialDecoder() && b.field.Upload == nil
	}
	return binding{}, false
}

func (s *store[T]) importProjection(key string) (binding, bool) {
	for _, b := range s.fields {
		if b.field.Key == key && b.projection != nil {
			// A belongs_to lookup must go through ResolveBy and both resources' policies.
			related := reflect.TypeFor[T]().FieldByIndex(b.projection.index)
			kind, _, _ := strings.Cut(related.Tag.Get("model"), ",")
			return b, kind == hasOneKind && related.Type.Kind() == reflect.Pointer && importVisible(b.field)
		}
	}
	return binding{}, false
}

func (o *ImportOptions[T]) validateKeys() error {
	for i, key := range o.match {
		c := o.columns[key]
		if c == nil || !slices.Contains(o.fields, key) || !c.searchable() || slices.Contains(o.match[:i], key) {
			return fmt.Errorf("invalid import match key %q", key)
		}
	}
	for i, key := range o.unique {
		c := o.columns[key]
		if c == nil || c.projection != nil || c.relation || !c.searchable() || slices.Contains(o.unique[:i], key) {
			return fmt.Errorf("invalid unique import field %q", key)
		}
	}
	for i, a := range o.aliases {
		if !slices.Contains(o.match, a.key) || slices.ContainsFunc(o.aliases[:i], func(b importAlias) bool {
			return b.key == a.key || b.projection == a.projection
		}) {
			return fmt.Errorf("invalid import match projection %q", a.key)
		}
	}
	return nil
}

// Lookups must not turn a hidden value or a redacting formatter into a search oracle.
func (c *importColumn) searchable() bool {
	// Belongs-to fields can be displayed through a projection. Check the
	// corresponding resource and physical column when targets are bound.
	return c.projection != nil || c.relation || c.readablePrimitive() && !c.field.HideOnIndex
}

func importVisible(f resource.Field) bool {
	return f.Read && !f.HideOnIndex && f.ListText == nil && f.Component == "" && f.Display == ""
}

func (s *store[T]) ImportFormats() []excel.Format {
	if s.options.Import == nil {
		return nil
	}
	return slices.Clone(s.options.Import.formats)
}

func (s *store[T]) ImportMaxBytes() int64 {
	if s.options.Import == nil {
		return 0
	}
	return s.options.Import.maxBytes
}

func (s *store[T]) CanQueueImport() bool {
	return s.options.Import != nil && s.options.Import.queue
}

// ImportConnection is nil when the panel owns the import receipts.
func (s *store[T]) ImportConnection() *db.DB { return s.options.Connection }

// Force reads to the writer on both connections. Keeping the declared
// handle also preserves transaction identity for scopes using On.
func (s *store[T]) importWriter(ctx context.Context) (context.Context, error) {
	if s.options.Connection == nil {
		return db.Writer(ctx), nil
	}
	return s.writeContext(panelstore.OperationWriter(ctx))
}

// PrepareImport binds validation to the same authorized context as the requesting transport.
func (s *store[T]) PrepareImport(ctx context.Context) (func(importing.Request) (importing.Preview, error), error) {
	if err := s.authorizeImport(ctx); err != nil {
		return nil, err
	}
	return func(req importing.Request) (importing.Preview, error) {
		if !slices.Contains(s.options.Import.formats, req.Format) {
			return importing.Preview{}, importing.ErrInvalid
		}
		writer, err := s.importWriter(ctx)
		if err != nil {
			return importing.Preview{}, err
		}
		fp, allowed, err := s.importSchemaFor(writer)
		if err != nil {
			return importing.Preview{}, err
		}
		return s.previewImportFor(writer, req, s.options.Import.inputFieldsFor(allowed), allowed, fp)
	}, nil
}

func (s *store[T]) importSchemaFor(ctx context.Context) (resolvedFieldPolicy, []string, error) {
	o := s.options.Import
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resolvedFieldPolicy{}, nil, err
	}
	if !fp.restricted {
		return fp, o.fields, nil
	}
	for _, key := range o.match {
		if !fp.canRead(o.columns[key].field) {
			return resolvedFieldPolicy{}, nil, resource.ErrForbidden
		}
	}
	for _, key := range o.unique {
		if !fp.canRead(o.columns[key].field) {
			return resolvedFieldPolicy{}, nil, resource.ErrForbidden
		}
	}
	allowed := make([]string, 0, len(o.fields))
	hasWritable := false
	for _, key := range o.fields {
		col := o.columns[key]
		if col.projection != nil {
			if fp.canRead(col.field) {
				allowed = append(allowed, key)
			}
			continue
		}
		writable := o.create && fp.canCreate(col.field) || o.update && fp.canUpdate(col.field)
		if writable {
			hasWritable = true
			allowed = append(allowed, key)
			continue
		}
		if slices.Contains(o.match, key) && fp.canRead(col.field) {
			allowed = append(allowed, key)
		}
	}
	if len(allowed) == 0 || !hasWritable {
		return resolvedFieldPolicy{}, nil, resource.ErrForbidden
	}
	return fp, allowed, nil
}

func (s *store[T]) authorizeImport(ctx context.Context) error {
	o := s.options.Import
	if o == nil || !accesscheck.AllowsMutation(ctx) || accesscheck.From(ctx) == nil && o.policy == nil {
		return resource.ErrForbidden
	}
	for _, op := range []resource.Operation{resource.List, resource.Import} {
		if err := s.Authorize(ctx, op); err != nil {
			return err
		}
	}
	if o.policy != nil {
		if err := o.policy(writeAuthorityContext(ctx)); err != nil {
			return err
		}
	}
	_, allowed, err := s.importSchemaFor(ctx)
	if err != nil {
		return err
	}
	for _, spec := range o.relations {
		if !slices.Contains(allowed, spec.key) {
			continue
		}
		target := o.columns[spec.key].target
		if target == nil {
			return resource.ErrForbidden
		}
		if err := target.Authorize(ctx, resource.List); err != nil {
			return err
		}
	}
	return nil
}

func (o *ImportOptions[T]) inputFieldsFor(allowed []string) []importing.Field {
	fields := make([]importing.Field, 0, len(allowed))
	for _, key := range allowed {
		f := o.columns[key].field
		fields = append(fields, importing.Field{Key: key, Label: f.Label, Labels: f.Labels})
	}
	return fields
}
