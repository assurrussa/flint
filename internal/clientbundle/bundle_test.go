package clientbundle_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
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

func TestSlugEditorCapability(t *testing.T) {
	t.Parallel()
	slug := fields.Slug("address", "Address", fields.SlugFrom("title"))
	slug.Create = true
	def := resource.Descriptor{Key: "articles", Fields: []resource.Field{fields.Text("title", "Title", fields.Editable()), slug}}
	for _, client := range []panelweb.Client{panelweb.React, panelweb.Vue} {
		b := clientbundle.Bundle{Manifest: clientbundle.Manifest{Client: client, Contract: 9}}
		err := b.CheckComponents(def)
		for _, want := range []string{
			"resource articles field address", "slugEditor", "cmd/flint-ui -client " + string(client), "rebuild the client",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("missing %q in startup diagnostic: %v", want, err)
			}
		}
		b.SlugEditor = true
		if err := b.CheckComponents(def); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSlugEditorNotRequired(t *testing.T) {
	t.Parallel()
	b := clientbundle.Bundle{Manifest: clientbundle.Manifest{Components: []string{"host.address"}}}
	def := resource.Descriptor{Key: "articles", Fields: []resource.Field{
		fields.Text("slug", "Slug", fields.Editable()),
		fields.Slug("read_only", "Read only", fields.SlugFrom("slug")),
		fields.Slug("custom", "Custom", fields.SlugFrom("slug"), fields.Editable(), fields.Component("host.address")),
	}}
	if err := b.CheckComponents(def); err != nil {
		t.Fatal(err)
	}
	b.Components = nil
	if err := b.CheckCapabilities(def); err != nil {
		t.Fatalf("a missing host component is not a missing SDK capability: %v", err)
	}
	if err := b.CheckComponents(def); err == nil || !strings.Contains(err.Error(), "host.address") {
		t.Fatalf("custom renderer must still be registered: %v", err)
	}
}

func TestSlugEditorInIndependentSection(t *testing.T) {
	t.Parallel()
	type article struct {
		ID       int64
		Revision int64
		Title    string
		Address  string
	}
	slug := fields.Slug("address", "Address", fields.SlugFrom("title"))
	slug.Update = true
	modelResource, err := laravelmodel.Compile(resource.Definition[article]{
		Key: "articles", Title: "Articles", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("title", "Title"), slug},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "details", Title: "Details", Sections: []resource.FormSection{{
				Key: "link", Title: "Link", Fields: []string{"address"}, SaveIndependently: true,
			}},
		}}}},
	}, laravelmodel.Options[article]{
		Scope:     func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	b := clientbundle.Bundle{Manifest: clientbundle.Manifest{Client: panelweb.Vue, IndependentSections: true}}
	if err := b.CheckComponents(modelResource.Definition()); err == nil || !strings.Contains(err.Error(), "slugEditor") {
		t.Fatalf("missing editor for update-only field in section: %v", err)
	}
	b.SlugEditor = true
	if err := b.CheckComponents(modelResource.Definition()); err != nil {
		t.Fatal(err)
	}
}
