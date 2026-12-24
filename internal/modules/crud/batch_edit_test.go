package crud_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func batchEditDesk(rows []resource.RevisionedID) flint.Module {
	return flint.Module{
		ID:    "article.batch_desk",
		Pages: []string{"Flint/Dashboard"},
		Routes: []flint.Route{{
			Method:       http.MethodGet,
			Path:         "/article-batch",
			Page:         "Flint/Dashboard",
			ReadOnlyView: true,
			Handler: func(r *web.Request) *web.Response {
				desc, err := flint.DescribeBatchEdit(r, "articles", rows)
				if errors.Is(err, resource.ErrNotFound) {
					return web.Abort(http.StatusNotFound)
				}
				if err != nil {
					return web.Fail(err)
				}
				props := inertia.Props{}
				if desc != nil {
					props["batchEdit"] = desc
				}
				return inertia.Render("Flint/Dashboard", props)
			},
		}},
	}
}

func batchArticleDefinition(enable bool) flint.Resource[article] {
	def := flint.Resource[article]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Column("name"), fields.Editable(), fields.Required()),
			fields.Boolean("active", "Active", fields.Editable()),
		},
	}
	if enable {
		def.BatchEdit = []string{"title", "active"}
	}
	return def
}

func batchArticleOptions() modelOptions[article] {
	return modelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(context.Context, resource.Operation, *article) error { return nil },
		AuthorizeEdit: func(_ context.Context, row article) error {
			if row.Active {
				return resource.ErrForbidden
			}
			return nil
		},
		ValidateUpdate: func(_ context.Context, row article) (validation.Errors, error) {
			var invalid validation.Errors
			if row.Name == "forbidden-name" {
				invalid.Add("title", "That title is reserved.")
			}
			return invalid, nil
		},
	}
}

func TestBatchEditHTTPFlowAndDescribeBatchEdit(t *testing.T) {
	const (
		previewURL = articlesPath + "/batch-edit/preview"
		applyURL   = articlesPath + "/batch-edit/apply"
		deskURL    = "/office/article-batch"
	)

	refs := []resource.RevisionedID{
		{ID: "1", Revision: "1"},
		{ID: "2", Revision: "1"},
		{ID: "3", Revision: "1"},
	}
	// Enable BatchEdit via ExtendResource to verify external module patch support as well.
	extModule := flint.Module{
		ID: "articles.batch_ext",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource[article]("articles", func(ext *flint.ResourceExtension[article]) {
				ext.BatchEdit = []string{"title", "active"}
			}),
		},
	}

	c := articlePanelClient(t, nil,
		flint.CRUD(flint.Model(withOptions(batchArticleDefinition(false), batchArticleOptions()))),
		extModule,
		batchEditDesk(refs),
	)
	seedActionArticles(t, c)

	// Index exposes batchEdit with editable rows only (#1 and #2 are inactive/team 1; #3 is team 2).
	c.Get(articlesPath).AssertOK().
		AssertProp("batchEdit.previewUrl", previewURL).
		AssertProp("batchEdit.applyUrl", applyURL).
		AssertProp("batchEdit.columns.0.key", "title").
		AssertProp("batchEdit.columns.1.key", "active").
		AssertProp("batchEdit.rows.1.revision", "1").
		AssertPropMissing("batchEdit.rows.3")

	// Custom page DescribeBatchEdit exposes the same descriptor.
	c.Get(deskURL).AssertOK().
		AssertProp("batchEdit.previewUrl", previewURL).
		AssertProp("batchEdit.applyUrl", applyURL).
		AssertProp("batchEdit.rows.1.id", "1").
		AssertProp("batchEdit.rows.2.id", "2").
		AssertPropMissing("batchEdit.rows.3")

	// 400 on unknown field.
	c.PostJSON(previewURL, map[string]any{
		"records": []map[string]any{
			{"id": "1", "revision": "1", "values": map[string]any{"unknown": "x"}},
		},
	}).AssertStatus(http.StatusBadRequest)

	// 422 on validation error.
	c.PostJSON(previewURL, map[string]any{
		"records": []map[string]any{
			{"id": "1", "revision": "1", "values": map[string]any{"title": "forbidden-name"}},
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// 404 on out-of-scope record.
	c.PostJSON(previewURL, map[string]any{
		"records": []map[string]any{
			{"id": "3", "revision": "1", "values": map[string]any{"title": "Outside"}},
		},
	}).AssertStatus(http.StatusNotFound)

	// Valid preview -> returns diff and confirmation.
	payload := []map[string]any{
		{"id": "1", "revision": "1", "values": map[string]any{"title": "Updated One"}},
		{"id": "2", "revision": "1", "values": map[string]any{"title": "Updated Two", "active": true}},
	}
	prevResp := c.PostJSON(previewURL, map[string]any{"records": payload}).AssertOK()
	var preview resource.BatchEditPreview
	if err := json.Unmarshal([]byte(prevResp.Body), &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(preview.Rows) != 2 || preview.Confirmation == "" {
		t.Fatalf("unexpected preview body: %+v", preview)
	}

	// 400 on tampered confirmation.
	c.PostJSON(applyURL, map[string]any{
		"records":      payload,
		"confirmation": "bad-token",
	}).AssertStatus(http.StatusBadRequest)

	// 409 when external modification bumps revision after preview.
	if _, err := db.Exec(c.Context(), "UPDATE articles SET revision = 2 WHERE id = 2"); err != nil {
		t.Fatalf("bump revision: %v", err)
	}
	conflictResp := c.PostJSON(applyURL, map[string]any{
		"records":      payload,
		"confirmation": preview.Confirmation,
	}).AssertStatus(http.StatusConflict)
	var conflictBody struct {
		Code      string                       `json:"code"`
		Conflicts []resource.BatchEditConflict `json:"conflicts"`
	}
	if err := json.Unmarshal([]byte(conflictResp.Body), &conflictBody); err != nil {
		t.Fatalf("decode conflict: %v", err)
	}
	if conflictBody.Code != "records_changed" || len(conflictBody.Conflicts) != 1 || conflictBody.Conflicts[0].ID != "2" {
		t.Fatalf("unexpected conflict response: %+v", conflictBody)
	}

	// Re-preview with fresh revision and apply atomically.
	payload[1]["revision"] = "2"
	prevResp2 := c.PostJSON(previewURL, map[string]any{"records": payload}).AssertOK()
	var preview2 resource.BatchEditPreview
	if err := json.Unmarshal([]byte(prevResp2.Body), &preview2); err != nil {
		t.Fatalf("decode preview2: %v", err)
	}
	applyResp := c.PostJSON(applyURL, map[string]any{
		"records":      payload,
		"confirmation": preview2.Confirmation,
	}).AssertOK()
	var applyBody struct {
		Updated   int               `json:"updated"`
		Revisions map[string]string `json:"revisions"`
	}
	if err := json.Unmarshal([]byte(applyResp.Body), &applyBody); err != nil {
		t.Fatalf("decode apply: %v", err)
	}
	if applyBody.Updated != 2 || applyBody.Revisions["1"] != "2" || applyBody.Revisions["2"] != "3" {
		t.Fatalf("unexpected apply body: %+v", applyBody)
	}

	// Row #2 is now active -> AuthorizeEdit denies -> 403.
	c.PostJSON(previewURL, map[string]any{
		"records": []map[string]any{
			{"id": "2", "revision": "3", "values": map[string]any{"title": "Locked"}},
		},
	}).AssertStatus(http.StatusForbidden)
}

func TestBatchEditDisabledAndRolePreviewHTTP(t *testing.T) {
	// Resource without BatchEdit registers no batch-edit routes.
	disabledReg := flint.Model(withOptions(batchArticleDefinition(false), batchArticleOptions()))
	cDisabled := articlePanelClient(t, nil, flint.CRUD(disabledReg))
	seedActionArticles(t, cDisabled)
	cDisabled.Get(articlesPath).AssertOK().AssertPropMissing("batchEdit")
	cDisabled.PostJSON(articlesPath+"/batch-edit/preview", map[string]any{
		"records": []map[string]any{{"id": "1", "revision": "1", "values": map[string]any{"title": "X"}}},
	}).AssertStatus(http.StatusNotFound)

	// RolePreview hides batchEdit on index and custom desk and rejects preview/apply with 403.
	refs := []resource.RevisionedID{{ID: "1", Revision: "1"}}
	c := articlePanelClient(t, &access.Config{Source: &relationAccess{}},
		flint.CRUD(flint.Model(withOptions(batchArticleDefinition(true), batchArticleOptions()))),
		flint.RolePreview(),
		batchEditDesk(refs),
	)
	panel := flint.From(c.Context())
	if err := panel.Access().Start(c.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	seedActionArticles(t, c)

	base := "/office/access/preview/view/articles/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	c.Get(base + "/articles").AssertOK().AssertPropMissing("batchEdit")
	c.Get(base + "/article-batch").AssertOK().AssertPropMissing("batchEdit")
	c.PostJSON(base+"/articles/batch-edit/preview", map[string]any{
		"records": []map[string]any{{"id": "1", "revision": "1", "values": map[string]any{"title": "X"}}},
	}).AssertStatus(http.StatusForbidden)
}
