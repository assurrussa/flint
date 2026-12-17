package clientbundle_test

import (
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/resource"
)

func TestLazyDetailIsAnOptionalClientCapability(t *testing.T) {
	var b clientbundle.Bundle
	def := resource.Descriptor{Key: "orders", Presentation: &resource.Presentation{}}
	if err := b.CheckComponents(def); err != nil {
		t.Fatal(err)
	}
	def.Presentation.LazyDetail = true
	if err := b.CheckComponents(def); err == nil || !strings.Contains(err.Error(), "orders") {
		t.Fatalf("missing capability: %v", err)
	}
	b.LazyDetail = true
	if err := b.CheckComponents(def); err != nil {
		t.Fatal(err)
	}
}

func TestMissingRegistrationIdentifiesClientRegistry(t *testing.T) {
	t.Parallel()
	var bundle clientbundle.Bundle
	for _, tc := range []struct {
		err      error
		owner    string
		id       string
		registry string
	}{
		{
			bundle.Check(clientbundle.Requirements{Pages: map[string]string{"Host/Report": "app.report"}}),
			"app.report", "Host/Report", "pagesDir or pages",
		},
		{
			bundle.Check(clientbundle.Requirements{Widgets: map[string]string{"app.widget.sales": "app.billing"}}),
			"app.billing", "app.widget.sales", "slots",
		},
		{
			bundle.CheckComponents(resource.Descriptor{
				Key: "inventory", Fields: []resource.Field{{Key: "stock_code", Component: "app.field.stock-code"}},
			}),
			"resource inventory field stock_code", "app.field.stock-code", "fields",
		},
	} {
		for _, part := range []string{tc.owner, tc.id, tc.registry + " in flintBuild", "rebuild"} {
			if tc.err == nil || !strings.Contains(tc.err.Error(), part) {
				t.Errorf("expected %q in registration error, got %v", part, tc.err)
			}
		}
	}
}
