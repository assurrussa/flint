package laravelmodel //nolint:testpackage // Exercise the private upload value decoder.

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/assurrussa/flint/resource"
)

func TestDetachUploadMutationIsExplicitAndVersioned(t *testing.T) {
	for _, tc := range []struct {
		name      string
		operation resource.Operation
		versioned bool
		required  bool
		writable  bool
		nullable  bool
		value     string
		stored    bool
		denied    bool
	}{
		{name: "string", operation: resource.Update, versioned: true, writable: true, value: " null "},
		{name: "pointer", operation: resource.Update, versioned: true, writable: true, nullable: true, value: "null"},
		{name: "unversioned", operation: resource.Update, writable: true, value: "null", denied: true},
		{name: "required", operation: resource.Update, versioned: true, required: true, writable: true, value: "null", denied: true},
		{name: "readonly", operation: resource.Update, versioned: true, value: "null", denied: true},
		{name: "new record", operation: resource.Create, versioned: true, writable: true, value: "null", denied: true},
		{name: "raw key", operation: resource.Update, versioned: true, writable: true, value: `"existing/key.png"`, denied: true},
		{name: "empty string", operation: resource.Update, versioned: true, writable: true, value: `""`, denied: true},
		{
			name: "conflicting upload", operation: resource.Update, versioned: true, writable: true,
			value: "null", stored: true, denied: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			typ := reflect.TypeFor[string]()
			if tc.nullable {
				typ = reflect.PointerTo(typ)
			}
			s := store[struct{}]{
				descriptor: resource.Descriptor{Versioned: tc.versioned},
				fields: []binding{{typ: typ, field: resource.Field{
					Key: "photo", Column: "photo_key", Kind: resource.Text, Upload: &resource.Upload{},
					Required: tc.required, Nullable: tc.nullable, Update: tc.writable, Create: tc.writable,
				}}},
			}
			mutation := resource.Mutation{Values: map[string]json.RawMessage{"photo": json.RawMessage(tc.value)}}
			if tc.stored {
				mutation.StoredFiles = map[string]string{"photo": "server/key.png"}
			}
			values, err := s.validate(tc.operation, mutation)
			if tc.denied {
				var invalid *resource.ValidationError
				if !errors.As(err, &invalid) || invalid.Fields["photo"] == "" {
					t.Fatalf("expected field rejection, got %v", err)
				}
				return
			}
			if value, ok := values["photo_key"]; err != nil || !ok || value != reflect.Zero(typ).Interface() {
				t.Fatalf("expected typed cleared value, got %v, %v", value, err)
			}
		})
	}
}
