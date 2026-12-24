package laravelmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// MorphTarget configures one allowed polymorphic model target for [MorphToSelect].
type MorphTarget interface {
	morphOption() resource.MorphTargetOption
	bindTarget() (boundMorphTarget, error)
}

type morphTargetSpec[R any] struct {
	morphType string
	label     string
	labels    map[string]string
	scope     func(context.Context, *model.Builder[R]) *model.Builder[R]
	format    func(R) string
}

// MorphOption declares one allowed polymorphic target model for [MorphToSelect].
// If morphType is empty, it defaults to [model.MorphName][R]().
func MorphOption[R any](
	morphType, title string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
) MorphTarget {
	if strings.TrimSpace(morphType) == "" {
		morphType = model.MorphName[R]()
	}
	return morphTargetSpec[R]{
		morphType: strings.TrimSpace(morphType),
		label:     strings.TrimSpace(title),
		scope:     scope,
		format:    label,
	}
}

func (m morphTargetSpec[R]) morphOption() resource.MorphTargetOption {
	return resource.MorphTargetOption{
		Type:   m.morphType,
		Label:  m.label,
		Labels: maps.Clone(m.labels),
	}
}

type boundMorphTarget struct {
	morphType    string
	label        string
	typ          reflect.Type
	keyType      reflect.Type
	keyKind      reflect.Kind
	choices      func(ctx context.Context, conn *db.DB, currentID string) ([]resource.Choice, bool, error)
	batchDisplay func(ctx context.Context, conn *db.DB, rawIDs []string) (map[string]string, error)
	validate     func(ctx context.Context, fieldKey string, rawID any) error
	format       func(any) (string, bool)
}

func (m morphTargetSpec[R]) bindTarget() (boundMorphTarget, error) {
	if m.morphType == "" || strings.Contains(m.morphType, ":") || m.label == "" || m.scope == nil || m.format == nil {
		return boundMorphTarget{}, fmt.Errorf("morph target %q requires a colon-free type, title, scope and label", m.morphType)
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return boundMorphTarget{}, err
	}
	key, err := primaryKey(reflect.TypeFor[R](), columns, "")
	if err != nil {
		return boundMorphTarget{}, err
	}
	related := relatedModel[R]{key: key, scope: m.scope, label: m.format}
	return boundMorphTarget{
		morphType:    m.morphType,
		label:        m.label,
		typ:          reflect.TypeFor[R](),
		keyType:      key.typ,
		keyKind:      key.typ.Kind(),
		choices:      m.buildChoicesFn(related, key),
		batchDisplay: m.buildBatchDisplayFn(related, key),
		validate: func(ctx context.Context, fieldKey string, rawID any) error {
			coerced, ok := coerceMorphKeyValue(rawID, key.typ)
			if !ok {
				return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
			}
			return related.validate(ctx, fieldKey, coerced)
		},
		format: m.formatTargetValue,
	}, nil
}

func (m morphTargetSpec[R]) buildChoicesFn(
	related relatedModel[R], key binding,
) func(ctx context.Context, conn *db.DB, currentID string) ([]resource.Choice, bool, error) {
	return func(ctx context.Context, conn *db.DB, currentID string) ([]resource.Choice, bool, error) {
		var current reflect.Value
		if currentID != "" {
			if converted, ok := parseMorphRawID(currentID, key.typ); ok {
				current = reflect.ValueOf(converted)
			}
		}
		items, hasCurrent, err := related.choices(ctx, conn, current, false)
		if err != nil {
			return nil, false, err
		}
		out := make([]resource.Choice, len(items))
		for i, item := range items {
			out[i] = resource.Choice{
				Value: m.morphType + ":" + item.Value,
				Label: m.label + ": " + item.Label,
			}
		}
		return out, hasCurrent, nil
	}
}

func (m morphTargetSpec[R]) buildBatchDisplayFn(
	related relatedModel[R], key binding,
) func(ctx context.Context, conn *db.DB, rawIDs []string) (map[string]string, error) {
	return func(ctx context.Context, conn *db.DB, rawIDs []string) (map[string]string, error) {
		typedIDs := convertMorphRawIDs(rawIDs, key.typ)
		if len(typedIDs) == 0 {
			return map[string]string{}, nil
		}
		query, err := related.choiceQuery(ctx, conn)
		if err != nil {
			return nil, err
		}
		rows, err := query.WhereIn(key.field.Column, typedIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]string, len(rows))
		for _, row := range rows {
			if idVal, ok := relationID(reflect.ValueOf(row).FieldByIndex(key.index)); ok {
				out[fmt.Sprint(idVal)] = m.label + ": " + m.format(row)
			}
		}
		return out, nil
	}
}

func (m morphTargetSpec[R]) formatTargetValue(v any) (string, bool) {
	switch typed := v.(type) {
	case *R:
		if typed == nil {
			return "", false
		}
		return m.label + ": " + m.format(*typed), true
	case R:
		return m.label + ": " + m.format(typed), true
	default:
		return "", false
	}
}

func parseMorphRawID(raw string, keyType reflect.Type) (any, bool) {
	if keyType.Kind() == reflect.String {
		return reflect.ValueOf(raw).Convert(keyType).Interface(), true
	}
	parsed, err := strconv.ParseInt(raw, 10, keyType.Bits())
	if err != nil {
		return nil, false
	}
	return reflect.ValueOf(parsed).Convert(keyType).Interface(), true
}

func convertMorphRawIDs(rawIDs []string, keyType reflect.Type) []any {
	typedIDs := make([]any, 0, len(rawIDs))
	for _, raw := range rawIDs {
		if v, ok := parseMorphRawID(raw, keyType); ok {
			typedIDs = append(typedIDs, v)
		}
	}
	return typedIDs
}

func coerceMorphKeyValue(rawID any, keyType reflect.Type) (any, bool) {
	v := reflect.Indirect(reflect.ValueOf(rawID))
	if !v.IsValid() {
		return nil, false
	}
	if keyType.Kind() == reflect.String {
		if v.Kind() != reflect.String {
			return nil, false
		}
		return reflect.ValueOf(v.String()).Convert(keyType).Interface(), true
	}
	switch {
	case signedInteger(v.Kind()):
		return reflect.ValueOf(v.Int()).Convert(keyType).Interface(), true
	case v.Kind() == reflect.String:
		parsed, err := strconv.ParseInt(v.String(), 10, keyType.Bits())
		if err != nil || parsed <= 0 {
			return nil, false
		}
		return reflect.ValueOf(parsed).Convert(keyType).Interface(), true
	default:
		return nil, false
	}
}

type morphBinding[T any] struct {
	name     string
	assocIdx []int
	field    resource.Field
	typeCol  binding
	idCol    binding
	targets  []boundMorphTarget
	byType   map[string]boundMorphTarget
}

// MorphToSelect declares an editable polymorphic selector backed by a Laravel
// model:"morph_to" association and its <name>_type and <name>_id columns.
// Pass [fields.Editable] to enable create and update selection.
func MorphToSelect[T any](
	key, title, name string,
	targets []MorphTarget,
	options ...fields.Option,
) Relation[T] {
	f := fields.Text(key, title, options...)
	f.Kind = resource.MorphToKind
	clonedTargets := slices.Clone(targets)
	return Relation[T]{
		field: f,
		name:  name,
		morph: func(columns map[string]binding) (morphBinding[T], error) {
			return bindMorphToSelect[T](name, f, clonedTargets, columns)
		},
	}
}

func bindMorphToSelect[T any](
	name string, field resource.Field, targets []MorphTarget, columns map[string]binding,
) (_ morphBinding[T], err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid Laravel morph_to relation %q: %v", name, failure)
		}
	}()
	if err := validateMorphSelectField(name, field, targets); err != nil {
		return morphBinding[T]{}, err
	}
	model.Query[T]().With(name)
	parent := reflect.TypeFor[T]()
	assoc, ok := parent.FieldByNameFunc(func(goName string) bool { return db.ColumnName(goName) == name })
	if !ok || !assoc.IsExported() || len(assoc.Index) != 1 || assoc.Type.Kind() != reflect.Interface {
		return morphBinding[T]{}, fmt.Errorf("relation %q requires a direct interface morph_to field", name)
	}
	tag, _, _ := strings.Cut(assoc.Tag.Get("model"), ",")
	if tag != resource.MorphToKind {
		return morphBinding[T]{}, fmt.Errorf("relation %q must be morph_to", name)
	}
	typeCol, ok := columns[name+"_type"]
	if !ok || typeCol.scalarType().Kind() != reflect.String {
		return morphBinding[T]{}, fmt.Errorf("morph_to %q requires string column %s_type", name, name)
	}
	idCol, ok := columns[name+"_id"]
	if !ok || (idCol.scalarType().Kind() != reflect.String && !signedInteger(idCol.scalarType().Kind())) {
		return morphBinding[T]{}, fmt.Errorf("morph_to %q requires integer or string column %s_id", name, name)
	}
	field.Nullable = typeCol.typ.Kind() == reflect.Pointer && idCol.typ.Kind() == reflect.Pointer
	typeCol.field.Create, typeCol.field.Update = field.Create, field.Update
	idCol.field.Create, idCol.field.Update = field.Create, field.Update

	boundTargets, byType, publicTargets, err := bindMorphTargets(name, targets, idCol.scalarType().Kind())
	if err != nil {
		return morphBinding[T]{}, err
	}
	field.MorphTargets = publicTargets
	field.Labels = maps.Clone(field.Labels)
	return morphBinding[T]{
		name:     name,
		assocIdx: assoc.Index,
		field:    field,
		typeCol:  typeCol,
		idCol:    idCol,
		targets:  boundTargets,
		byType:   byType,
	}, nil
}

func validateMorphSelectField(name string, field resource.Field, targets []MorphTarget) error {
	if !publicKey.MatchString(field.Key) || !publicKey.MatchString(name) || strings.TrimSpace(field.Label) == "" {
		return fmt.Errorf("morph_to %q requires valid key, association name and label", name)
	}
	if field.Filter || field.Sortable || field.Searchable || field.Upload != nil || field.UploadProfile != nil ||
		field.ConfigureUpload != nil || field.Component != "" || field.Column != "" || len(field.Options) != 0 ||
		field.Initial != nil || field.ListText != nil || field.ListLink != nil || field.ToggleFilter.Kind != "" {
		return fmt.Errorf(
			"morph_to %q does not support filter, sort, search, upload, component, column or option overrides",
			name,
		)
	}
	if len(targets) == 0 {
		return fmt.Errorf("morph_to %q requires at least one MorphOption target", name)
	}
	return nil
}

func bindMorphTargets(
	name string, targets []MorphTarget, idKind reflect.Kind,
) ([]boundMorphTarget, map[string]boundMorphTarget, []resource.MorphTargetOption, error) {
	boundTargets := make([]boundMorphTarget, 0, len(targets))
	byType := make(map[string]boundMorphTarget, len(targets))
	publicTargets := make([]resource.MorphTargetOption, 0, len(targets))
	for _, spec := range targets {
		if spec == nil {
			return nil, nil, nil, fmt.Errorf("morph_to %q has nil target", name)
		}
		bt, bindErr := spec.bindTarget()
		if bindErr != nil {
			return nil, nil, nil, bindErr
		}
		if _, dup := byType[bt.morphType]; dup {
			return nil, nil, nil, fmt.Errorf("morph_to %q has duplicate target %q", name, bt.morphType)
		}
		if signedInteger(idKind) && bt.keyKind == reflect.String {
			return nil, nil, nil, fmt.Errorf(
				"morph_to %q: string primary key on target %q requires a string %s_id column",
				name, bt.morphType, name,
			)
		}
		boundTargets = append(boundTargets, bt)
		byType[bt.morphType] = bt
		publicTargets = append(publicTargets, spec.morphOption())
	}
	return boundTargets, byType, publicTargets, nil
}

func (m morphBinding[T]) currentComposite(row reflect.Value) any {
	tv, errT := row.FieldByIndexErr(m.typeCol.index)
	iv, errI := row.FieldByIndexErr(m.idCol.index)
	if errT != nil || errI != nil {
		return nil
	}
	tv = reflect.Indirect(tv)
	iv = reflect.Indirect(iv)
	if !tv.IsValid() || !iv.IsValid() || strings.TrimSpace(tv.String()) == "" {
		return nil
	}
	id, ok := relationID(iv)
	if !ok {
		return nil
	}
	idStr := fmt.Sprint(id)
	if idStr == "" || idStr == "0" {
		return nil
	}
	return tv.String() + ":" + idStr
}

func (s *store[T]) resolveMorphLabels(
	ctx context.Context, rows []T, fp resolvedFieldPolicy,
) (map[string]map[string]string, error) {
	if len(s.morphs) == 0 || len(rows) == 0 {
		return map[string]map[string]string{}, nil
	}
	conn, err := s.scopeConnection(ctx, s.scoped(ctx))
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]string, len(s.morphs))
	for _, m := range s.morphs {
		if fp.restricted && !fp.canRead(m.field) {
			continue
		}
		idsByType := make(map[string][]string, len(m.targets))
		seen := make(map[string]bool)
		for _, row := range rows {
			composite, ok := m.currentComposite(reflect.ValueOf(row)).(string)
			if !ok || seen[composite] {
				continue
			}
			morphType, rawID, cutOK := strings.Cut(composite, ":")
			if !cutOK || rawID == "" {
				continue
			}
			if _, allowed := m.byType[morphType]; !allowed {
				continue
			}
			seen[composite] = true
			idsByType[morphType] = append(idsByType[morphType], rawID)
		}
		if len(idsByType) == 0 {
			continue
		}
		fieldLabels := make(map[string]string, len(seen))
		for morphType, idList := range idsByType {
			target := m.byType[morphType]
			resolved, err := target.batchDisplay(ctx, conn, idList)
			if err != nil {
				return nil, err
			}
			for idStr, label := range resolved {
				fieldLabels[morphType+":"+idStr] = label
			}
		}
		out[m.field.Key] = fieldLabels
	}
	return out, nil
}

func (m morphBinding[T]) decodeComposite(
	raw json.RawMessage, provided bool, op resource.Operation,
) (typeVal, idVal any, targetType string, problem fieldProblem) {
	if !provided {
		if op == resource.Create && m.field.Required {
			return nil, nil, "", requiredFieldProblem()
		}
		return nil, nil, "", fieldProblem{}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte(`""`)) {
		if m.field.Required || !m.field.Nullable {
			return nil, nil, "", requiredFieldProblem()
		}
		return reflect.Zero(m.typeCol.typ).Interface(), reflect.Zero(m.idCol.typ).Interface(), "", fieldProblem{}
	}
	var composite string
	if err := json.Unmarshal(trimmed, &composite); err != nil {
		return nil, nil, "", invalidChoice()
	}
	morphType, rawID, ok := strings.Cut(composite, ":")
	if !ok || morphType == "" || rawID == "" {
		return nil, nil, "", invalidChoice()
	}
	target, exists := m.byType[morphType]
	if !exists {
		return nil, nil, "", invalidChoice()
	}
	parsedID, parseErr := m.parseTargetID(target, rawID)
	if parseErr != nil {
		return nil, nil, "", invalidChoice()
	}
	tVal := reflect.ValueOf(morphType)
	if m.typeCol.typ.Kind() == reflect.Pointer {
		ptr := reflect.New(m.typeCol.typ.Elem())
		ptr.Elem().Set(tVal)
		typeVal = ptr.Interface()
	} else {
		typeVal = morphType
	}
	iVal := reflect.ValueOf(parsedID).Convert(m.idCol.scalarType())
	if m.idCol.typ.Kind() == reflect.Pointer {
		ptr := reflect.New(m.idCol.typ.Elem())
		ptr.Elem().Set(iVal)
		idVal = ptr.Interface()
	} else {
		idVal = iVal.Interface()
	}
	return typeVal, idVal, morphType, fieldProblem{}
}

func (s *store[T]) validateMorphValues(
	operation resource.Operation, supplied map[string]json.RawMessage, fp resolvedFieldPolicy,
) (db.Values, error) {
	if len(s.morphs) == 0 {
		return db.Values{}, nil
	}
	morphValues := make(db.Values, len(s.morphs)*2)
	var problems map[string]fieldProblem
	addProblem := func(key string, p fieldProblem) {
		if problems == nil {
			problems = make(map[string]fieldProblem)
		}
		problems[key] = p
	}
	for _, m := range s.morphs {
		raw, provided := supplied[m.field.Key]
		delete(supplied, m.field.Key)
		writable := m.field.Create
		if operation == resource.Update {
			writable = m.field.Update
		}
		canWrite := writable && fp.canWrite(m.field, operation)
		if !canWrite {
			if provided {
				if fp.canRead(m.field) {
					addProblem(m.field.Key, fieldProblem{code: fieldReadOnlyCode, message: fieldReadOnlyMessage})
				} else {
					addProblem(formErrorKey, fieldProblem{code: unknownFieldCode, message: unknownFieldMessage})
				}
			}
			continue
		}
		tVal, iVal, _, prob := m.decodeComposite(raw, provided, operation)
		if prob.code != "" {
			addProblem(m.field.Key, prob)
			continue
		}
		if provided {
			morphValues[m.typeCol.field.Column] = tVal
			morphValues[m.idCol.field.Column] = iVal
		}
	}
	if len(problems) > 0 {
		return nil, codedValidation(problems)
	}
	return morphValues, nil
}

func (m morphBinding[T]) parseTargetID(target boundMorphTarget, rawID string) (any, error) {
	if m.idCol.scalarType().Kind() == reflect.String {
		if target.keyKind == reflect.String {
			if !textID.MatchString(rawID) {
				return nil, errors.New("invalid text morph id")
			}
			return rawID, nil
		}
		n, err := strconv.ParseInt(rawID, 10, target.keyType.Bits())
		if err != nil || n <= 0 {
			return nil, errors.New("invalid numeric morph id")
		}
		return strconv.FormatInt(n, 10), nil
	}
	n, err := strconv.ParseInt(rawID, 10, m.idCol.scalarType().Bits())
	if err != nil || n <= 0 {
		return nil, errors.New("invalid numeric morph id")
	}
	return n, nil
}
