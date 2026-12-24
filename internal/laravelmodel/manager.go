package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// RelationManager is a declaration bound once every contributing module is installed.
type RelationManager[T any] interface {
	bind(parent *store[T], resources map[string]Compiled) (boundManager[T], error)
}

// Collection holds only the host's display choices and explicit write grants.
// Laravel's model field remains the source of keys and relationship semantics.
type Collection[T, R any] struct {
	name, target, title string
	titles              map[string]string
	columns             []string
	pivotFields         []resource.Field
	count, create, edit bool
	attach, detach      func(context.Context, T, R) error
	invalidPolicy       bool
}

// Related starts a read-only collection with a scoped count.
func Related[T, R any](name, target string) Collection[T, R] {
	return Collection[T, R]{name: name, target: target, count: true}
}

// Title replaces the target resource's default title and translations.
func (c Collection[T, R]) Title(title string) Collection[T, R] {
	c.title = title
	return c
}

// Titles supplies localized tab titles keyed by language.
func (c Collection[T, R]) Titles(titles map[string]string) Collection[T, R] {
	c.titles = maps.Clone(titles)
	return c
}

// Columns restricts the grid to the given public index fields, in order.
func (c Collection[T, R]) Columns(keys ...string) Collection[T, R] {
	c.columns = slices.Clone(keys)
	return c
}

// WithCount controls the tab's count independently of table pagination.
func (c Collection[T, R]) WithCount(enabled bool) Collection[T, R] {
	c.count = enabled
	return c
}

// AllowCreate enables child creation under the saved parent on a has_many tab.
func (c Collection[T, R]) AllowCreate() Collection[T, R] {
	c.create = true
	return c
}

// AllowEdit enables editing existing children of this parent on a has_many tab.
func (c Collection[T, R]) AllowEdit() Collection[T, R] {
	c.edit = true
	return c
}

// AllowAttach authorizes each candidate pair in addition to the two resource policies.
func (c Collection[T, R]) AllowAttach(check func(context.Context, T, R) error) Collection[T, R] {
	c.invalidPolicy = c.invalidPolicy || check == nil
	c.attach = check
	return c
}

// AllowDetach authorizes unlinking a pair without deleting either model.
func (c Collection[T, R]) AllowDetach(check func(context.Context, T, R) error) Collection[T, R] {
	c.invalidPolicy = c.invalidPolicy || check == nil
	c.detach = check
	return c
}

// PivotFields declares editable scalar attributes stored on a belongs_to_many join table.
func (c Collection[T, R]) PivotFields(pivotFields ...resource.Field) Collection[T, R] {
	c.pivotFields = clonePivotFields(pivotFields)
	return c
}

// Manager handles a single tab. Neither a target key nor a foreign key comes
// from the request. All operations resolve the saved parent again.
type Manager interface {
	Key() string
	Target() Compiled
	Columns() []string
	PivotFields() []resource.Field
	ParentField() string
	ParentFields() []string
	List(ctx context.Context, parentID string, query resource.Query, candidates bool) (ManagerPage, error)
	Form(ctx context.Context, parentID, id string) (resource.Record, error)
	ReactiveForm(ctx context.Context, parentID, id string, record resource.Record) (*resource.ReactiveForm, error)
	PreviewForm(
		ctx context.Context, parentID, id string, input resource.Mutation, search *resource.FormSearch,
	) (resource.FormPreview, error)
	PreflightUpload(ctx context.Context, parentID, id string, mutation resource.Mutation) error
	Create(ctx context.Context, parentID string, mutation resource.Mutation) (resource.Record, error)
	Update(ctx context.Context, parentID, id string, mutation resource.Mutation) (resource.UpdateOutcome, error)
	Attach(ctx context.Context, parentID string, ids []string) error
	AttachWithPivot(ctx context.Context, parentID string, ids []string, pivot map[string]json.RawMessage) error
	UpdatePivot(ctx context.Context, parentID, id string, pivot map[string]json.RawMessage) error
	Detach(ctx context.Context, parentID, id string) error
}

// ManagerInfo describes one authorized tab for a single parent.
type ManagerInfo struct {
	Title                string
	Titles               map[string]string
	Count                *int
	CanCreate, CanAttach bool
	CanUpdatePivot       bool
	PivotFields          []resource.Field
	PivotChoices         map[string][]resource.Choice
}

// ManagerPage separates pair actions from ordinary row permissions.
type ManagerPage struct {
	resource.Page
	CanAttach, CanDetach map[string]bool
	CanUpdatePivot       bool
}

type boundManager[T any] interface {
	Manager
	developerKind() string
	describe(ctx context.Context, parent *T, writable bool) (ManagerInfo, error)
	projection(ctx context.Context, conn *db.DB) (managerProjection[T], error)
	mutable() bool
}

type manager[T, R any] struct {
	spec         Collection[T, R]
	kind         string
	parent       *store[T]
	target       *store[R]
	foreign      binding
	morphType    binding
	morphTypeVal string
	join         joinTableSpec
	pivot        []compiledPivotField
	pivotPublic  []resource.Field
}

// BindManagers resolves references after registration, including self-references.
func BindManagers(resources map[string]Compiled) error {
	for key, source := range resources {
		binder, ok := source.(managerBinder)
		if !ok {
			continue
		}
		if err := binder.bindManagers(resources); err != nil {
			return fmt.Errorf("resource %q: %w", key, err)
		}
	}
	return nil
}

func (s *store[T]) HasManagers() bool { return len(s.options.RelationManagers) > 0 }
func (s *store[T]) Managers() []Manager {
	result := make([]Manager, len(s.managers))
	for i, m := range s.managers {
		result[i] = m
	}
	return result
}

func (s *store[T]) bindManagers(resources map[string]Compiled) error {
	if !s.HasManagers() {
		return nil
	}
	keys := map[string]bool{}
	if p := s.descriptor.Presentation; p != nil {
		for _, tab := range p.Tabs {
			keys[tab.Key] = true
		}
		for _, layout := range []*resource.FormLayout{p.ViewLayout, p.CreateLayout, p.EditLayout} {
			if layout != nil {
				for _, tab := range layout.Tabs {
					keys[tab.Key] = true
				}
			}
		}
	}
	bound := make([]boundManager[T], 0, len(s.options.RelationManagers))
	for _, spec := range s.options.RelationManagers {
		if value := reflect.ValueOf(spec); !value.IsValid() || value.Kind() == reflect.Pointer && value.IsNil() {
			return errors.New("missing relation manager")
		}
		m, err := spec.bind(s, resources)
		if err != nil {
			return err
		}
		if keys[m.Key()] {
			return fmt.Errorf("duplicate relation tab %q", m.Key())
		}
		keys[m.Key()] = true
		for _, pf := range m.PivotFields() {
			s.knownFields[m.Key()+"."+pf.Key] = true
		}
		bound = append(bound, m)
	}
	for _, field := range s.fields {
		if p := field.projection; p != nil {
			p.managed = slices.ContainsFunc(bound, func(m boundManager[T]) bool { return m.Key() == p.name })
		}
	}
	s.managers = bound
	return nil
}

func (c Collection[T, R]) bind(parent *store[T], resources map[string]Compiled) (boundManager[T], error) {
	target, ok := resources[c.target].(*store[R])
	if !ok || target == nil {
		return nil, fmt.Errorf("relation %q requires registered resource %q for %s", c.name, c.target, reflect.TypeFor[R]())
	}
	m := &manager[T, R]{spec: c, parent: parent, target: target}
	if m.mutable() {
		for _, r := range parent.options.Relations {
			if r.many != nil && r.name == c.name {
				return nil, fmt.Errorf("relation %q is already written by the parent form", c.name)
			}
		}
	}
	if parent.options.Connection != nil || target.options.Connection != nil {
		if parent.options.Connection == nil || target.options.Connection == nil ||
			parent.options.Connection.Pool() != target.options.Connection.Pool() {
			return nil, fmt.Errorf("relation %q requires parent and target resources to share the same database connection", c.name)
		}
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("relation %q: %w", c.name, err)
	}
	return m, nil
}

func (m *manager[T, R]) mutable() bool {
	return m.spec.create || m.spec.edit || m.spec.attach != nil || m.spec.detach != nil
}

func (m *manager[T, R]) Key() string                   { return m.spec.name }
func (m *manager[T, R]) developerKind() string         { return m.kind }
func (m *manager[T, R]) Target() Compiled              { return m.target }
func (m *manager[T, R]) Columns() []string             { return slices.Clone(m.spec.columns) }
func (m *manager[T, R]) PivotFields() []resource.Field { return clonePivotFields(m.pivotPublic) }
func (m *manager[T, R]) ParentField() string           { return m.foreign.field.Key }

func (m *manager[T, R]) ParentFields() []string {
	var keys []string
	add := func(key string) {
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	add(m.foreign.field.Key)
	add(m.morphType.field.Key)
	if m.kind == morphManyKind {
		for _, morph := range m.target.morphs {
			if morph.typeCol.field.Column == m.morphType.field.Column && morph.idCol.field.Column == m.foreign.field.Column {
				add(morph.field.Key)
			}
		}
	}
	return keys
}

func (m *manager[T, R]) validate() (err error) {
	// Laravel reports bad relation tags and incompatible key mappings by panic.
	// Convert them to a configuration error while booting, before serving any URL.
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("invalid Laravel collection: %v", v)
		}
	}()
	c := m.spec
	parent := reflect.TypeFor[T]()
	field, ok := parent.FieldByNameFunc(func(n string) bool { return db.ColumnName(n) == c.name })
	if !publicKey.MatchString(c.name) || !ok || !field.IsExported() || len(field.Index) != 1 ||
		field.Type != reflect.TypeFor[[]R]() {
		return fmt.Errorf("expected a direct []%s field on %s", reflect.TypeFor[R](), parent)
	}
	if c.invalidPolicy {
		return errors.New("attach and detach require non-nil policies")
	}
	if c.title != "" && strings.TrimSpace(c.title) == "" {
		return errors.New("empty tab title")
	}
	seen := map[string]bool{}
	for _, col := range c.columns {
		if seen[col] || !slices.ContainsFunc(m.target.descriptor.Fields, func(f resource.Field) bool {
			return f.Key == col && f.Read && !f.HideOnIndex
		}) {
			return fmt.Errorf("unknown, hidden or duplicate column %q", col)
		}
		seen[col] = true
	}
	kind, options, _ := strings.Cut(field.Tag.Get("model"), ",")
	m.kind = kind
	if err := m.bindKind(kind, options); err != nil {
		return err
	}
	model.Related[R](new(T), c.name)
	return nil
}

func (m *manager[T, R]) bindKind(kind, options string) error {
	c := m.spec
	switch kind {
	case "has_many":
		if c.attach != nil || c.detach != nil {
			return errors.New("has_many cannot attach or detach")
		}
		if err := validatePivotFieldsSupported(len(c.pivotFields) > 0, kind); err != nil {
			return err
		}
		return m.bindForeign(options)
	case morphManyKind:
		if c.attach != nil || c.detach != nil {
			return errors.New("morph_many cannot attach or detach")
		}
		if err := validatePivotFieldsSupported(len(c.pivotFields) > 0, kind); err != nil {
			return err
		}
		return m.bindMorph(options)
	case belongsToManyKind:
		if c.create || c.edit {
			return errors.New("belongs_to_many only supports attach and detach")
		}
		if len(c.pivotFields) > 0 {
			pivotSpecs, pivotPublic, err := compilePivotFields(c.pivotFields)
			if err != nil {
				return err
			}
			m.pivot = pivotSpecs
			m.pivotPublic = pivotPublic
			m.join = resolveJoinTableSpec[T, R](options)
		}
		return nil
	default:
		return errors.New("expected has_many, morph_many or belongs_to_many")
	}
}

const (
	localKeyOption = "local_key"
	morphManyKind  = "morph_many"
)

func (m *manager[T, R]) parseMorphOptions(options string) (typeCol, idCol string, err error) {
	var morphPrefix string
	for option := range strings.SplitSeq(options, ",") {
		key, val, hasEq := strings.Cut(option, "=")
		switch {
		case key == "name":
			morphPrefix = strings.TrimSpace(val)
		case key == localKeyOption:
			if m.mutable() && strings.TrimSpace(val) != m.parent.key.field.Column {
				return "", "", errors.New("writes require a parent primary key")
			}
		case !hasEq && morphPrefix == "" && strings.TrimSpace(key) != "":
			morphPrefix = strings.TrimSpace(key)
		case key == "type" || key == "type_column":
			typeCol = strings.TrimSpace(val)
		case key == "id" || key == "id_column":
			idCol = strings.TrimSpace(val)
		}
	}
	if morphPrefix == "" {
		return "", "", errors.New("morph_many requires an inverse morph name (model:\"morph_many,name=<name>\")")
	}
	if typeCol == "" {
		typeCol = morphPrefix + "_type"
	}
	if idCol == "" {
		idCol = morphPrefix + "_id"
	}
	return typeCol, idCol, nil
}

func (m *manager[T, R]) bindMorph(options string) error {
	typeCol, idCol, err := m.parseMorphOptions(options)
	if err != nil {
		return err
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return err
	}
	fk, ok := columns[idCol]
	if !ok {
		return fmt.Errorf("missing morph id column %q on %s", idCol, reflect.TypeFor[R]())
	}
	mt, ok := columns[typeCol]
	if !ok || mt.scalarType().Kind() != reflect.String {
		return fmt.Errorf("missing string morph type column %q on %s", typeCol, reflect.TypeFor[R]())
	}
	if m.mutable() {
		if fk, mt, err = m.bindMutableMorph(fk, mt, idCol, typeCol); err != nil {
			return err
		}
	}
	m.foreign = fk
	m.morphType = mt
	m.morphTypeVal = model.MorphName[T]()
	return nil
}

func (m *manager[T, R]) bindMutableMorph(fk, mt binding, idCol, typeCol string) (boundFK, boundMT binding, err error) {
	if len(fk.index) != 1 || fk.scalarType().Kind() != m.parent.key.typ.Kind() ||
		idCol == m.target.key.field.Column || idCol == m.target.revision.field.Column {
		return binding{}, binding{}, fmt.Errorf("invalid morph id column %q for %s", idCol, reflect.TypeFor[R]())
	}
	if len(mt.index) != 1 || typeCol == m.target.key.field.Column || typeCol == m.target.revision.field.Column || typeCol == idCol {
		return binding{}, binding{}, fmt.Errorf("invalid morph type column %q for %s", typeCol, reflect.TypeFor[R]())
	}
	var create, edit bool
	for i := range m.target.fields {
		f := &m.target.fields[i]
		switch f.field.Column {
		case idCol:
			if err := m.assignParentMorphBinding(&fk, f, "morph id", idCol); err != nil {
				return binding{}, binding{}, err
			}
		case typeCol:
			if err := m.assignParentMorphBinding(&mt, f, "morph type", typeCol); err != nil {
				return binding{}, binding{}, err
			}
		default:
			create = create || f.field.Create
			edit = edit || f.field.Update
		}
	}
	for _, morph := range m.target.morphs {
		if morph.typeCol.field.Column == typeCol && morph.idCol.field.Column == idCol {
			continue
		}
		create = create || morph.field.Create
		edit = edit || morph.field.Update
	}
	if (m.spec.create && !create) || (m.spec.edit && !edit) {
		return binding{}, binding{}, errors.New("target lacks writable child fields")
	}
	return fk, mt, nil
}

func (m *manager[T, R]) assignParentMorphBinding(dst, f *binding, label, col string) error {
	if dst.field.Key != "" {
		return fmt.Errorf("ambiguous public fields for %s column %q", label, col)
	}
	if err := m.validateParentField(f); err != nil {
		return err
	}
	*dst = *f
	return nil
}

func (m *manager[T, R]) bindForeign(options string) error {
	column := db.ColumnName(reflect.TypeFor[T]().Name()) + "_id"
	for option := range strings.SplitSeq(options, ",") {
		key, val, _ := strings.Cut(option, "=")
		switch key {
		case "foreign_key":
			column = val
		case localKeyOption:
			if m.mutable() && val != m.parent.key.field.Column {
				return errors.New("writes require a parent primary key")
			}
		}
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return err
	}
	fk, ok := columns[column]
	if !ok {
		return fmt.Errorf("missing foreign key %q on %s", column, reflect.TypeFor[R]())
	}
	if !m.mutable() {
		return nil
	}
	if len(fk.index) != 1 || fk.scalarType().Kind() != m.parent.key.typ.Kind() ||
		column == m.target.key.field.Column || column == m.target.revision.field.Column {
		return fmt.Errorf("invalid foreign key %q for %s", column, reflect.TypeFor[R]())
	}
	var create, edit bool
	for i := range m.target.fields {
		f := &m.target.fields[i]
		if f.field.Column != column {
			create = create || f.field.Create
			edit = edit || f.field.Update
			continue
		}
		if fk.field.Key != "" {
			return fmt.Errorf("ambiguous public fields for foreign key %q", column)
		}
		if err := m.validateParentField(f); err != nil {
			return err
		}
		fk = *f
	}
	if (m.spec.create && !create) || (m.spec.edit && !edit) {
		return errors.New("target lacks writable child fields")
	}
	m.foreign = fk
	return nil
}

// The parent key is supplied by the server and omitted from the child editor.
func (m *manager[T, R]) validateParentField(f *binding) error {
	if m.target.actionWritesColumn(f.field.Column) {
		return fmt.Errorf("foreign key %q cannot be changed by a record action", f.field.Column)
	}
	if f.ruleDriver {
		return fmt.Errorf("foreign key %q cannot control conditional fields in a nested form", f.field.Column)
	}
	// The parent is absent from the preview inputs but injected before creation.
	// Using it to generate a slug would make preview and save disagree.
	for _, plan := range m.target.slugs {
		if plan.target.field.Key == f.field.Key || slices.Contains(plan.target.field.Slug.Sources, f.field.Key) {
			return fmt.Errorf("foreign key %q cannot be a slug or slug source in a nested form", f.field.Column)
		}
	}
	if m.spec.create && f.field.Create && m.target.hasFormRules() {
		rule := m.target.descriptor.Presentation.Rules[f.field.Key]
		if rule.VisibleWhen != nil || rule.EditableWhen != nil {
			return fmt.Errorf("foreign key %q must accept the parent unconditionally on nested creation", f.field.Column)
		}
	}
	return nil
}
