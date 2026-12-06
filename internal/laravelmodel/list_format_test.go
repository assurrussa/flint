package laravelmodel_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestDisplayUsingRejectsUnsupportedDeclarations(t *testing.T) {
	for _, tt := range []struct {
		name  string
		field resource.Field
		want  string
	}{
		{"not a text field", fields.Integer("id", "ID", fields.DisplayUsing(func(displayModel) string {
			return "ID"
		})), "readable plain text field"},
		{"wrong model", fields.Text("name", "Name", fields.DisplayUsing(func(relatedCategory) string {
			return "Name"
		})), "function for this resource model"},
		{"nil callback", fields.Text("name", "Name", fields.DisplayUsing[displayModel](nil)), "function for this resource model"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			def, opts := displayResource(tt.field)
			if _, err := laravelmodel.Compile(def, opts); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q, got %v", tt.want, err)
			}
		})
	}
}

type displayModel struct {
	ID   int64
	Name string
}

func displayResource(field resource.Field) (resource.Definition[displayModel], laravelmodel.Options[displayModel]) {
	return resource.Definition[displayModel]{Key: "models", Title: "Models", Fields: []resource.Field{field}},
		laravelmodel.Options[displayModel]{
			Scope:     func(_ context.Context, q *model.Builder[displayModel]) *model.Builder[displayModel] { return q },
			Authorize: func(context.Context, resource.Operation, *displayModel) error { return nil },
		}
}
