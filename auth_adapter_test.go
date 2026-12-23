package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type abilityUser struct {
	ID      string
	CanView bool
	CanEdit bool
	Hidden  bool
}

func (u abilityUser) AuthIdentifier() string  { return u.ID }
func (abilityUser) AuthPassword() string      { return "" }
func (abilityUser) AuthRememberToken() string { return "" }

type abilityRecord struct {
	ID       int64
	Title    string
	Secret   bool
	Revision int64
}

func TestAuthorizeAbilityAndModelPolicy(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "auth-adapter.sqlite")

	viewReport := func(_ context.Context, u *abilityUser) error {
		if u.Hidden {
			return auth.DenyAsNotFound()
		}
		return auth.Allow(u.CanView)
	}

	policy := flint.ModelPolicy[abilityUser, abilityRecord]{
		List: func() auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error {
				return auth.Allow(u.CanView)
			}
		},
		Create: func() auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error {
				return auth.Allow(u.CanEdit)
			}
		},
		Update: func(row *abilityRecord) auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error {
				if row.Secret && !u.CanEdit {
					return auth.DenyAsNotFound()
				}
				return auth.Allow(u.CanEdit)
			}
		},
		// Delete intentionally nil -> must fail closed with 403!
	}

	mod := flint.Module{
		ID: "example.abilities",
		Routes: []flint.Route{
			{
				Method:    http.MethodGet,
				Path:      "/report",
				Authorize: flint.AuthorizeAbility[abilityUser](viewReport),
				Handler:   func(*web.Request) *web.Response { return web.JSON(map[string]bool{"ok": true}) },
			},
			{
				Method:    http.MethodGet,
				Path:      "/nil-ability",
				Authorize: flint.AuthorizeAbility[abilityUser, auth.Ability[abilityUser]](nil),
				Handler:   func(*web.Request) *web.Response { return web.JSON(map[string]bool{"ok": true}) },
			},
		},
	}

	reg := flint.Model(flint.Resource[abilityRecord]{
		Key:         "notes",
		Title:       "Notes",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
		},

		Scope:         func(_ context.Context, q *model.Builder[abilityRecord]) *model.Builder[abilityRecord] { return q },
		Authorize:     flint.AuthorizeModel[abilityUser, abilityRecord](policy),
		AuthorizeEdit: func(context.Context, abilityRecord) error { return nil },
		Actions: []flint.RecordAction[abilityRecord]{
			flint.Action[abilityRecord]("rename", "Rename").
				Authorize(func(context.Context, abilityRecord) error { return nil }).
				Writes("title").Handle(func(context.Context, abilityRecord) (map[string]any, error) {
				return map[string]any{"title": "Renamed"}, nil
			}),
		},
	},
	)

	cfg := panelConfig()
	cfg.Authorize = func(context.Context, flint.Principal) error { return nil }
	panel := flint.New(cfg, flint.CRUD(reg), mod)

	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))

	if err := schema.Create(client.Context(), "ability_records", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.Boolean("secret")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}
	publicRow := abilityRecord{Title: "Public", Secret: false, Revision: 1}
	secretRow := abilityRecord{Title: "Secret", Secret: true, Revision: 1}
	if err := model.Create(client.Context(), &publicRow); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &secretRow); err != nil {
		t.Fatal(err)
	}

	viewer := abilityUser{ID: "1", CanView: true, CanEdit: false}
	editor := abilityUser{ID: "2", CanView: true, CanEdit: true}
	denied := abilityUser{ID: "3", CanView: false, CanEdit: false}
	hidden := abilityUser{ID: "4", CanView: false, Hidden: true}

	// Route AuthorizeAbility checks: 200, 403, 404, nil -> fail-closed 403.
	client.ActingAs(&viewer).GetJSON("/admin/report").AssertOK().AssertJSONPath("ok", true)
	client.ActingAs(&denied).GetJSON("/admin/report").AssertStatus(http.StatusForbidden)
	client.ActingAs(&hidden).GetJSON("/admin/report").AssertStatus(http.StatusNotFound)
	client.ActingAs(&editor).GetJSON("/admin/nil-ability").AssertStatus(http.StatusForbidden)

	// ModelPolicy checks via AuthorizeModel.
	client.ActingAs(&denied).GetJSON("/admin/notes").AssertStatus(http.StatusForbidden)
	client.ActingAs(&viewer).Get("/admin/notes").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertProp("total", 2).AssertPropMissing("recordActions").
		AssertPropMissing("rows.0.recordActions").AssertPropMissing("rows.1.recordActions")
	client.ActingAs(&editor).Get("/admin/notes").AssertOK().AssertProp("recordActions.0.key", "rename")

	// Viewer cannot create (403); editor can create (200/201/redirect).
	createPayload := map[string]any{"values": map[string]json.RawMessage{"title": json.RawMessage(`"New"`)}}
	client.ActingAs(&viewer).PostJSON("/admin/notes", createPayload).AssertStatus(http.StatusForbidden)
	client.ActingAs(&editor).PostJSON("/admin/notes", createPayload).AssertOK()

	// Update on secret row returns DenyAsNotFound() -> 404 for viewer; normal row -> 403.
	patch := map[string]any{
		"revision": "1",
		"values":   map[string]json.RawMessage{"title": json.RawMessage(`"Changed"`)},
	}
	client.ActingAs(&viewer).PatchJSON("/admin/notes/1", patch).AssertStatus(http.StatusForbidden)
	client.ActingAs(&viewer).PatchJSON("/admin/notes/2", patch).AssertStatus(http.StatusNotFound)
	client.ActingAs(&editor).PatchJSON("/admin/notes/2", patch).AssertOK()

	// Unconfigured Delete method on ModelPolicy fails closed with 403 even for editor.
	client.ActingAs(&editor).DeleteJSON("/admin/notes/1", map[string]string{"revision": "1"}).AssertStatus(http.StatusForbidden)

	// Direct unit check for nil row pointer on record-level op.
	direct := flint.AuthorizeModel[abilityUser, abilityRecord](policy)
	if err := direct(client.Context(), resource.Update, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("nil row Update error = %v, want ErrForbidden", err)
	}
}

func TestModelPolicyOperationDispatch(t *testing.T) {
	user := &abilityUser{ID: "operator", CanEdit: true}
	ctx := flint.WithPrincipal(auth.WithUser(t.Context(), user), flint.Principal{Namespace: "staff", Subject: user.ID})
	row := &abilityRecord{ID: 12}
	allow := func() auth.Ability[abilityUser] {
		return func(_ context.Context, actor *abilityUser) error {
			return auth.Allow(actor != nil && actor.ID == user.ID)
		}
	}
	policy := flint.ModelPolicy[abilityUser, abilityRecord]{
		Import: allow,
		Export: func() auth.Ability[abilityUser] {
			return func(context.Context, *abilityUser) error { return auth.DenyAsNotFound() }
		},
		Delete: func(r *abilityRecord) auth.Ability[abilityUser] {
			return func(context.Context, *abilityUser) error { return auth.Allow(r.ID == row.ID) }
		},
		Restore: func(*abilityRecord) auth.Ability[abilityUser] {
			return func(context.Context, *abilityUser) error { return auth.Allow(false) }
		},
	}
	for _, tc := range []struct {
		op      resource.Operation
		row     *abilityRecord
		want    error
		resolve bool
	}{
		{resource.Import, nil, nil, true},
		{resource.Export, nil, resource.ErrNotFound, true},
		{resource.Delete, row, nil, true},
		{resource.Restore, row, resource.ErrForbidden, true},
		{resource.Delete, nil, resource.ErrForbidden, false},
		{resource.Restore, nil, resource.ErrForbidden, false},
		{resource.List, nil, resource.ErrForbidden, false},
		{"unknown", row, resource.ErrForbidden, false},
	} {
		for _, active := range []bool{true, false} {
			rules, want := policy, tc.want
			if !active {
				rules = flint.ModelPolicy[abilityUser, abilityRecord]{}
				want = resource.ErrForbidden
			}
			calls := 0
			resolve := func(context.Context, flint.Principal) (*abilityUser, error) {
				calls++
				return user, nil
			}
			direct := flint.AuthorizeModel(rules)(ctx, tc.op, tc.row)
			byPrincipal := flint.AuthorizeModelFor(rules, resolve)(ctx, tc.op, tc.row)
			wantCalls := 0
			if active && tc.resolve {
				wantCalls = 1
			}
			if !errors.Is(direct, want) || !errors.Is(byPrincipal, want) || calls != wantCalls {
				t.Errorf("op %v, row %v, active %v: guard %v, principal %v, calls %d, want %v",
					tc.op, tc.row, active, direct, byPrincipal, calls, want)
			}
		}
	}
}

func TestAuthorizeRBACOperationRules(t *testing.T) {
	t.Parallel()

	actor := flint.Principal{Namespace: "staff", Subject: "rbac-rule-actor"}
	source := &accessFixtureSource{snapshot: access.Snapshot{
		Generation: 1,
		Members:    []flint.Principal{actor},
		Roles: []access.Role{{
			ID:          "editor",
			Name:        "Editor",
			Permissions: []string{flint.ResourcePermission("notes", resource.Update)},
		}},
		Assignments: []access.Assignment{{Principal: actor, RoleID: "editor"}},
	}}

	var probeErr error
	panel := flint.New(flint.Config{
		ClientFS:         testClient(9),
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
	}, access.Module(access.Config{
		Headless:    true,
		Source:      source,
		Permissions: []string{flint.ResourcePermission("notes", resource.Update)},
	}), flint.Module{
		ID: "rbac.rules.probe",
		Routes: []flint.Route{
			flint.Get("/probe", func(r *web.Request) *web.Response {
				probeErr = checkAuthorizeRBACRules(r.Context(), t.Context())
				return web.JSON(map[string]bool{"ok": true})
			}),
		},
	})
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rbacrule_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	client.GetJSON("/admin/probe").AssertOK()
	if probeErr != nil {
		t.Fatal(probeErr)
	}
}

func checkAuthorizeRBACRules(ctx, unauthenticatedCtx context.Context) error {
	secretRow := &abilityRecord{ID: 1, Secret: true}
	openRow := &abilityRecord{ID: 2, Secret: false}

	denySecret := flint.DenyOperationWhen(resource.Update, func(_ context.Context, row abilityRecord) bool {
		return row.Secret
	})
	allowOpen := flint.AllowOperationWhen(resource.Update, func(_ context.Context, row abilityRecord) bool {
		return !row.Secret
	})
	denyNilPred := flint.DenyOperationWhen[abilityRecord](resource.Update, nil)
	allowNilPred := flint.AllowOperationWhen[abilityRecord](resource.Update, nil)

	// Missing principal and unknown operation fail closed.
	base := flint.AuthorizeRBAC[abilityRecord]("notes")
	if err := base(unauthenticatedCtx, resource.Update, openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("missing principal did not return ErrForbidden")
	}
	if err := base(ctx, resource.Operation("unknown"), openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("unknown operation did not return ErrForbidden")
	}
	if err := base(ctx, resource.Delete, openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("ungranted permission did not return ErrForbidden")
	}

	// Nil rule in rules slice fails closed.
	withNilRule := flint.AuthorizeRBAC[abilityRecord]("notes", nil)
	if err := withNilRule(ctx, resource.Update, openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("nil rule did not return ErrForbidden")
	}

	// DenyOperationWhen & AllowOperationWhen: nil row and non-matching op pass through.
	if err := denySecret(ctx, resource.Delete, secretRow); err != nil {
		return err
	}
	if err := denySecret(ctx, resource.Update, nil); err != nil {
		return err
	}
	if err := allowOpen(ctx, resource.Delete, secretRow); err != nil {
		return err
	}
	if err := allowOpen(ctx, resource.Update, nil); err != nil {
		return err
	}

	// Nil predicates fail closed on matching op + row.
	if err := denyNilPred(ctx, resource.Update, openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("DenyOperationWhen nil predicate did not return ErrForbidden")
	}
	if err := allowNilPred(ctx, resource.Update, openRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("AllowOperationWhen nil predicate did not return ErrForbidden")
	}

	// Combined RBAC + narrowing rules: secret row denied, open row permitted.
	guarded := flint.AuthorizeRBAC("notes", denySecret, allowOpen)
	if err := guarded(ctx, resource.Update, secretRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("secret row with DenyOperationWhen did not return ErrForbidden")
	}
	if err := guarded(ctx, resource.Update, openRow); err != nil {
		return err
	}

	allowOnly := flint.AuthorizeRBAC("notes", allowOpen)
	if err := allowOnly(ctx, resource.Update, secretRow); !errors.Is(err, resource.ErrForbidden) {
		return errors.New("secret row with AllowOperationWhen did not return ErrForbidden")
	}
	return nil
}

func TestModelPolicyViewAnyViewForceDeleteAndAuthorizeOperations(t *testing.T) {
	t.Parallel()
	user := &abilityUser{ID: "u1", CanView: true, CanEdit: true}
	principal := flint.Principal{Namespace: "staff", Subject: "u1"}
	ctx := flint.WithPrincipal(auth.WithUser(t.Context(), user), principal)
	pub := &abilityRecord{ID: 1, Secret: false}
	sec := &abilityRecord{ID: 2, Secret: true}

	policy := flint.ModelPolicy[abilityUser, abilityRecord]{
		ViewAny: func() auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error { return auth.Allow(u.CanView) }
		},
		View: func(r *abilityRecord) auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error { return auth.Allow(u.CanView && !r.Secret) }
		},
		ForceDelete: func(r *abilityRecord) auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error { return auth.Allow(u.CanEdit && !r.Secret) }
		},
	}
	check := flint.AuthorizeModel(policy)
	if err := check(ctx, resource.List, nil); err != nil {
		t.Fatalf("ViewAny denied: %v", err)
	}
	if err := check(ctx, resource.List, pub); err != nil {
		t.Fatalf("View(pub) denied: %v", err)
	}
	if err := check(ctx, resource.List, sec); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("View(sec) = %v, want ErrForbidden", err)
	}
	if err := check(ctx, resource.ForceDelete, pub); err != nil {
		t.Fatalf("ForceDelete(pub) denied: %v", err)
	}
	if err := check(ctx, resource.ForceDelete, sec); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("ForceDelete(sec) = %v, want ErrForbidden", err)
	}
	if err := check(ctx, resource.ForceDelete, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("ForceDelete(nil) = %v, want ErrForbidden", err)
	}

	// AuthorizeOperations fails closed on missing principal, unlisted op, and failing rule.
	authOps := flint.AuthorizeOperations(
		[]resource.Operation{resource.List, resource.Update},
		flint.DenyOperationWhen(resource.Update, func(_ context.Context, r abilityRecord) bool { return r.Secret }),
	)
	if err := authOps(t.Context(), resource.List, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("AuthorizeOperations without principal = %v, want ErrForbidden", err)
	}
	if err := authOps(ctx, resource.Delete, pub); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("AuthorizeOperations unlisted op = %v, want ErrForbidden", err)
	}
	if err := authOps(ctx, resource.List, nil); err != nil {
		t.Fatalf("AuthorizeOperations List denied: %v", err)
	}
	if err := authOps(ctx, resource.Update, pub); err != nil {
		t.Fatalf("AuthorizeOperations Update(pub) denied: %v", err)
	}
	if err := authOps(ctx, resource.Update, sec); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("AuthorizeOperations Update(sec) = %v, want ErrForbidden", err)
	}
}
