package crud_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/schema"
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

type trashableArticle struct {
	ID        int64
	Name      string
	Revision  int64
	DeletedAt *time.Time
}

func (*trashableArticle) TableName() string { return "trashable_articles" }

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

func TestTrashedRowOmitsViewURLAndDeleteDeniedSurfacesMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	def := flint.Resource[trashableArticle]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete: true, BulkTrash: true,
		Presentation: resource.Presentation{View: resource.FullPage},
		Fields:       []flint.Field{fields.Text("name", "Name", fields.Editable())},
	}
	opts := modelOptions[trashableArticle]{
		Scope:     flint.AllRows[trashableArticle],
		Authorize: func(context.Context, resource.Operation, *trashableArticle) error { return nil },
		ValidateDelete: func(_ context.Context, op resource.Operation, row trashableArticle) error {
			if (op == resource.Delete || op == resource.Restore) && row.Name == "Locked" {
				return flint.DeleteDenied("Order is locked.")
			}
			return nil
		},
	}
	client := articleClient(t, flint.Model(withOptions(def, opts)))
	if err := schema.Create(client.Context(), "trashable_articles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("revision")
		table.DateTime("deleted_at").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	active := trashableArticle{Name: "Locked", Revision: 1}
	trashed := trashableArticle{Name: "Locked", Revision: 2, DeletedAt: &now}
	if err := model.Create(client.Context(), &active); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &trashed); err != nil {
		t.Fatal(err)
	}

	// Trashed rows omit viewUrl so they never link to a 404 /view route.
	client.Get("/office/articles?filter.deleted=only").
		AssertOK().
		AssertInertia("Flint/Resources/Index").
		AssertPropMissing("rows.0.viewUrl")
	client.Get("/office/articles").
		AssertOK().
		AssertInertia("Flint/Resources/Index").
		AssertProp("rows.0.viewUrl", "/office/articles/1/view")

	// DELETE, bulk-trash, and restore all return HTTP 422 with the single DeleteDenied message.
	assertDeleteDenied := func(label, body string) {
		t.Helper()
		var payload struct {
			Message      string `json:"message"`
			Notification struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"notification"`
		}
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("%s invalid JSON %q: %v", label, body, err)
		}
		if payload.Message != "Order is locked." || payload.Notification.Type != "warning" ||
			payload.Notification.Message != "Order is locked." {
			t.Fatalf("%s unexpected DeleteDenied payload: %+v", label, payload)
		}
	}
	del := client.DeleteJSON("/office/articles/1", map[string]any{"revision": "1"}).
		AssertStatus(http.StatusUnprocessableEntity)
	assertDeleteDenied("DELETE", del.Body)
	bulk := client.PostJSON("/office/articles/bulk-trash", map[string]any{
		"records": []map[string]string{{"id": "1", "revision": "1"}},
	}).AssertStatus(http.StatusUnprocessableEntity)
	assertDeleteDenied("bulk-trash", bulk.Body)
	restore := client.PatchJSON("/office/articles/2/restore", map[string]any{"revision": "2"}).
		AssertStatus(http.StatusUnprocessableEntity)
	assertDeleteDenied("restore", restore.Body)
}
