package laravelmodel_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func TestComputedFieldsRejectAmbiguousDeclarations(t *testing.T) {
	def, opts := relatedResource(func(_ context.Context, q *model.Builder[relatedCategory]) *model.Builder[relatedCategory] {
		return q.WhereEq("available", true)
	})
	value := func(relatedProduct) string { return "display" }
	def.Fields = []resource.Field{{Key: "id", Kind: resource.Integer, Read: true}}
	for _, tc := range []struct {
		name  string
		key   string
		label string
		value func(relatedProduct) string
		want  string
	}{
		{"ordinary field collision", "id", "Duplicate", value, "unique public key"},
		{"relationship field collision", "category", "Duplicate", value, "unique public key"},
		{"unsafe key", "bad.key", "Display", value, "unique public key"},
		{"blank label", "caption", " ", value, "label and value callback"},
		{"missing callback", "caption", "Display", nil, "label and value callback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := def
			candidate.ComputedFields = []resource.ComputedField[relatedProduct]{
				{Key: tc.key, Label: tc.label, Value: tc.value},
			}
			if _, err := laravelmodel.Compile(candidate, opts); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}
