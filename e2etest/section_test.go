package e2etest_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"testing"
	"testing/fstest"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestSectionHTTP(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	const item = "/manage/products/1"
	const path = item + "/sections/identity"
	const cost = item + "/sections/cost"
	form := h.client.Get(item + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
	form.AssertProp("sectionState.sections.identity.saveUrl", path).AssertProp("sectionState.sections.cost.saveUrl", cost)
	state := form.Prop[struct {
		Sections map[string]resource.SectionDescriptor `json:"sections"`
	}]("sectionState")
	snapshot := state.Sections["identity"].Snapshot
	if snapshot == "" {
		t.Fatal("no section token")
	}
	patch := func(token string, values map[string]any) map[string]any {
		return map[string]any{"snapshot": token, "values": values}
	}
	values := map[string]any{"name": "Fresh"}
	valid := patch(snapshot, values)
	h.client.PatchJSON(path, patch("", values)).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, patch(snapshot+"x", values)).AssertStatus(http.StatusUnprocessableEntity)
	for _, body := range []map[string]any{{"snapshot": snapshot}, {"snapshot": snapshot, "values": nil}} {
		h.client.PatchJSON(path, body).AssertStatus(http.StatusUnprocessableEntity).
			AssertJSONPath("errorCodes._form", "invalid_section_values")
	}
	h.client.PatchJSON(cost, patch(snapshot, map[string]any{"price": "34"})).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(item+"/sections/other", valid).AssertStatus(http.StatusNotFound)
	h.client.PatchJSON("/manage/products/2/sections/identity", valid).AssertStatus(http.StatusNotFound)
	h.client.WithHeader("X-User", "reader").PatchJSON(path, valid).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, patch(snapshot, map[string]any{"name": "Bad", "price": 100})).
		AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, map[string]any{"snapshot": snapshot, "revision": "1", "values": values}).
		AssertStatus(http.StatusBadRequest)
	base := "/manage/access/preview/view/editor/" + base64.RawURLEncoding.EncodeToString([]byte("/manage"))
	h.client.Get(base + "/products/1/edit").AssertOK().AssertPropMissing("sectionState")
	h.client.PatchJSON(base+"/products/1/sections/identity", valid).AssertStatus(http.StatusForbidden)
	h.client.PatchJSON(path, patch(snapshot, map[string]any{"name": "First"})).AssertOK().
		AssertJSONPath("changed", false).AssertJSONPath("sectionState.revision", "1")
	h.client.PatchJSON(path, valid).AssertOK().AssertJSONPath("changed", true).AssertJSONPath("sectionState.revision", "2").
		AssertJSONPath("sectionState.sections.identity.values.name", "Fresh").
		AssertJSONPath("sectionState.sections.cost.saveUrl", cost).
		AssertDontSee("private")
	h.client.PatchJSON(path, valid).AssertStatus(http.StatusConflict).AssertJSONPath("code", "section_changed").
		AssertJSONPath("sectionState.sections.identity.values.name", "Fresh").AssertDontSee("private")
	h.client.PatchJSON(cost, patch(state.Sections["cost"].Snapshot, map[string]any{"price": "0"})).AssertOK().
		AssertJSONPath("sectionState.sections.cost.values.price", "0").AssertJSONPath("sectionState.revision", "3")
	page, err := h.journal.History(h.client.Context(), audit.Subject("products", "1"))
	if err != nil || len(page.Entries) != 2 || page.Entries[1].After["name"] != "Fresh" {
		t.Fatalf("section history: %+v %v", page, err)
	}
}

func TestSectionHookRollsBackHistory(t *testing.T) {
	t.Parallel()
	h := newHistoryFixture(t, true)
	const item = "/manage/products/1"
	form := h.client.Get(item + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
	token := form.Prop[string]("sectionState.sections.identity.snapshot")
	h.client.PatchJSON(item+"/sections/identity", map[string]any{
		"snapshot": token, "values": map[string]any{"name": "Rejected"},
	}).AssertStatus(http.StatusForbidden)
	h.client.Get(item+"/edit").AssertOK().
		AssertProp("sectionState.revision", "1").
		AssertProp("sectionState.sections.identity.values.name", "First").
		AssertProp("sectionState.sections.identity.snapshot", token)
	page, err := h.journal.History(h.client.Context(), audit.Subject("products", "1"))
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("failed section save left history: %+v %v", page, err)
	}
}

func TestSectionClientCompatibility(t *testing.T) {
	t.Parallel()
	p := flint.New(panelConfig(), flint.CRUD(historyResource()))
	assertStartupError(t, p, "requires independent sections")
}

func TestEditSectionsOnCustomPage(t *testing.T) {
	t.Parallel()
	if _, err := flint.EditSections(nil, "products", "1", "identity"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unverified page request: %v", err)
	}
	var reads int
	var denied bool
	options := flint.ModelOptions[historyProduct]{
		Scope: func(ctx context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			if db.InTransaction(ctx) {
				reads++
			}
			return q.WhereEq("team", "north")
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AuthorizeEdit: func(context.Context, historyProduct) error {
			if denied {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	c := sectionPageClient(t, options, false)
	page := c.Get("/office/desk/1").AssertOK().AssertInertia("Host/Desk")
	page.AssertProp("data.cost.fields.0.currency", "USD")
	page.AssertProp("data.identity.targetKey", "1").AssertProp("data.identity.saveUrl", "/office/products/1/sections/identity").
		AssertProp("data.identity.values.name", "First").AssertProp("data.identity.fields.0.label", "Product name").
		AssertProp("data.identity.fields.0.labels.ru", "Название").AssertProp("data.identity.fields.0.required", true).
		AssertProp("data.identity.fields.0.component", "catalog.code").AssertProp("data.identity.fields.1.key", "team").
		AssertProp("data.identity.choices.team.0.value", "north").AssertProp("data.cost.values.price", "10").
		AssertPropMissing("data.other").AssertPropMissing("data.identity.values.price").
		AssertPropMissing("data.cost.choices").AssertPropMissing("data.identity.fields.0.column")
	forms := page.Prop[map[string]resource.SectionForm]("data")
	identity, cost := forms["identity"], forms["cost"]
	if reads != 1 || len(forms) != 2 || identity.Snapshot == "" || cost.Snapshot == "" || identity.Snapshot == cost.Snapshot {
		t.Fatalf("expected two signed baselines from one locked read: %d, %+v", reads, forms)
	}
	c.Get("/office/desk/2").AssertStatus(http.StatusNotFound)
	c.Get("/office/products/1/edit").AssertOK().AssertProp("sectionState.sections.identity.snapshot", identity.Snapshot)
	patch := map[string]any{"snapshot": identity.Snapshot, "values": map[string]string{"name": "Updated"}}
	denied = true
	c.Get("/office/desk/1").AssertStatus(http.StatusForbidden)
	c.PatchJSON(identity.SaveURL, patch).AssertStatus(http.StatusForbidden)
	denied = false
	c.PatchJSON(identity.SaveURL, patch).AssertOK().AssertJSONPath("sectionState.sections.identity.values.name", "Updated")
	c.PatchJSON(identity.SaveURL, patch).AssertStatus(http.StatusConflict)
	c.PatchJSON(cost.SaveURL, map[string]any{"snapshot": cost.Snapshot, "values": map[string]string{"price": "0"}}).AssertOK()
}

func sectionPageClient(t *testing.T, opts flint.ModelOptions[historyProduct], single bool) *laraveltest.Client {
	t.Helper()
	cfg := panelConfig()
	cfg.BasePath = "/office"
	cfg.ClientFS = fstest.MapFS{
		"app.js":    {Data: []byte("// stub")},
		"style.css": {Data: []byte("/* stub */")},
		"flint-manifest.json": {Data: []byte(`{
			"client":"react", "contract":9, "independentSections":true, "components":["catalog.code"],
			"pages":["Flint/Root","Flint/Error","Flint/Resources/Index","Flint/Resources/Form","Host/Desk"]
		}`)},
	}
	products := flint.Model(flint.Resource[historyProduct]{
		Key: "products", Title: "Products", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Select("team", "Team", []resource.Choice{{Value: "north", Label: "North"}}, fields.Editable()),
			fields.Text("name", "Product name", fields.Required(), fields.Editable(), fields.Component("catalog.code"),
				fields.Labels(map[string]string{"ru": "Название"})),
			fields.Integer("price", "Price", fields.Editable(), fields.Currency("USD")),
			fields.Text("secret", "Additional information", fields.Editable()),
		},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
			Key: "item", Title: "Item", Sections: []resource.FormSection{
				{Key: "identity", Title: "Product", Fields: []string{"name", "team"}, SaveIndependently: true},
				{Key: "cost", Title: "Cost", Fields: []string{"price"}, SaveIndependently: true},
				{Key: "other", Title: "Other", Fields: []string{"secret"}, SaveIndependently: true},
			},
		}}}},
	}.WithOptions(opts))
	desk := flint.Page(flint.PageOptions{
		ID: "desk", Path: "/desk/{id}", Title: "Desk", Component: "Host/Desk", Hidden: true,
		Load: func(r *web.Request) (any, error) {
			if single {
				return flint.EditSection(r, "products", r.PathValue("id"), "identity")
			}
			return flint.EditSections(r, "products", r.PathValue("id"), "identity", "cost")
		},
	})
	modules := []flint.Module{flint.CRUD(products), desk}
	if single {
		// Exercise the section guard even on a host-declared safe read.
		desk.Routes[0].ReadOnlyView = true
		actor := flint.Principal{Namespace: "test", Subject: "operator"}
		source := &accessFixtureSource{snapshot: flint.AccessSnapshot{
			Generation: 1, Members: []flint.Principal{actor},
			Roles: []flint.AccessRole{
				{ID: "editor", Name: "Editor", Permissions: []string{
					flint.ResourcePermission("products", resource.List), flint.ResourcePermission("products", resource.Update),
				}},
				{ID: "preview", Name: "Preview", Permissions: []string{flint.AccessPreview}},
			}, Assignments: []flint.AccessAssignment{{Principal: actor, RoleID: "editor"}, {Principal: actor, RoleID: "preview"}},
		}}
		modules = append(modules, flint.Access(flint.AccessConfig{Source: source, Headless: true}), flint.RolePreview())
	}
	panel := flint.New(cfg, modules...)
	c := laraveltest.New(t, appearanceAppOptions(t, panel, "desk_"))
	if single {
		if err := panel.Access().Start(c.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(panel.Access().Stop)
		waitForAccess(t, panel)
	}
	for _, sql := range []string{
		"CREATE TABLE history_products (id INTEGER PRIMARY KEY, price INTEGER, revision INTEGER, name TEXT, secret TEXT, team TEXT)",
		"INSERT INTO history_products VALUES (1, 10, 1, 'First', 'private', 'north'), (2, 20, 1, 'Second', 'secret', 'south')",
	} {
		if _, err := db.Exec(c.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestSingleSectionOnCustomPage(t *testing.T) {
	t.Parallel()
	if _, err := flint.EditSection(nil, "products", "1", "identity"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unverified request: %v", err)
	}
	denied := false
	c := sectionPageClient(t, flint.ModelOptions[historyProduct]{
		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return q.WhereEq("team", "north")
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AuthorizeEdit: func(context.Context, historyProduct) error {
			if denied {
				return resource.ErrForbidden
			}
			return nil
		},
	}, true)
	const path = "/office/desk/1"
	c.Get(path).AssertOK().AssertProp("data.values.name", "First").
		AssertProp("data.saveUrl", "/office/products/1/sections/identity").
		AssertPropMissing("data.values.price").AssertDontSee("private")
	c.Get("/office/desk/2").AssertStatus(http.StatusNotFound).AssertDontSee("Second").AssertDontSee("saveUrl")
	preview := "/office/access/preview/view/editor/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	c.Get(preview + "/desk/1").AssertStatus(http.StatusForbidden).AssertDontSee("First").AssertDontSee("saveUrl")
	denied = true
	c.Get(path).AssertStatus(http.StatusForbidden).AssertDontSee("First").AssertDontSee("saveUrl")
}
