package flint_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestResourceListTitleAction(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			cfg := flint.Config{BasePath: "/office", Client: frontend, Authorize: func(*web.Request) error { return nil }}
			create, list := true, true
			var target string
			calls := 0
			def := connectionDefinition("reports")
			def.Fields[0].Filter = true
			registration := flint.Model(def, flint.ModelOptions[connectionRecord]{
				Scope: func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
				Authorize: func(_ context.Context, op resource.Operation, _ *connectionRecord) error {
					if op == resource.List && list || op == resource.Create && create {
						return nil
					}
					return resource.ErrForbidden
				},
				TitleAction: func(ctx context.Context, view resource.ListContext) (resource.ListTitleAction, error) {
					calls++
					switch view.Filters["name"] {
					case "file":
						view.Filters["name"] = "tampered"
						return resource.ListTitleAction{Label: "Add file", URL: view.CreateURL}, nil
					case "custom":
						return resource.ListTitleAction{Label: "Review", URL: flint.PanelURLFromContext(ctx, "/review")}, nil
					case "invalid":
						return resource.ListTitleAction{Label: "Leave", URL: target}, nil
					default:
						return resource.ListTitleAction{}, nil
					}
				},
			})
			panel := flint.NewWithModules(cfg, flint.CRUD(registration))
			app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
			execConnectionFixture(t, app.Context(), connectionRecordsDDL)
			const path = "/office/reports"
			app.Get(path).AssertOK().AssertPropMissing("titleAction").AssertProp("resource.canCreate", true)
			app.Get(path+"?filter.name=file").AssertOK().AssertProp("titleAction.url", path+"/create?filter.name=file").
				AssertProp("filters.name", "file")
			create = false
			app.Get(path+"?filter.name=file").AssertOK().AssertPropMissing("titleAction.url").AssertProp("titleAction.label", "Add file")
			app.Get(path+"?filter.name=custom").AssertOK().AssertProp("titleAction.url", "/office/review")
			app.Get(path + "/create").AssertStatus(http.StatusForbidden)
			for _, target = range []string{"//external.test", "https://external.test", "/\\external.test"} {
				app.Get(path + "?filter.name=invalid").AssertStatus(http.StatusInternalServerError)
			}
			before := calls
			list = false
			app.Get(path).AssertStatus(http.StatusForbidden)
			if calls != before {
				t.Fatal("title action evaluated for a denied list")
			}
		})
	}
}

func TestResourceListTitleActionTrash(t *testing.T) {
	cfg := flint.Config{Authorize: func(*web.Request) error { return nil }}
	def := connectedDeleteDefinition("reports", true)
	var captured resource.ListContext
	reg := flint.Model(def, flint.ModelOptions[connectedTrashRow]{
		Scope: func(_ context.Context, q *model.Builder[connectedTrashRow]) *model.Builder[connectedTrashRow] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *connectedTrashRow) error { return nil },
		TitleAction: func(_ context.Context, list resource.ListContext) (resource.ListTitleAction, error) {
			captured = list
			return resource.ListTitleAction{}, nil
		},
	})
	panel := flint.NewWithModules(cfg, flint.CRUD(reg))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "fixture_"))
	execConnectionFixture(t, app.Context(),
		"CREATE TABLE connected_trash_rows (id INTEGER PRIMARY KEY, name TEXT, revision INTEGER, deleted_at TIMESTAMP)")
	for _, raw := range []string{"0", "false", "", "1", "true"} {
		app.Get("/admin/reports?filter.deleted=" + raw).AssertOK()
		if _, leaked := captured.Filters["deleted"]; leaked {
			t.Fatalf("heading received a raw trash selection absent from ListScope: %v", captured.Filters)
		}
		wantTrash := raw == "1" || raw == "true"
		if captured.Trashed != wantTrash || (captured.CreateURL == "") != wantTrash {
			t.Fatalf("unexpected heading context for deleted=%q: %+v", raw, captured)
		}
	}
}
