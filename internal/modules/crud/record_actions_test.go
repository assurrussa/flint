package crud_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	articlesPath = "/office/articles"
	activatePath = articlesPath + "/1/actions/activate"
	archivePath  = articlesPath + "/1/actions/archive"
	massActivate = articlesPath + "/bulk-actions/activate"
)

type archiveInput struct {
	Reason  string
	Comment string
}

type articleActions struct {
	denyUpdate, denyAction, invalidModel, abortSecond, extraOutput bool
	calls, writes                                                  int
}

func (a *articleActions) definition() flint.Resource[article] {
	return flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Column("name"), fields.Editable()),
			fields.Boolean("active", "Active"),
		},
	}
}

func (a *articleActions) options() flint.ModelOptions[article] {
	const blocked = "Already active."
	other := resource.Equal("reason", "other")
	return flint.ModelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if a.denyUpdate && op == resource.Update {
				return resource.ErrForbidden
			}
			return nil
		},
		AuthorizeEdit: func(_ context.Context, row article) error {
			if row.Active {
				return resource.ErrForbidden
			}
			return nil
		},
		RecordActions: []flint.RecordAction[article]{
			flint.Action[article]("activate", "Activate").Confirm("Activate?").AllowBulk().
				Authorize(a.policy).Available(func(_ context.Context, row article) string {
				if row.Active {
					return blocked
				}
				return ""
			}).
				DisabledLabels(map[string]map[string]string{blocked: {"ru": "Уже активна."}}).
				Writes("active").Handle(a.activate),
			flint.FormAction[article, archiveInput]("archive", "Archive").Danger().
				Fields(fields.Select("reason", "Reason", []resource.Choice{
					{Value: "other", Label: "Other"}, {Value: "expired", Label: "Expired"},
				}, fields.Required()), fields.Textarea("comment", "Comment")).
				Rules(map[string]resource.FieldRules{"comment": {VisibleWhen: other, RequiredWhen: other}}).
				Authorize(a.policy).Writes("active").Handle(a.archive),
		},
		ValidateUpdate: func(_ context.Context, row article) (validation.Errors, error) {
			if a.invalidModel && row.Active {
				return validation.Errors{{Field: "Name", Messages: []string{"Not ready."}}}, nil
			}
			return nil, nil
		},
		AfterWrite: func(_ context.Context, _ resource.Operation, row article) error {
			a.writes++
			if a.abortSecond && row.ID == 2 {
				return resource.ErrForbidden
			}
			return nil
		},
	}
}

func (a *articleActions) policy(context.Context, article) error {
	if a.denyAction {
		return resource.ErrForbidden
	}
	return nil
}

func (a *articleActions) activate(context.Context, article) (map[string]any, error) {
	a.calls++
	if a.extraOutput {
		return map[string]any{"active": true, "title": "Overwritten"}, nil
	}
	return map[string]any{"active": true}, nil
}

func (a *articleActions) archive(_ context.Context, _ article, input archiveInput) (map[string]any, error) {
	a.calls++
	if input.Reason == "other" && input.Comment != "Reviewed" {
		return nil, resource.ErrForbidden
	}
	return map[string]any{"active": false}, nil
}

func seedActionArticles(t *testing.T, c *laraveltest.Client) {
	t.Helper()
	for _, team := range []int64{1, 1, 2} {
		if err := model.Create(c.Context(), &article{TeamID: team, Name: "Draft", Revision: 1}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordActionHTTP(t *testing.T) {
	a := &articleActions{}
	c := articleClient(t, flint.Model(a.definition(), a.options()))
	seedActionArticles(t, c)
	c.Get(articlesPath).AssertOK().AssertProp("rows.0.recordActions.0.url", activatePath).
		AssertProp("recordActions.0.bulkUrl", massActivate).AssertProp("recordActions.1.form.fields.0.key", "reason").
		AssertPropMissing("recordActions.0.writes").AssertPropMissing("recordActions.1.bulkUrl").
		AssertPropMissing("rows.0.recordActions.2").AssertPropMissing("recordActions.2")
	request := map[string]any{"revision": "1", "confirmed": true}
	c.PostJSON(articlesPath+"/3/actions/activate", request).AssertStatus(http.StatusNotFound)
	c.PostJSON(activatePath, map[string]string{"revision": "1"}).AssertStatus(http.StatusUnprocessableEntity)
	c.PostJSON(activatePath, map[string]any{"revision": "1", "active": true}).AssertStatus(http.StatusBadRequest)
	c.PatchJSON(articlesPath+"/1", map[string]any{"revision": "1", "values": map[string]any{"active": true}}).
		AssertStatus(http.StatusUnprocessableEntity)
	a.denyUpdate = true
	c.Get(articlesPath).AssertOK().AssertPropMissing("recordActions")
	c.PostJSON(activatePath, request).AssertStatus(http.StatusForbidden)
	a.denyUpdate, a.denyAction = false, true
	c.Get(articlesPath).AssertOK().AssertPropMissing("rows.0.recordActions")
	c.PostJSON(activatePath, request).AssertStatus(http.StatusForbidden)
	if a.calls != 0 || a.writes != 0 {
		t.Fatal("rejected request reached the handler")
	}
	a.denyAction, a.invalidModel = false, true
	c.PostJSON(activatePath, request).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.title", "Not ready.")
	a.invalidModel, a.extraOutput = false, true
	c.PostJSON(activatePath, request).AssertStatus(http.StatusUnprocessableEntity)
	a.extraOutput = false
	c.PostJSON(activatePath, request).AssertOK().AssertJSONPath("location", articlesPath)
	c.PostJSON(activatePath, request).AssertStatus(http.StatusConflict)
	request["revision"] = "2"
	c.PostJSON(activatePath, request).AssertStatus(http.StatusConflict).AssertJSONPath("code", "action_unavailable")
	c.Get(articlesPath).AssertOK().AssertProp("rows.0.revision", "2").AssertPropMissing("rows.0.editUrl").
		AssertProp("rows.0.recordActions.0.disabledLabels.ru", "Уже активна.").
		AssertProp("rows.0.recordActions.1.url", archivePath).AssertProp("rows.0.values.title", "Draft")
	c.Get(articlesPath + "/1/edit").AssertStatus(http.StatusForbidden)
	if a.writes != 1 {
		t.Fatalf("unexpected writes: %d", a.writes)
	}
}

func TestRecordActionFormAndDirectGo(t *testing.T) {
	a := &articleActions{}
	c := articleClient(t, flint.Model(a.definition(), a.options()))
	seedActionArticles(t, c)
	ctx := flint.WithPrincipal(c.Context(), articleEditor())
	p := flint.From(ctx)
	if err := p.RunRecordAction(ctx, "articles", "1", "activate", "1"); err == nil {
		t.Fatal("legacy call bypassed confirmation")
	}
	out, err := p.ExecuteRecordAction(ctx, "articles", "1", "activate", resource.ActionCommand{Revision: "1", Confirmed: true})
	if err != nil || out.Changed != 1 || !slices.Equal(out.Records, []resource.RevisionedID{{ID: "1", Revision: "2"}}) {
		t.Fatalf("activate: %+v, %v", out, err)
	}
	edit := resource.UpdateCommand{Revision: "2", Values: map[string]any{"title": "Ignored"}}
	if _, err := p.UpdateRecord(ctx, "articles", "1", edit); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("edit policy: %v", err)
	}
	for _, values := range []map[string]string{
		{"reason": "other"}, {"reason": "expired", "comment": "Hidden"}, {"reason": "unknown"}, {"active": "false"},
	} {
		c.PostJSON(archivePath, map[string]any{"revision": "2", "confirmed": true, "values": values}).
			AssertStatus(http.StatusUnprocessableEntity)
	}
	if a.calls != 1 {
		t.Fatal("invalid form reached the handler")
	}
	form := resource.ActionCommand{Revision: "2", Confirmed: true, Values: map[string]any{"reason": "other", "comment": "Reviewed"}}
	out, err = p.ExecuteRecordAction(ctx, "articles", "1", "archive", form)
	if err != nil || out.Changed != 1 || !slices.Equal(out.Records, []resource.RevisionedID{{ID: "1", Revision: "3"}}) {
		t.Fatalf("archive: %+v, %v", out, err)
	}
	c.PostJSON(archivePath, map[string]any{"revision": "3", "confirmed": true, "values": form.Values}).
		AssertOK().AssertJSONMissingPath("notification")
	if a.writes != 2 {
		t.Fatalf("no-op wrote a row: %d", a.writes)
	}
}

func TestRecordActionAtomicSelection(t *testing.T) {
	a := &articleActions{}
	c := articleClient(t, flint.Model(a.definition(), a.options()))
	seedActionArticles(t, c)
	refs := []resource.RevisionedID{{ID: "2", Revision: "1"}, {ID: "1", Revision: "1"}}
	request := map[string]any{"records": refs, "confirmed": true}
	c.PostJSON(articlesPath+"/bulk-actions/archive", request).AssertStatus(http.StatusForbidden)
	c.PostJSON(articlesPath+"/bulk-actions/unregistered", request).AssertStatus(http.StatusNotFound)
	c.PostJSON(massActivate, map[string]any{"records": refs}).AssertStatus(http.StatusUnprocessableEntity)
	for _, invalid := range [][]resource.RevisionedID{nil, {refs[0], refs[0]}, make([]resource.RevisionedID, 101)} {
		c.PostJSON(massActivate, map[string]any{"records": invalid, "confirmed": true}).AssertStatus(http.StatusBadRequest)
	}
	refs[0].Revision = "2"
	c.PostJSON(massActivate, request).AssertStatus(http.StatusConflict).AssertJSONPath("code", "records_changed")
	if a.calls != 0 {
		t.Fatal("stale batch reached a callback")
	}
	refs[0].Revision = "1"
	a.abortSecond = true
	c.PostJSON(massActivate, request).AssertStatus(http.StatusForbidden)
	if a.writes != 2 {
		t.Fatal("both transactional hooks should have run")
	}
	for _, id := range []int64{1, 2} {
		row, err := model.Query[article]().Find(c.Context(), id)
		if err != nil || row.Active || row.Revision != 1 {
			t.Fatalf("leaked partial write: %+v, %v", row, err)
		}
	}
	a.abortSecond = false
	ctx := flint.WithPrincipal(c.Context(), articleEditor())
	out, err := flint.From(ctx).ExecuteBulkRecordAction(ctx, "articles", "activate",
		resource.BulkActionCommand{Records: refs, Confirmed: true})
	want := []resource.RevisionedID{{ID: "1", Revision: "2"}, {ID: "2", Revision: "2"}}
	if err != nil || out.Changed != 2 || !slices.Equal(out.Records, want) || refs[0].ID != "2" {
		t.Fatalf("batch: %+v, %v", out, err)
	}
}

func (a *articleActions) withAccess(t *testing.T, source flint.AccessSource) *laraveltest.Client {
	t.Helper()
	def := a.definition()
	def.Actions = []resource.Action[article]{legacyRename(a.policy)}
	opts := a.options()
	opts.RecordActions = append(opts.RecordActions,
		flint.Action[article]("restricted", "Restricted").Permission("articles.restricted").
			Authorize(a.policy).Writes("active").Handle(a.activate))
	c := articlePanelClient(t, &flint.AccessConfig{Source: source},
		flint.CRUD(flint.Model(def, opts)), flint.RolePreview())
	panel := flint.From(c.Context())
	if err := panel.StartAccess(c.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.WaitAccessReady(ctx); err != nil {
		t.Fatal(err)
	}
	seedActionArticles(t, c)
	return c
}

type articleRoles struct{}

func (articleRoles) Load(ctx context.Context) (flint.AccessSnapshot, error) {
	snapshot, err := (&relationAccess{}).Load(ctx)
	snapshot.Superusers = nil
	snapshot.Assignments = []flint.AccessAssignment{{Principal: articleEditor(), RoleID: "articles"}}
	return snapshot, err
}

func TestRecordActionRolePermission(t *testing.T) {
	a := &articleActions{}
	c := a.withAccess(t, articleRoles{})
	c.Get(articlesPath).AssertOK().AssertProp("recordActions.0.key", "activate").AssertPropMissing("recordActions.2")
	c.PostJSON(articlesPath+"/1/actions/restricted", map[string]any{"revision": "1"}).AssertStatus(http.StatusForbidden)
	ctx := flint.WithPrincipal(c.Context(), articleEditor())
	err := flint.From(ctx).RunRecordAction(ctx, "articles", "1", "restricted", "1")
	if !errors.Is(err, resource.ErrForbidden) || a.calls != 0 {
		t.Fatalf("restricted action with ordinary update grant: %v, calls %d", err, a.calls)
	}
}

func TestRecordActionRolePreview(t *testing.T) {
	a := &articleActions{}
	c := a.withAccess(t, &relationAccess{})
	c.Get(articlesPath).AssertOK().AssertProp("recordActions.2.key", "restricted").
		AssertProp("rows.0.rowActions.0.url", articlesPath+"/1/actions/rename")
	base := "/office/access/preview/view/articles/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	c.Get(base + "/articles").AssertOK().AssertPropMissing("recordActions").
		AssertPropMissing("rows.0.recordActions").AssertPropMissing("rows.0.rowActions")
	c.PostJSON(base+"/articles/1/actions/rename", map[string]string{"revision": "1"}).
		AssertStatus(http.StatusForbidden)
	c.PostJSON(base+"/articles/1/actions/activate", map[string]any{"revision": "1", "confirmed": true}).
		AssertStatus(http.StatusForbidden)
	if a.calls != 0 {
		t.Fatal("role preview reached an action")
	}
}

func TestRecordActionLoadMore(t *testing.T) {
	a := &articleActions{}
	def := a.definition()
	def.Pagination.Style = datagrid.LoadMore
	c := articleClient(t, flint.Model(def, a.options()))
	seedActionArticles(t, c)
	c.Get(articlesPath).AssertOK().AssertProp("gridScroll.data.0.recordActions.0.description.key", "activate").
		AssertPropMissing("gridScroll.data.1.recordActions.0.description").AssertPropMissing("recordActions.0.bulkUrl")
}
