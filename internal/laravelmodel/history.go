package laravelmodel

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	audit "github.com/assurrussa/laravel-go-audit"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

// HistoryOptions declares a record history. Only named fields and groups are
// collected. Recording does not by itself grant permission to read the journal.
type HistoryOptions[T any] struct {
	connectionName                         string
	include                                func(context.Context, string, string) bool
	archived                               func(context.Context, T, string, string) error
	fields, mask, groups                   []string
	actions, restore, transactional, views bool
	batchVersions                          bool
	view, restorePolicy                    func(context.Context, T) error
	scope                                  func(context.Context, T) (string, error)
	external                               HistorySource
	columns                                []binding
	restorable                             []string
}

// History starts with event metadata only.
func History[T any]() *HistoryOptions[T] { return &HistoryOptions[T]{} }

// Fields permits snapshots of the named readable public scalar fields.
func (h *HistoryOptions[T]) Fields(keys ...string) *HistoryOptions[T] {
	h.fields = slices.Clone(keys)
	return h
}

// Mask replaces the specified tracked fields before they reach storage.
func (h *HistoryOptions[T]) Mask(keys ...string) *HistoryOptions[T] {
	h.mask = slices.Clone(keys)
	return h
}

// Repeaters includes the declared detail fields of named owned collections.
func (h *HistoryOptions[T]) Repeaters(keys ...string) *HistoryOptions[T] {
	h.groups = slices.Clone(keys)
	return h
}

// AuthorizeArchivedRow lets the host approve historical values of removed
// child rows. Active rows always require the repeater's current list policy.
func (h *HistoryOptions[T]) AuthorizeArchivedRow(fn func(context.Context, T, string, string) error) *HistoryOptions[T] {
	h.archived = fn
	return h
}

// TransactionalWriters confirms that every custom writer uses the current
// transaction, returns database errors and updates the supplied model.
func (h *HistoryOptions[T]) TransactionalWriters() *HistoryOptions[T] {
	h.transactional = true
	return h
}

// TrackActions includes the registered action key, never its submitted form.
func (h *HistoryOptions[T]) TrackActions() *HistoryOptions[T] {
	h.actions = true
	return h
}

// BatchVersions buffers projected entries during import, batch edit and
// fixed-value bulk updates. All entries are persisted in the same transaction
// as the mutations. Leave this disabled when hooks or policies need to read
// previous rows' history before the operation has finished.
func (h *HistoryOptions[T]) BatchVersions() *HistoryOptions[T] {
	h.batchVersions = true
	return h
}

// TrackViews opts into explicit detail-open events, without logging list reads.
func (h *HistoryOptions[T]) TrackViews() *HistoryOptions[T] {
	h.views = true
	return h
}

// Scope binds events to a stable host partition when Flint Access is absent.
func (h *HistoryOptions[T]) Scope(fn func(context.Context, T) (string, error)) *HistoryOptions[T] {
	h.scope = fn
	return h
}

// AuthorizeView adds the history permission to the existing detail checks.
func (h *HistoryOptions[T]) AuthorizeView(fn func(context.Context, T) error) *HistoryOptions[T] {
	h.view = fn
	return h
}

// AllowRestore enables restoration of eligible fields on a versioned model.
func (h *HistoryOptions[T]) AllowRestore() *HistoryOptions[T] {
	h.restore = true
	return h
}

// AuthorizeRestore supplies the additional policy for version restoration.
func (h *HistoryOptions[T]) AuthorizeRestore(fn func(context.Context, T) error) *HistoryOptions[T] {
	h.restorePolicy = fn
	return h
}

// HistoryAccess describes what the caller may see and restore right now.
// Groups lists the allowed value keys for each repeater.
type HistoryAccess struct {
	FieldsInfo                 []resource.Field
	GroupLabels                map[string]resource.Repeater
	currentRows                map[string]map[string]bool
	archived                   func(context.Context, string, string) error
	Scope, Revision            string
	Fields, Masked, Restorable []string
	Groups                     map[string][]string
	GroupFields                map[string][]resource.Field
	Current                    map[string]any
}

// CanReadRow checks current collection membership and, only when explicitly
// authorized, historical rows no longer present in the current collection.
func (a HistoryAccess) CanReadRow(ctx context.Context, key, id string) bool {
	current, ok := a.currentRows[key]
	if !ok || id == "" {
		return false
	}
	return current[id] || (a.archived != nil && a.archived(ctx, key, id) == nil)
}

// TracksViews reports whether opening a detail should emit an audit event.
func (s *store[T]) TracksViews() bool {
	return s.HasHistory() && s.options.History.views
}

// HasHistory reports whether the resource opts in, independently of the host journal.
func (s *store[T]) HasHistory() bool { return s.options.History != nil }

func (s *store[T]) bindHistory() error {
	if !s.HasHistory() {
		return nil
	}
	h := *s.options.History
	if h.connectionName != "" && !historyConnectionKey.MatchString(h.connectionName) {
		return errors.New("history connection name must be a simple key")
	}
	if h.external != nil && (h.include != nil || h.connectionName != "") {
		return errors.New("external history does not support When or ConnectionName")
	}
	if h.external != nil && h.batchVersions {
		return errors.New("external history does not support BatchVersions")
	}
	if err := validateExternalHistory(h); err != nil {
		return err
	}
	if h.restore && (!s.descriptor.Versioned || h.restorePolicy == nil || h.view == nil) {
		return errors.New("history restore requires a revision and view and restore policies")
	}
	if h.scope != nil && s.options.AccessScopes != nil {
		return errors.New("history uses the existing access scope resolver")
	}
	if h.external == nil && !h.transactional && (s.options.Create != nil || s.options.Update != nil || s.options.Delete != nil) {
		return errors.New("automatic history requires native model writers or TransactionalWriters")
	}
	for _, k := range h.mask {
		if !slices.Contains(h.fields, k) {
			return fmt.Errorf("history mask requires a tracked field %q", k)
		}
	}
	for i, k := range h.groups {
		if slices.Contains(h.groups[:i], k) || !slices.ContainsFunc(s.groups, func(g boundGroup[T]) bool { return g.groupKey() == k }) {
			return fmt.Errorf("invalid or duplicate history repeater %q", k)
		}
	}
	if err := s.bindHistoryFields(&h); err != nil {
		return err
	}
	s.options.History = &h
	return nil
}

func (s *store[T]) bindHistoryFields(h *HistoryOptions[T]) error {
	reserved := s.reservedActionColumns()
	maskedColumns := make(map[string]bool, len(h.fields))
	for i, k := range h.fields {
		n := slices.IndexFunc(s.fields, func(f binding) bool { return f.field.Key == k })
		if n < 0 || slices.Contains(h.fields[:i], k) {
			return fmt.Errorf("unknown or duplicate history field %q", k)
		}
		f := s.fields[n]
		if !f.historyField() {
			return fmt.Errorf("unsupported history field %q", k)
		}
		masked := slices.Contains(h.mask, k)
		if previous, ok := maskedColumns[f.field.Column]; ok && previous != masked {
			return fmt.Errorf("history field %q conflicts with another mask for column %q", k, f.field.Column)
		}
		maskedColumns[f.field.Column] = masked
		h.columns = append(h.columns, f)
		if h.restore && f.field.Update && !f.customInitialDecoder() && !reserved[f.field.Column] &&
			!s.actionWritesColumn(f.field.Column) && !masked {
			h.restorable = append(h.restorable, k)
		}
	}
	return nil
}

func (b binding) historyField() bool {
	return !b.aggregate && !b.field.HideOnDetail && b.readablePrimitive()
}

// Snapshots and downloads must not bypass a formatter or wire encoder
// which might intentionally withhold the original value from a reader.
func (b binding) readablePrimitive() bool {
	f := b.field
	if !f.Read || f.Upload != nil || f.Kind == resource.RichText ||
		f.Kind == resource.HTML || f.Kind == resource.JSON ||
		f.Kind == resource.KeyValue || f.Kind == resource.JSONRepeater || f.Kind == resource.Tags ||
		f.Component != "" || f.Display != "" || f.ListText != nil ||
		b.relation || b.projection != nil {
		return false
	}
	switch f.Kind {
	case resource.MultiSelect, resource.Date, resource.DateTime, resource.Decimal, resource.Float:
		// Native adapters emit explicit public wire scalars or choice keys.
		return true
	}
	t := reflect.PointerTo(b.scalarType())
	return !t.Implements(reflect.TypeFor[json.Marshaler]()) && !t.Implements(reflect.TypeFor[encoding.TextMarshaler]())
}

func (s *store[T]) historyScope(ctx context.Context, row T) (string, error) {
	if s.options.AccessScopes != nil {
		return s.exactScope(ctx, row)
	}
	if scope := s.options.History.scope; scope != nil {
		key, err := scope(writeAuthorityContext(ctx), row)
		if err == nil && strings.TrimSpace(key) == "" {
			return "", resource.ErrForbidden
		}
		return key, err
	}
	return "", nil
}

func (s *store[T]) authorizeHistory(ctx context.Context, row T) error {
	h := s.options.History
	if h == nil || h.view == nil {
		return resource.ErrForbidden
	}
	return h.view(writeAuthorityContext(ctx), row)
}

func (s *store[T]) historyRevision(row T) string {
	if revision, ok := s.version(row); ok {
		return strconv.FormatInt(revision, 10)
	}
	return ""
}

func (s *store[T]) historyRow(ctx context.Context, id string) (*T, string, error) {
	if !s.HasHistory() {
		return nil, "", resource.ErrNotFound
	}
	if s.options.Connection == nil {
		if err := s.checkMutationConnection(ctx, s.scoped(ctx)); err != nil {
			return nil, "", err
		}
	}
	row, err := s.detailRow(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if err = s.authorizeHistory(ctx, *row); err != nil {
		return nil, "", err
	}
	scope, err := s.historyScope(ctx, *row)
	return row, scope, err
}

// HistoryScope checks access to an event's subject without resolving fields,
// repeater rows or restoration permissions for the global journal.
func (s *store[T]) HistoryScope(ctx context.Context, id string) (string, error) {
	_, scope, err := s.historyRow(ctx, id)
	return scope, err
}

// HistoryAccess checks the same current row, scope and read policy as ReadRecord.
func (s *store[T]) HistoryAccess(ctx context.Context, id string) (HistoryAccess, error) {
	var result HistoryAccess
	row, scope, err := s.historyRow(ctx, id)
	if err != nil {
		return result, err
	}
	rowFP, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return result, err
	}
	h := s.options.History
	visibleCols, visibleFields, masked, current := h.accessFieldsFor(*row, rowFP)
	result = HistoryAccess{
		Scope: scope, Revision: s.historyRevision(*row), Fields: visibleFields,
		Masked: masked, Current: current,
		Groups: make(map[string][]string), GroupFields: make(map[string][]resource.Field),
		FieldsInfo: historyFieldInfo(visibleCols), GroupLabels: make(map[string]resource.Repeater),
		currentRows: make(map[string]map[string]bool),
	}
	if err := s.historyGroups(ctx, *row, &result); err != nil {
		return HistoryAccess{}, err
	}
	if h.restore && accesscheck.AllowsMutation(ctx) {
		if err := s.canRestoreHistory(ctx, row); err == nil {
			result.Restorable = s.restorableHistoryFieldsFor(rowFP)
		} else if !errors.Is(err, resource.ErrForbidden) && !errors.Is(err, resource.ErrNotFound) {
			return HistoryAccess{}, err
		}
	}
	return result, nil
}

func (h *HistoryOptions[T]) accessFieldsFor(
	row T, fp resolvedFieldPolicy,
) (cols []binding, fields, masked []string, current map[string]any) {
	if !fp.restricted {
		return h.columns, slices.Clone(h.fields), slices.Clone(h.mask), h.values(row)
	}
	cols = make([]binding, 0, len(h.columns))
	fields = make([]string, 0, len(h.fields))
	masked = slices.Clone(h.mask)
	v := reflect.ValueOf(row)
	if len(h.columns) > 0 {
		current = make(map[string]any, len(h.columns))
	}
	for _, b := range h.columns {
		if !fp.canRead(b.field) {
			if !slices.Contains(masked, b.field.Key) {
				masked = append(masked, b.field.Key)
			}
			continue
		}
		cols = append(cols, b)
		fields = append(fields, b.field.Key)
		if slices.Contains(h.mask, b.field.Key) {
			current[b.field.Key] = "***"
		} else {
			current[b.field.Key] = b.historyValue(v)
		}
	}
	return cols, fields, masked, current
}

func (s *store[T]) restorableHistoryFieldsFor(fp resolvedFieldPolicy) []string {
	h := s.options.History
	if !fp.restricted {
		return slices.Clone(h.restorable)
	}
	out := make([]string, 0, len(h.restorable))
	for _, key := range h.restorable {
		if f, ok := s.fieldByKey(key); ok && fp.canRead(f) && fp.canUpdate(f) {
			out = append(out, key)
		}
	}
	return out
}

func (s *store[T]) historyGroups(ctx context.Context, row T, result *HistoryAccess) error {
	h := s.options.History
	if h.archived != nil {
		result.archived = func(ctx context.Context, key, id string) error { return h.archived(ctx, row, key, id) }
	}
	for _, g := range s.groups {
		key := g.groupKey()
		if !slices.Contains(h.groups, key) {
			continue
		}
		fields, ids, err := g.historyFields(ctx, row)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		group := g.metadata()
		result.GroupLabels[key] = resource.Repeater{Key: group.Key, Label: group.Label, Labels: group.Labels}
		result.currentRows[key] = ids
		result.GroupFields[key] = fields
		for _, f := range fields {
			result.Groups[key] = append(result.Groups[key], f.Key)
		}
	}
	return nil
}

func (s *store[T]) canRestoreHistory(ctx context.Context, row *T) error {
	if err := s.authorize(ctx, resource.Update, row); err != nil {
		return err
	}
	return s.options.History.restorePolicy(writeAuthorityContext(ctx), *row)
}

type restoreVersion struct {
	id         int64
	externalID string
	scope      string
}
type restoreKey struct{}

// WithHistoryRestore marks an ordinary patch after the server has resolved the
// requested event, checked its lifecycle and limited the selected fields.
func WithHistoryRestore(ctx context.Context, versionID int64, scope string) context.Context {
	return context.WithValue(ctx, restoreKey{}, restoreVersion{id: versionID, scope: scope})
}

func (s *store[T]) checkHistoryRestore(ctx context.Context, row T, input resource.Mutation, restore restoreVersion) error {
	if !s.HasHistory() || !s.options.History.restore ||
		!accesscheck.AllowsMutation(ctx) || len(input.Values) == 0 || len(input.Repeaters)+len(input.Removed)+
		len(input.StoredFiles)+len(input.Uploads) > 0 {
		return resource.ErrForbidden
	}
	if s.HasExternalHistory() {
		if restore.externalID == "" {
			return resource.ErrForbidden
		}
	} else if !s.historyEnabled(ctx) || restore.id <= 0 {
		return resource.ErrForbidden
	}
	// The locked lookup verifies row visibility. Also recheck the host's
	// list grant, which may have changed since opening the history.
	if err := s.Authorize(ctx, resource.List); err != nil {
		return err
	}
	if err := s.authorizeHistory(ctx, row); err != nil {
		return err
	}
	scope, err := s.historyScope(ctx, row)
	if err != nil {
		return err
	}
	if scope != restore.scope {
		return resource.ErrForbidden
	}
	if err := s.options.History.restorePolicy(writeAuthorityContext(ctx), row); err != nil {
		return err
	}
	rowFP, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return err
	}
	if rowFP.restricted {
		for key := range input.Values {
			if f, ok := s.fieldByKey(key); !ok || !rowFP.canRead(f) || !rowFP.canUpdate(f) {
				return resource.ErrForbidden
			}
		}
	}
	if s.HasExternalHistory() {
		return s.verifyExternalRestoreVersion(ctx, row, input, restore)
	}
	return s.verifyRestoreVersion(ctx, row, input, restore)
}

func (s *store[T]) verifyRestoreVersion(ctx context.Context, row T, input resource.Mutation, restore restoreVersion) error {
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return err
	}
	entry, err := Journal(ctx).Find(ctx, audit.Subject(s.descriptor.Key, id), restore.id)
	if errors.Is(err, audit.ErrNotFound) || errors.Is(err, audit.ErrForbidden) {
		return resource.ErrNotFound
	}
	if err != nil {
		return err
	}
	if entry.Scope != restore.scope || !entry.HasVersion {
		return resource.ErrForbidden
	}
	for key, raw := range input.Values {
		field, ok := entry.After[key]
		if !ok || slices.Contains(entry.Masked, key) || !slices.Contains(s.options.History.restorable, key) {
			return resource.ErrForbidden
		}
		expected, err := json.Marshal(field)
		if err != nil || !bytes.Equal(expected, raw) {
			return resource.ErrForbidden
		}
	}
	return nil
}
