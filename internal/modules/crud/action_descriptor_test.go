package crud_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

func actionDesk(rows []resource.RevisionedID) flint.Module {
	return flint.Module{
		ID: "article.desk", Pages: []string{"Flint/Dashboard"},
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/article-desk/{action}", Page: "Flint/Dashboard", ReadOnlyView: true,
			Handler: func(r *web.Request) *web.Response {
				d, err := flint.DescribeAction(r, "articles", r.PathValue("action"), rows)
				if errors.Is(err, resource.ErrNotFound) {
					return web.Abort(http.StatusNotFound)
				}
				if err != nil {
					return web.Fail(err)
				}
				props := inertia.Props{}
				if d != nil {
					props["operation"] = d
				}
				return inertia.Render("Flint/Dashboard", props)
			},
		}},
	}
}

func TestDescribeActionHTTP(t *testing.T) {
	const desk = "/office/article-desk/"
	a := &articleActions{}
	rows := []resource.RevisionedID{{ID: "3", Revision: "1"}, {ID: "2", Revision: "1"}, {ID: "1", Revision: "1"}}
	c := articlePanelClient(t, nil, flint.CRUD(flint.Model(withOptions(a.definition(), a.options()))), actionDesk(rows))
	seedActionArticles(t, c)
	c.Get(desk+"activate").AssertOK().
		AssertProp("operation.action.key", "activate").AssertProp("operation.collectionUrl", articlesPath).
		AssertProp("operation.bulkUrl", massActivate).AssertProp("operation.rows.0.id", "2").
		AssertProp("operation.rows.1.url", activatePath).AssertPropMissing("operation.rows.2").
		AssertPropMissing("operation.rows.0.values").AssertPropMissing("operation.action.writes")
	c.Get(desk + "missing").AssertStatus(http.StatusNotFound)
	a.denyAction = true
	c.Get(desk + "activate").AssertOK().AssertPropMissing("operation")
	c.PostJSON(activatePath, map[string]any{"revision": "1", "confirmed": true}).AssertStatus(http.StatusForbidden)
	a.denyAction = false
	c.PostJSON(activatePath, map[string]any{"revision": "1", "confirmed": true}).AssertOK()
	c.Get(desk+"activate").AssertOK().AssertProp("operation.rows.1.stale", true).
		AssertProp("operation.rows.1.revision", "1").AssertPropMissing("operation.rows.1.url")
	rows[2].Revision = "2"
	c.Get(desk+"activate").AssertOK().AssertProp("operation.rows.1.disabledLabels.ru", "Уже активна.")
	// Ordinary editing is locked, yet this row still grants its archive action.
	c.Get(desk+"archive").AssertOK().AssertPropMissing("operation.bulkUrl").
		AssertProp("operation.rows.1.url", archivePath).
		AssertProp("operation.action.form.fields.0.key", "reason").AssertProp("operation.action.danger", true)
	if a.calls != 1 || a.writes != 1 {
		t.Fatal("describing an action invoked its handler")
	}
}

func TestDescribeActionRolePreview(t *testing.T) {
	a := &articleActions{}
	rows := []resource.RevisionedID{{ID: "1", Revision: "1"}}
	c := articlePanelClient(t, &access.Config{Source: &relationAccess{}},
		flint.CRUD(flint.Model(withOptions(a.definition(), a.options()))), flint.RolePreview(), actionDesk(rows))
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
	c.Get("/office/article-desk/activate").AssertOK().AssertProp("operation.rows.0.url", activatePath)
	base := "/office/access/preview/view/articles/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	c.Get(base + "/article-desk/activate").AssertOK().AssertPropMissing("operation")
	c.PostJSON(base+"/articles/1/actions/activate", map[string]any{"revision": "1", "confirmed": true}).
		AssertStatus(http.StatusForbidden)
	if a.calls != 0 {
		t.Fatal("preview executed an action")
	}
}

func TestRecordActionBulkAccessFailure(t *testing.T) {
	a := &articleActions{}
	options := a.options()
	var denied error
	options.Authorize = func(_ context.Context, op resource.Operation, row *article) error {
		if op == resource.Update && row != nil {
			return denied
		}
		return nil
	}
	c := articlePanelClient(t, nil, flint.CRUD(flint.Model(withOptions(a.definition(), options))))
	seedActionArticles(t, c)
	for _, wrapped := range []error{resource.ErrNotFound, resource.ErrInvalidQuery} {
		denied = errors.Join(access.ErrUnavailable, wrapped)
		c.PostJSON(massActivate, map[string]any{
			"records": []resource.RevisionedID{{ID: "1", Revision: "1"}}, "confirmed": true,
		}).AssertStatus(http.StatusServiceUnavailable)
	}
	if a.calls != 0 || a.writes != 0 {
		t.Fatal("access failure reached the writer")
	}
}
