package fields_test

import (
	"reflect"
	"testing"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestDefaultsAreReadOnly(t *testing.T) {
	tests := []struct {
		kind string
		make func(string, string, ...fields.Option) resource.Field
	}{
		{resource.Text, fields.Text},
		{resource.Textarea, fields.Textarea},
		{resource.HTML, fields.HTML},
		{resource.RichText, fields.RichText},
		{resource.Boolean, fields.Boolean},
		{resource.Integer, fields.Integer},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			want := resource.Field{Key: "sample", Label: "Sample", Kind: tt.kind, Read: true}
			if got := tt.make("sample", "Sample"); !reflect.DeepEqual(got, want) {
				t.Fatalf("field should be read-only by default: %+v", got)
			}
		})
	}
}

func TestFieldOptionsMatchExplicitDeclaration(t *testing.T) {
	labels := map[string]string{"ru": "Название"}
	localized := fields.Labels(labels)
	labels["ru"] = "Do not keep caller's map"
	want := resource.Field{
		Key: "name", Label: "Name", Kind: resource.Text, Column: "display_name",
		Read: true, Create: true, Update: true, Required: true, Filter: true,
		Component: "demo.name", Labels: map[string]string{"ru": "Название"},
	}
	got := fields.Text("name", "Name", fields.Column("display_name"), fields.Editable(),
		fields.Required(), fields.Filterable(), fields.Component("demo.name"), localized)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	got.Labels["ru"] = "Do not share results"
	if next := fields.Text("name", "Name", localized).Labels["ru"]; next != "Название" {
		t.Fatalf("label state leaked between field declarations: %s", next)
	}
}
