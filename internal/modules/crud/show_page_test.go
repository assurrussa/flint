package crud_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestFullPageShowView(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{View: resource.FullPage},
		Fields:       []flint.Field{fields.Text("name", "Name", fields.Editable())},
	}
	opts := modelOptions[article]{
		Scope:     flint.AllRows[article],
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	}
	client := articleClient(t, flint.Model(withOptions(def, opts)))
	row := article{Name: "First", Revision: 1}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	client.Get("/office/articles").
		AssertOK().
		AssertInertia("Flint/Resources/Index").
		AssertProp("rows.0.viewUrl", "/office/articles/1/view")
	client.Get("/office/articles/1/view").
		AssertOK().
		AssertInertia("Flint/Resources/Show").
		AssertProp("record.id", "1").
		AssertProp("backUrl", "/office/articles")
	client.Get("/office/articles/1/view?page=2").
		AssertOK().
		AssertInertia("Flint/Resources/Show").
		AssertProp("backUrl", "/office/articles?page=2")
}

func TestOpenRecordFullPageAndLazyDetailRichTextDocs(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	def := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{View: resource.FullPage, LazyDetail: true},
		Fields:       []flint.Field{fields.RichText("name", "Body", fields.HideOnIndex(), fields.Editable())},
	}
	opts := modelOptions[article]{
		Scope:     flint.AllRows[article],
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
	}
	reg := flint.Model(withOptions(def, opts))
	client := articleClient(t, reg)
	const doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Docs",` +
		`"marks":[{"type":"link","attrs":{"href":"https://example.com/docs"}}]}]}]}`
	row := article{Name: doc, Revision: 1}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	var detailURL string
	index := client.Get("/office/articles").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("rows.0.detailUrl", func(u string) bool {
				detailURL = u
				return u != ""
			})
		})
	if strings.Contains(index.Body, `"type":"link"`) {
		t.Fatal("index must omit raw rich text link marks")
	}
	if detailURL == "" {
		t.Fatalf("missing detailUrl on lazy detail row: %s", index.Body)
	}
	detail := client.Get(detailURL).AssertOK()
	if !strings.Contains(detail.Body, `"richTextDocs"`) || !strings.Contains(detail.Body, `https://example.com/docs`) {
		t.Fatalf("lazy detail response missing richTextDocs: %s", detail.Body)
	}

	compiled, err := panelweb.CompileRegistration(reg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := panel.WithPrincipal(client.Context(), articleEditor())
	req := web.NewRequest(httptest.NewRequestWithContext(ctx, http.MethodGet, "/office/open-first", nil)).WithContext(ctx)
	resp := crud.OpenRecord(req, map[string]laravelmodel.Compiled{"articles": compiled}, "articles", "1")
	if resp == nil || resp.Status != http.StatusOK {
		t.Fatalf("OpenRecord with explicit id returned %v", resp)
	}
}
