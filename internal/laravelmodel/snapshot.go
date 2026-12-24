package laravelmodel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"

	"go.laravel.com/crypt"

	"github.com/assurrussa/flint/resource"
)

// Extract primitive values before encoding. Model-defined wire marshalers may
// format two different stored values identically, hiding a real conflict.
func (b binding) snapshotValue(row reflect.Value) any {
	value, err := row.FieldByIndexErr(b.index)
	if err != nil {
		return nil
	}
	if extra, ok := b.publicExtraValue(value); ok {
		return extra
	}
	value = reflect.Indirect(value)
	switch value.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Bool:
		return value.Bool()
	case reflect.String:
		return value.String()
	case reflect.Float32, reflect.Float64:
		return value.Float()
	case reflect.Struct:
		// JSON-backed MultiSelect choices.
		return b.publicChoiceValue(value)
	default:
		return value.Int()
	}
}

// editState is only called for an authorized record, never for list aggregation.
// Include the original stored values rather than translated labels or a draft.
func (s *store[T]) editState(ctx context.Context, row T, record *resource.Record, lock bool) error {
	fp, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return err
	}
	return s.editStateFor(ctx, row, record, lock, fp)
}

func (s *store[T]) editStateFor(
	ctx context.Context, row T, record *resource.Record, lock bool, fp resolvedFieldPolicy,
) error {
	if len(s.many) == 0 && !s.descriptor.Snapshot {
		return nil
	}
	values := make(map[string]any)
	if err := s.loadManyEditState(ctx, row, record, values, lock, fp); err != nil {
		return err
	}
	if !s.descriptor.Snapshot {
		return nil
	}
	rv := reflect.ValueOf(row)
	for _, f := range s.fields {
		if fp.canUpdate(f.field) {
			values[f.field.Key] = f.snapshotValue(rv)
		}
	}
	for _, m := range s.morphs {
		if fp.canUpdate(m.field) {
			values[m.field.Key] = m.currentComposite(rv)
		}
	}
	payload := []any{s.descriptor.Key, record.ID, values}
	if digest := fp.digest(s.descriptor.Fields); digest != "" {
		payload = append(payload, digest)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return err
	}
	// A plain checksum would allow guessing hidden values from a small domain.
	mac := hmac.New(sha256.New, enc.Keys()[0])
	_, _ = mac.Write([]byte("flint/resource/snapshot/v1\x00"))
	_, _ = mac.Write(data)
	record.Snapshot = hex.EncodeToString(mac.Sum(nil))
	return nil
}

func (s *store[T]) loadManyEditState(
	ctx context.Context, row T, record *resource.Record, values map[string]any, lock bool, fp resolvedFieldPolicy,
) error {
	for _, m := range s.many {
		f := m.metadata()
		if !fp.canUpdate(f) && !fp.canRead(f) {
			continue
		}
		ids, err := m.current(ctx, row, lock)
		if err != nil {
			return err
		}
		if fp.canUpdate(f) {
			record.Values[f.Key] = ids
			values[f.Key] = ids
		}
		if len(f.PivotFields) == 0 || len(ids) == 0 || !fp.canRead(f) {
			continue
		}
		pivotVals, err := m.currentPivot(ctx, row, ids, fp)
		if err != nil {
			return err
		}
		if len(pivotVals) > 0 {
			if record.PivotValues == nil {
				record.PivotValues = make(map[string]map[string]map[string]any)
			}
			record.PivotValues[f.Key] = pivotVals
			if fp.canUpdate(f) {
				values[f.Key+"#pivot"] = pivotVals
			}
		}
	}
	return nil
}

func invalidSnapshot() error {
	return formValidation("invalid_snapshot", "Reopen the record before saving.")
}

func validSnapshotEncoding(token string) bool {
	_, err := hex.DecodeString(token)
	return err == nil
}

func (s *store[T]) checkSnapshot(ctx context.Context, row T, expected string, lock bool) error {
	if !s.descriptor.Snapshot {
		return nil
	}
	if len(expected) != 2*sha256.Size || !validSnapshotEncoding(expected) {
		return invalidSnapshot()
	}
	fp, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return err
	}
	current, err := s.projectFor(ctx, row, fp)
	if err != nil {
		return err
	}
	if err = s.editStateFor(ctx, row, &current, lock, fp); err != nil {
		return err
	}
	if !hmac.Equal([]byte(current.Snapshot), []byte(expected)) {
		return &resource.ConflictError{Current: current}
	}
	return nil
}
