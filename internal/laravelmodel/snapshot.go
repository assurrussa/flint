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
	value = reflect.Indirect(value)
	switch value.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Bool:
		return value.Bool()
	case reflect.String:
		return value.String()
	case reflect.Struct:
		// The only non-scalar editable type is a JSON-backed MultiSelect.
		return b.publicChoiceValue(value)
	default:
		return value.Int()
	}
}

// editState is only called for an authorized record, never for list aggregation.
// Include the original stored values rather than translated labels or a draft.
func (s *store[T]) editState(ctx context.Context, row T, record *resource.Record, lock bool) error {
	if len(s.many) == 0 && !s.descriptor.Snapshot {
		return nil
	}
	values := make(map[string]any)
	for _, m := range s.many {
		f := m.metadata()
		ids, err := m.current(ctx, row, lock)
		if err != nil {
			return err
		}
		if f.Update {
			record.Values[f.Key] = ids
		}
		values[f.Key] = ids
	}
	if !s.descriptor.Snapshot {
		return nil
	}
	for _, f := range s.fields {
		if f.field.Update {
			values[f.field.Key] = f.snapshotValue(reflect.ValueOf(row))
		}
	}
	data, err := json.Marshal([]any{s.descriptor.Key, record.ID, values})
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
	current, err := s.project(ctx, row)
	if err != nil {
		return err
	}
	if err = s.editState(ctx, row, &current, lock); err != nil {
		return err
	}
	if !hmac.Equal([]byte(current.Snapshot), []byte(expected)) {
		return &resource.ConflictError{Current: current}
	}
	return nil
}
