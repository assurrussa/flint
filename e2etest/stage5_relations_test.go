package e2etest_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type s5Project struct {
	ID       int64       `db:"id,pk"`
	Name     string      `db:"name"`
	Revision int64       `db:"revision"`
	Members  []s5Member  `model:"belongs_to_many,table=s5_project_members,parent_column=project_id,related_column=member_id"`
	Badges   []s5Badge   `model:"belongs_to_many"`
	OwnerID  *int64      `db:"owner_id"`
	Owner    *s5Category `model:"belongs_to,foreign_key=owner_id"`
}

func (s5Project) TableName() string { return "s5_projects" }

type s5Member struct {
	ID   int64  `db:"id,pk"`
	Name string `db:"name"`
}

func (s5Member) TableName() string { return "s5_members" }

type s5Badge struct {
	ID   int64  `db:"id,pk"`
	Name string `db:"name"`
}

func (s5Badge) TableName() string { return "s5_badges" }

type s5Category struct {
	ID       int64  `db:"id,pk"`
	Name     string `db:"name"`
	Slug     string `db:"slug"`
	Revision int64  `db:"revision"`
}

func (s5Category) TableName() string { return "s5_categories" }

func seedStage5Tables(t *testing.T, ctx context.Context) {
	t.Helper()
	tables := map[string]func(*schema.Blueprint){
		"s5_categories": func(b *schema.Blueprint) {
			b.ID()
			b.String("name")
			b.String("slug").Default("")
			b.BigInteger("revision").Default(1)
		},
		"s5_members": func(b *schema.Blueprint) {
			b.ID()
			b.String("name")
		},
		"s5_badges": func(b *schema.Blueprint) {
			b.ID()
			b.String("name")
		},
		"s5_projects": func(b *schema.Blueprint) {
			b.ID()
			b.String("name")
			b.BigInteger("revision").Default(1)
			b.BigInteger("owner_id").Nullable()
		},
		"s5_project_members": func(b *schema.Blueprint) {
			b.BigInteger("project_id")
			b.BigInteger("member_id")
			b.String("role").Default("viewer")
			b.String("expires_at").Nullable()
			b.BigInteger("weight").Default(1)
			b.Unique("project_id", "member_id")
		},
		"s5_badge_s5_project": func(b *schema.Blueprint) {
			b.BigInteger("s5_project_id")
			b.BigInteger("s5_badge_id")
			b.String("note").Default("")
			b.Unique("s5_project_id", "s5_badge_id")
		},
	}
	for name, build := range tables {
		if err := schema.Create(ctx, name, build); err != nil {
			t.Fatalf("create table %s: %v", name, err)
		}
	}
}

func TestStage5BelongsToManyPivotFields(t *testing.T) {
	t.Parallel()

	cfg := panelConfig()
	cfg.Client, cfg.ClientFS, cfg.BasePath = flint.React, nil, "/panel"
	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return who(subject), subject != "", nil
	}

	roles := []resource.Choice{
		{Value: "lead", Label: "Lead"},
		{Value: "editor", Label: "Editor"},
		{Value: "viewer", Label: "Viewer"},
	}

	hideWeight := false
	projectsReg := flint.Model(flint.Resource[s5Project]{
		Key:         "projects",
		Title:       "Projects",
		Concurrency: flint.SnapshotConcurrency(),
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
		Scope:     func(_ context.Context, q *model.Builder[s5Project]) *model.Builder[s5Project] { return q },
		Authorize: func(context.Context, resource.Operation, *s5Project) error { return nil },
		AuthorizeFields: func(context.Context) (resource.FieldPolicy, error) {
			if hideWeight {
				return resource.AllFields().Hide("members.weight"), nil
			}
			return resource.AllFields(), nil
		},
		Relations: []flint.Relation[s5Project]{
			flint.BelongsToMany[s5Project](
				"members", "Members", "members",
				func(_ context.Context, q *model.Builder[s5Member]) *model.Builder[s5Member] {
					return q.WhereGt("id", 0)
				},
				func(m s5Member) string { return m.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, s5Project, s5Member) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Member) error { return nil }).
				PivotFields(
					fields.Select("role", "Role", roles, fields.Editable(), fields.Required()),
					fields.Date("expires_at", "Expires", fields.Editable(), fields.Nullable()),
					fields.Integer("weight", "Weight", fields.Editable()),
				).Build(),
			flint.BelongsToMany[s5Project](
				"badges", "Badges", "badges",
				func(_ context.Context, q *model.Builder[s5Badge]) *model.Builder[s5Badge] { return q.WhereGt("id", 0) },
				func(b s5Badge) string { return b.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, s5Project, s5Badge) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Badge) error { return nil }).
				PivotFields(
					fields.Text("note", "Note", fields.Editable()),
				).Build(),
		},
	})

	panel := flint.New(cfg, flint.CRUD(projectsReg))
	opts := appearanceAppOptions(t, panel, "s5_pivot_")
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	seedStage5Tables(t, app.Context())

	alice := s5Member{Name: "Alice"}
	bob := s5Member{Name: "Bob"}
	gold := s5Badge{Name: "Gold"}
	for _, fn := range []func() error{
		func() error { return model.Create(app.Context(), &alice) },
		func() error { return model.Create(app.Context(), &bob) },
		func() error { return model.Create(app.Context(), &gold) },
	} {
		if err := fn(); err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}

	compiled := panel.Records()
	_ = compiled

	// Compile directly to exercise full Create / Form / Pivot-only Update / Validation / Snapshot / Policy.
	store, err := laravelmodel.Compile(resource.Definition[s5Project]{
		Key:         "projects",
		Title:       "Projects",
		Concurrency: flint.SnapshotConcurrency(),
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
	}, laravelmodel.Options[s5Project]{
		Scope:     func(_ context.Context, q *model.Builder[s5Project]) *model.Builder[s5Project] { return q },
		Authorize: func(context.Context, resource.Operation, *s5Project) error { return nil },
		AuthorizeFields: func(context.Context) (resource.FieldPolicy, error) {
			if hideWeight {
				return resource.AllFields().Hide("members.weight"), nil
			}
			return resource.AllFields(), nil
		},
		Relations: []laravelmodel.Relation[s5Project]{
			laravelmodel.BelongsToMany[s5Project](
				"members", "Members", "members",
				func(_ context.Context, q *model.Builder[s5Member]) *model.Builder[s5Member] {
					return q.WhereGt("id", 0)
				},
				func(m s5Member) string { return m.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, s5Project, s5Member) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Member) error { return nil }).
				PivotFields(
					fields.Select("role", "Role", roles, fields.Editable(), fields.Required()),
					fields.Date("expires_at", "Expires", fields.Editable(), fields.Nullable()),
					fields.Integer("weight", "Weight", fields.Editable()),
				).Build(),
			laravelmodel.BelongsToMany[s5Project](
				"badges", "Badges", "badges",
				func(_ context.Context, q *model.Builder[s5Badge]) *model.Builder[s5Badge] { return q.WhereGt("id", 0) },
				func(b s5Badge) string { return b.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, s5Project, s5Badge) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Badge) error { return nil }).
				PivotFields(
					fields.Text("note", "Note", fields.Editable()),
				).Build(),
		},
	})
	if err != nil {
		t.Fatalf("compile store: %v", err)
	}

	ctx := app.Context()
	aliceID := strconv.FormatInt(alice.ID, 10)
	bobID := strconv.FormatInt(bob.ID, 10)
	goldID := strconv.FormatInt(gold.ID, 10)

	// 1. Missing required pivot field on attach fails validation.
	missingPivot := rawMutation(t, map[string]any{
		"name":    "Alpha",
		"members": []string{aliceID},
	})
	if _, err := store.Create(ctx, missingPivot); err == nil {
		t.Fatal("expected validation error for missing required pivot field role")
	}

	// 2. Create with explicit tag join table (members) and default join table (badges).
	createMut := rawMutation(t, map[string]any{
		"name":    "Alpha",
		"members": []string{aliceID},
		"badges":  []string{goldID},
	})
	createMut.PivotValues = map[string]map[string]map[string]json.RawMessage{
		"members": {
			aliceID: {
				"role":       json.RawMessage(`"lead"`),
				"expires_at": json.RawMessage(`"2027-01-15"`),
				"weight":     json.RawMessage(`"5"`),
			},
		},
		"badges": {
			goldID: {
				"note": json.RawMessage(`"founding"`),
			},
		},
	}
	created, err := store.Create(ctx, createMut)
	if err != nil {
		t.Fatalf("create with pivot: %v", err)
	}

	// 3. Edit form loads PivotValues and select Choices for pivot fields.
	editRec, err := store.Form(ctx, created.ID, resource.Update)
	if err != nil {
		t.Fatalf("edit form: %v", err)
	}
	if got := editRec.PivotValues["members"][aliceID]["role"]; got != "lead" {
		t.Fatalf("expected pivot role lead, got %#v", got)
	}
	if got := editRec.PivotValues["members"][aliceID]["expires_at"]; got != "2027-01-15" {
		t.Fatalf("expected pivot expires_at 2027-01-15, got %#v", got)
	}
	if got := editRec.PivotValues["members"][aliceID]["weight"]; got != "5" {
		t.Fatalf("expected pivot weight 5, got %#v", got)
	}
	if got := editRec.PivotValues["badges"][goldID]["note"]; got != "founding" {
		t.Fatalf("expected default join table pivot note founding, got %#v", got)
	}
	if len(editRec.Choices["members.role"]) != 3 {
		t.Fatalf("expected 3 choices for members.role, got %d", len(editRec.Choices["members.role"]))
	}

	// 4. Pivot-only update (identical member IDs, changed pivot role) must persist!
	staleSnapshot := editRec.Snapshot
	pivotOnly := resource.Mutation{
		Snapshot: editRec.Snapshot,
		Values:   map[string]json.RawMessage{},
		PivotValues: map[string]map[string]map[string]json.RawMessage{
			"members": {
				aliceID: {
					"role":       json.RawMessage(`"editor"`),
					"expires_at": json.RawMessage(`null`),
				},
			},
		},
	}
	updated, err := store.UpdateWithOutcome(ctx, created.ID, pivotOnly)
	if err != nil {
		t.Fatalf("pivot-only update: %v", err)
	}
	if !updated.Changed {
		t.Fatal("expected pivot-only update to report Changed=true")
	}
	reloaded, err := store.Form(ctx, created.ID, resource.Update)
	if err != nil {
		t.Fatalf("reload form: %v", err)
	}
	if got := reloaded.PivotValues["members"][aliceID]["role"]; got != "editor" {
		t.Fatalf("expected updated pivot role editor, got %#v", got)
	}
	if got := reloaded.PivotValues["members"][aliceID]["expires_at"]; got != nil {
		t.Fatalf("expected cleared pivot expires_at nil, got %#v", got)
	}

	// 5. Stale snapshot after pivot change produces ConflictError.
	var conflict *resource.ConflictError
	_, err = store.UpdateWithOutcome(ctx, created.ID, resource.Mutation{
		Snapshot: staleSnapshot,
		Values:   map[string]json.RawMessage{"name": json.RawMessage(`"Beta"`)},
	})
	if !errors.As(err, &conflict) {
		t.Fatalf("expected ConflictError on stale pivot snapshot, got %v", err)
	}

	// 6. Field policy hides and blocks writing hidden pivot field.
	hideWeight = true
	scopedRec, err := store.Form(ctx, created.ID, resource.Update)
	if err != nil {
		t.Fatalf("scoped form: %v", err)
	}
	if _, leaked := scopedRec.PivotValues["members"][aliceID]["weight"]; leaked {
		t.Fatalf("expected hidden pivot field weight to be omitted, got %#v", scopedRec.PivotValues["members"][aliceID])
	}
	_, err = store.UpdateWithOutcome(ctx, created.ID, resource.Mutation{
		Snapshot: scopedRec.Snapshot,
		Values:   map[string]json.RawMessage{"members": json.RawMessage(`["` + aliceID + `","` + bobID + `"]`)},
		PivotValues: map[string]map[string]map[string]json.RawMessage{
			"members": {
				bobID: {
					"role":   json.RawMessage(`"viewer"`),
					"weight": json.RawMessage(`"9"`),
				},
			},
		},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when writing hidden pivot field, got %v", err)
	}
}

func TestStage5RelationManagerPivotAndBelongsToQuickCreate(t *testing.T) {
	t.Parallel()

	cfg := panelConfig()
	cfg.Client, cfg.ClientFS, cfg.BasePath = flint.React, nil, "/panel"
	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	owner := who("owner")
	viewer := who("viewer")
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return who(subject), subject != "", nil
	}

	accessCfg := access.Config{
		RefreshInterval: time.Hour,
		Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1,
			Members:    []flint.Principal{owner, viewer},
			Superusers: []flint.Principal{owner},
			Assignments: []access.Assignment{
				{Principal: viewer, RoleID: "viewer"},
			},
			Roles: []access.Role{
				{
					ID: "viewer", Name: "Viewer",
					Permissions: []string{
						flint.ResourcePermission("projects", resource.List),
						flint.ResourcePermission("projects", resource.Create),
						flint.ResourcePermission("projects", resource.Update),
						flint.ResourcePermission("categories", resource.List),
						flint.ResourcePermission("members", resource.List),
					},
				},
			},
		}},
	}

	roles := []resource.Choice{
		{Value: "lead", Label: "Lead"},
		{Value: "member", Label: "Member"},
	}

	categoriesReg := flint.Model(flint.Resource[s5Category]{
		Key:         "categories",
		Title:       "Categories",
		Concurrency: flint.Revision("revision"),
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Text("slug", "Slug", fields.Editable()),
		},
		Scope:     func(_ context.Context, q *model.Builder[s5Category]) *model.Builder[s5Category] { return q },
		Authorize: flint.AuthorizeRBAC[s5Category]("categories"),
	})

	membersReg := flint.Model(flint.Resource[s5Member]{
		Key:         "members",
		Title:       "Members",
		Concurrency: flint.LastWriteWins(),
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
		Scope:     func(_ context.Context, q *model.Builder[s5Member]) *model.Builder[s5Member] { return q },
		Authorize: flint.AuthorizeRBAC[s5Member]("members"),
	})

	projectsReg := flint.Model(flint.Resource[s5Project]{
		Key:         "projects",
		Title:       "Projects",
		Concurrency: flint.Revision("revision"),
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
		},
		Scope:     func(_ context.Context, q *model.Builder[s5Project]) *model.Builder[s5Project] { return q },
		Authorize: flint.AuthorizeRBAC[s5Project]("projects"),
		Relations: []flint.Relation[s5Project]{
			flint.BelongsTo[s5Project](
				"owner", "Category", "owner",
				func(_ context.Context, q *model.Builder[s5Category]) *model.Builder[s5Category] {
					return q.WhereGt("id", 0)
				},
				func(c s5Category) string { return c.Name },
				fields.Editable(), fields.Nullable(),
			).WithQuickCreate("categories", "name"),
		},
		RelationManagers: []flint.RelationManager[s5Project]{
			flint.Related[s5Project, s5Member]("members", "members").
				AllowAttach(func(context.Context, s5Project, s5Member) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Member) error { return nil }).
				PivotFields(
					fields.Select("role", "Role", roles, fields.Editable(), fields.Required()),
					fields.Integer("weight", "Weight", fields.Editable()),
				),
		},
	})

	panel := flint.New(
		cfg,
		access.Module(accessCfg),
		flint.RolePreview(),
		flint.CRUD(categoriesReg, membersReg, projectsReg),
	)
	opts := appearanceAppOptions(t, panel, "s5_http_")
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	seedStage5Tables(t, app.Context())

	proj := s5Project{Name: "Core", Revision: 1}
	alice := s5Member{Name: "Alice"}
	if err := model.Create(app.Context(), &proj); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if err := model.Create(app.Context(), &alice); err != nil {
		t.Fatalf("seed member: %v", err)
	}

	projID := strconv.FormatInt(proj.ID, 10)
	aliceID := strconv.FormatInt(alice.ID, 10)

	ownerClient := app.WithHeader("X-Test-Subject", "owner")
	viewerClient := app.WithHeader("X-Test-Subject", "viewer")

	// 1. Owner sees quickCreateForms.owner on createForm; viewer (lacking categories.create) does NOT.
	ownerClient.Get("/panel/projects/create").AssertOK().
		AssertProp("quickCreateForms.owner.resource", "categories").
		AssertProp("quickCreateForms.owner.submitUrl", "/panel/projects/quick-create/owner")

	viewerClient.Get("/panel/projects/create").AssertOK().
		AssertPropMissing("quickCreateForms")

	// 2. Owner can POST /panel/projects/quick-create/owner and get 201 { id, label }.
	csrfToken := panelCSRFToken(t, ownerClient, "/panel/projects/create")
	qcResp := ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PostJSON("/panel/projects/quick-create/owner", map[string]any{
			"values": map[string]any{"name": "Platform"},
		})
	qcResp.AssertStatus(http.StatusCreated)
	var qcBody struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal([]byte(qcResp.Body), &qcBody); err != nil {
		t.Fatalf("decode quick create response: %v", err)
	}
	if qcBody.ID == "" || qcBody.Label != "Platform" {
		t.Fatalf("unexpected quick create body: %+v", qcBody)
	}

	// 2b. Quick-create rejects fields outside the allowlist ("slug" is not in WithQuickCreate("categories", "name")).
	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PostJSON("/panel/projects/quick-create/owner", map[string]any{
			"values": map[string]any{"name": "Platform2", "slug": "injected"},
		}).AssertStatus(http.StatusUnprocessableEntity)

	// 2c. Edit form emits ?parent=<id> in quickCreateForms.owner.submitUrl and POST succeeds.
	ownerClient.Get("/panel/projects/"+projID+"/edit").AssertOK().
		AssertProp("quickCreateForms.owner.submitUrl", "/panel/projects/quick-create/owner?parent="+projID)
	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PostJSON("/panel/projects/quick-create/owner?parent="+projID, map[string]any{
			"values": map[string]any{"name": "EditFormCat"},
		}).AssertStatus(http.StatusCreated)

	// 3. Viewer cannot POST quick-create (403).
	viewerCSRF := panelCSRFToken(t, viewerClient, "/panel/projects/create")
	viewerClient.
		WithHeader("X-CSRF-TOKEN", viewerCSRF).
		PostJSON("/panel/projects/quick-create/owner", map[string]any{
			"values": map[string]any{"name": "Denied"},
		}).AssertStatus(http.StatusForbidden)

	// 4. RelationManager: tabs expose pivotFields & pivotChoices; attach with pivot & update pivot work.
	tabsResp := ownerClient.Get("/panel/projects/" + projID + "/relations")
	tabsResp.AssertOK()
	if !strings.Contains(tabsResp.Body, `"pivotFields"`) || !strings.Contains(tabsResp.Body, `"pivotChoices"`) {
		t.Fatalf("expected pivotFields and pivotChoices in relation tabs: %s", tabsResp.Body)
	}

	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PostJSON("/panel/projects/"+projID+"/relations/members/attach", map[string]any{
			"ids":   []string{aliceID},
			"pivot": map[string]any{"role": "lead", "weight": "7"},
		}).AssertOK()

	listResp := ownerClient.Get("/panel/projects/" + projID + "/relations/members")
	listResp.AssertOK()
	if !strings.Contains(listResp.Body, `"role":"lead"`) || !strings.Contains(listResp.Body, `"weight":"7"`) ||
		!strings.Contains(listResp.Body, `"pivotUrl"`) {
		t.Fatalf("expected pivot values and pivotUrl in relation list: %s", listResp.Body)
	}

	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PatchJSON("/panel/projects/"+projID+"/relations/members/records/"+aliceID+"/pivot", map[string]any{
			"pivot": map[string]any{"role": "member", "weight": "3"},
		}).AssertOK()

	listAfter := ownerClient.Get("/panel/projects/" + projID + "/relations/members")
	listAfter.AssertOK()
	if !strings.Contains(listAfter.Body, `"role":"member"`) || !strings.Contains(listAfter.Body, `"weight":"3"`) {
		t.Fatalf("expected updated pivot values in relation list: %s", listAfter.Body)
	}

	// 5. RolePreview strictly hides QuickCreate and PivotURL and returns 403 on mutations.
	previewRoot := "/panel/access/preview/view/viewer/" + base64.RawURLEncoding.EncodeToString([]byte("/panel/projects"))

	ownerClient.Get(previewRoot + "/projects/create").AssertOK().
		AssertPropMissing("quickCreateForms")

	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PostJSON(previewRoot+"/projects/quick-create/owner", map[string]any{
			"values": map[string]any{"name": "PreviewBlocked"},
		}).AssertStatus(http.StatusForbidden)

	previewList := ownerClient.Get(previewRoot + "/projects/" + projID + "/relations/members")
	previewList.AssertOK()
	if strings.Contains(previewList.Body, `"pivotUrl"`) {
		t.Fatalf("expected pivotUrl to be withheld in RolePreview: %s", previewList.Body)
	}

	ownerClient.
		WithHeader("X-CSRF-TOKEN", csrfToken).
		PatchJSON(previewRoot+"/projects/"+projID+"/relations/members/records/"+aliceID+"/pivot", map[string]any{
			"pivot": map[string]any{"role": "lead"},
		}).AssertStatus(http.StatusForbidden)
}

func TestStage5ReadOnlyPivotFieldFailClosed(t *testing.T) {
	t.Parallel()

	cfg := panelConfig()
	cfg.Client, cfg.ClientFS, cfg.BasePath = flint.React, nil, "/panel"
	panel := flint.New(cfg)
	opts := appearanceAppOptions(t, panel, "s5_ro_pivot_")
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	seedStage5Tables(t, app.Context())

	alice := s5Member{Name: "Alice"}
	if err := model.Create(app.Context(), &alice); err != nil {
		t.Fatalf("seed alice: %v", err)
	}

	store, err := laravelmodel.Compile(resource.Definition[s5Project]{
		Key:         "projects",
		Title:       "Projects",
		Concurrency: flint.SnapshotConcurrency(),
		Fields:      []flint.Field{fields.Text("name", "Name", fields.Editable(), fields.Required())},
	}, laravelmodel.Options[s5Project]{
		Scope:     func(_ context.Context, q *model.Builder[s5Project]) *model.Builder[s5Project] { return q },
		Authorize: func(context.Context, resource.Operation, *s5Project) error { return nil },
		Relations: []laravelmodel.Relation[s5Project]{
			laravelmodel.BelongsToMany[s5Project](
				"members", "Members", "members",
				func(_ context.Context, q *model.Builder[s5Member]) *model.Builder[s5Member] {
					return q.WhereGt("id", 0)
				},
				func(m s5Member) string { return m.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, s5Project, s5Member) error { return nil }).
				AllowDetach(func(context.Context, s5Project, s5Member) error { return nil }).
				PivotFields(
					fields.Text("role", "Role"), // intentionally read-only (no fields.Editable())
				).Build(),
		},
	})
	if err != nil {
		t.Fatalf("compile store: %v", err)
	}

	aliceID := strconv.FormatInt(alice.ID, 10)
	mut := rawMutation(t, map[string]any{"name": "Locked", "members": []string{aliceID}})
	mut.PivotValues = map[string]map[string]map[string]json.RawMessage{
		"members": {aliceID: {"role": json.RawMessage(`"admin"`)}},
	}
	if _, err := store.Create(app.Context(), mut); err == nil {
		t.Fatal("expected read-only pivot field write to be rejected")
	}
}

func panelCSRFToken(t *testing.T, client *laraveltest.Client, pagePath string) string {
	t.Helper()
	res := client.Get(pagePath)
	res.AssertOK()
	const marker = `name="csrf-token" content="`
	body := res.Body
	idx := strings.Index(body, marker)
	if idx < 0 {
		t.Fatalf("missing csrf-token meta on %s", pagePath)
	}
	rest := body[idx+len(marker):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatalf("unterminated csrf-token meta on %s", pagePath)
	}
	return rest[:end]
}
