//nolint:testpackage // Check the private projection of authorized record titles.
package search

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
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

func TestDerivedRecordRouteKeepsPolicyWithoutOptingIntoRestrictedViews(t *testing.T) {
	module := RecordNavigation(RecordNavigationOptions{Resources: []string{"orders"}}, nil)
	source := panelweb.RouteSource{Route: panelweb.Route{
		Method: http.MethodGet, Path: "/orders", Page: "Orders", Destination: panelweb.ResourceIDPrefix + "orders",
		Permission: "orders.list", Feature: "orders", ReadOnlyView: true,
		Authorize: func(*web.Request) error { return resource.ErrForbidden },
	}}
	routes, err := panelweb.ModuleRouteExtension(module)([]panelweb.RouteSource{source})
	if err != nil || len(routes) != 1 {
		t.Fatalf("record routes: %v, %v", routes, err)
	}
	route := routes[0]
	if route.Path != "/navigation/records/orders/{id}" || route.ReadOnlyView || !route.Document ||
		route.Page != source.Page || route.Destination != source.Destination || route.Permission != source.Permission ||
		route.Feature != source.Feature || route.Authorize == nil || !errors.Is(route.Authorize(nil), resource.ErrForbidden) {
		t.Fatalf("derived route lost the index contract: %+v", route)
	}
}
