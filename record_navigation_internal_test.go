package flint

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

// A custom marshaler can intentionally differ from the backing model string.
type maskedNavigationTitle string

func (maskedNavigationTitle) MarshalText() ([]byte, error) { return []byte("Masked"), nil }

func TestNavigationLinkUsesVisibleSerializedText(t *testing.T) {
	type namedTitle string
	title := "Lamp"
	r := web.NewRequest(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", nil))
	def := resource.Descriptor{
		Fields: []resource.Field{
			{Key: "private", Kind: resource.Text},
			{Key: "hidden", Kind: resource.Text, Read: true, HideOnDetail: true},
			{Key: "name", Kind: resource.Text, Read: true},
		},
	}
	for _, tc := range []struct {
		field string
		value any
		want  string
	}{
		{"", &title, "Lamp"},
		{"name", &title, "Lamp"},
		{"name", namedTitle("Desk"), "Desk"},
		{"name", maskedNavigationTitle("Raw"), "Masked"},
		{"name", (*string)(nil), "#42"},
		{"name", "  ", "#42"},
		{"name", map[string]string{"private": "Raw"}, "#42"},
		{"hidden", title, "#42"},
		{"private", title, "#42"},
	} {
		def.Presentation = &resource.Presentation{TitleField: tc.field}
		row := resource.Record{ID: "42", Values: map[string]any{"private": "Private", "hidden": "Hidden", "name": tc.value}}
		if got := navigationLink(r, def, row).Title; got != tc.want {
			t.Errorf("field %q, value %T: got %q, want %q", tc.field, tc.value, got, tc.want)
		}
	}
}
