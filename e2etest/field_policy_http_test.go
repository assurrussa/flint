package e2etest_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type fpHTTPOrder struct {
	ID       int64
	Customer string
	Note     string
	Cost     int64
	Margin   int64
	Contract string
	Settled  bool
	Revision int64
}

func (fpHTTPOrder) TableName() string { return "fp_http_orders" }

func TestFieldPolicyRolePreviewAndExtensions(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			checkFieldPolicyRolePreview(t, frontend)
		})
	}
}

func checkFieldPolicyRolePreview(t *testing.T, frontend flint.Client) {
	t.Helper()
	cfg := panelConfig()
	cfg.Client, cfg.ClientFS, cfg.BasePath = frontend, nil, "/panel"
	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	owner := who("owner")
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return who(subject), subject != "", nil
	}

	accessCfg := access.Config{
		RefreshInterval: time.Hour,
		Permissions:     []string{"orders.finance"},
		Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1,
			Members:    []flint.Principal{owner},
			Superusers: []flint.Principal{owner},
			Roles: []access.Role{
				{
					ID: "manager", Name: "Manager",
					Permissions: []string{
						flint.ResourcePermission("orders", resource.List),
						flint.ResourcePermission("orders", resource.Update),
					},
				},
			},
		}},
	}

	ordersReg := flint.Model(flint.Resource[fpHTTPOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("customer", "Customer", fields.Editable(), fields.Sortable()),
			fields.Text("note", "Note", fields.Editable()),
			fields.Integer("cost", "Cost", fields.Editable(), fields.Sortable()),
			fields.Integer("margin", "Margin"),
			fields.Boolean("settled", "Settled"),
		},

		Scope:     func(_ context.Context, q *model.Builder[fpHTTPOrder]) *model.Builder[fpHTTPOrder] { return q },
		Authorize: func(context.Context, resource.Operation, *fpHTTPOrder) error { return nil },
		AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
			if flint.Can(ctx, "orders.finance") {
				return resource.AllFields(), nil
			}
			return resource.AllFields().Hide("cost", "margin"), nil
		},
	},
	)

	// Extension narrows margin away even for owner and locks note on settled rows.
	narrowExt := flint.Module{
		ID: "test.orders.narrow",
		ResourcePatches: []flint.ResourcePatch{
			flint.ExtendResource("orders", func(x *flint.ResourceExtension[fpHTTPOrder]) {
				x.NarrowFields = func(context.Context) (resource.FieldPolicy, error) {
					return resource.AllFields().Hide("margin"), nil
				}
				x.NarrowRecordFields = func(_ context.Context, row fpHTTPOrder) (resource.FieldPolicy, error) {
					if row.Settled {
						return resource.AllFields().ReadOnly("note"), nil
					}
					return resource.AllFields(), nil
				}
			}),
		},
	}

	panel := flint.New(cfg, access.Module(accessCfg), flint.RolePreview(), flint.CRUD(ordersReg), narrowExt)
	opts := appearanceAppOptions(t, panel, "fp_preview_")
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	seedFPHTTPOrders(t, app.Context())

	client := app.WithHeader("X-Test-Subject", "owner")

	// Live owner sees cost (via orders.finance), never sees margin (narrowed by extension).
	client.Get("/panel/orders").AssertOK().
		AssertProp("rows.0.values.cost", "1500").
		AssertPropMissing("rows.0.values.margin").
		AssertDontSee("400")
	client.Get("/panel/orders?sort=cost").AssertOK()

	// Settled row #2 locks note via NarrowRecordFields.
	client.PatchJSON("/panel/orders/2", map[string]any{
		"revision": "1", "values": map[string]any{"note": "Blocked"},
	}).AssertStatus(422).AssertJSONPath("errorCodes.note", "field_readonly")

	// Role Preview as "manager" (lacks orders.finance): cost disappears automatically without CRUD inspecting preview state!
	previewRoot := "/panel/access/preview/view/manager/" + base64.RawURLEncoding.EncodeToString([]byte("/panel/orders"))
	client.Get(previewRoot + "/orders").AssertOK().
		AssertPropMissing("rows.0.values.cost").
		AssertPropMissing("rows.0.values.margin").
		AssertDontSee("1500")
	client.Get(previewRoot + "/orders?sort=cost").AssertStatus(400)
	client.PatchJSON(previewRoot+"/orders/1", map[string]any{
		"revision": "1", "values": map[string]any{"note": "Preview write blocked"},
	}).AssertStatus(http.StatusForbidden)

	// Live route remains unaffected.
	client.Get("/panel/orders").AssertOK().AssertProp("rows.0.values.cost", "1500")
}

func TestFieldPolicyPrecognitionAndFiles(t *testing.T) {
	t.Parallel()
	var allowFile atomic.Bool
	var allowCustomer atomic.Bool
	allowFile.Store(true)
	allowCustomer.Store(true)

	cfg := panelConfig()
	cfg.BasePath = "/panel"
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) {
		return flint.Principal{Namespace: "staff", Subject: "op"}, true, nil
	}
	cfg.Authorize = func(context.Context, flint.Principal) error { return nil }

	reg := flint.Model(flint.Resource[fpHTTPOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("customer", "Customer", fields.Editable(), fields.Precognition(rule.Max(20))),
			fields.Text("note", "Note", fields.Editable()),
			fields.File("contract", "Contract", resource.Upload{
				Directory: "contracts", MaxBytes: 4096, MediaTypes: []string{"text/plain"},
			}),
		},

		Scope:     func(_ context.Context, q *model.Builder[fpHTTPOrder]) *model.Builder[fpHTTPOrder] { return q },
		Authorize: func(context.Context, resource.Operation, *fpHTTPOrder) error { return nil },
		AuthorizeFields: func(context.Context) (resource.FieldPolicy, error) {
			p := resource.AllFields()
			if !allowFile.Load() {
				p = p.Hide("contract")
			}
			if !allowCustomer.Load() {
				p = p.ReadOnly("customer")
			}
			return p, nil
		},
	},
	)

	panel := flint.New(cfg, flint.CRUD(reg))
	dsn := "sqlite:" + filepath.Join(t.TempDir(), "fp-files.sqlite")
	uploadDir := t.TempDir()
	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
		Configure: func(c *config.Config, _ *config.Env) {
			c.Filesystems.Disks["local"] = config.LocalDisk{Root: uploadDir}
		},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":   dsn,
		"SESSION_DRIVER": "memory",
	}))
	disk := storage.From(app.Context())
	if err := disk.Put(app.Context(), "contracts/doc.txt", []byte("secret-contract-bytes")); err != nil {
		t.Fatal(err)
	}
	seedFPHTTPOrders(t, app.Context())
	if _, err := db.Exec(app.Context(), "UPDATE fp_http_orders SET contract = 'contracts/doc.txt' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}

	// Precognition succeeds when customer is writable and returns 403 when ReadOnly.
	live := app.WithPrecognition()
	live.PatchJSON("/panel/orders/1?field=customer", map[string]string{"value": "Acme"}).AssertSuccessfulPrecognition()
	allowCustomer.Store(false)
	live.PatchJSON("/panel/orders/1?field=customer", map[string]string{"value": "Acme"}).AssertStatus(http.StatusForbidden)

	// Direct file download works when allowed and returns 403 when hidden.
	app.Get("/panel/orders/1/files/contract").AssertOK().AssertSee("secret-contract-bytes")
	allowFile.Store(false)
	app.Get("/panel/orders/1/files/contract").AssertStatus(http.StatusForbidden).AssertDontSee("secret-contract-bytes")

	// Multipart upload to hidden contract returns 403 BEFORE storing bytes to disk!
	listContracts := func() []string {
		var out []string
		for name, err := range disk.Files(app.Context(), "contracts") {
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, name)
		}
		return out
	}
	beforeFiles := listContracts()
	editPage := app.Get("/panel/orders/1/edit").AssertOK()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("mutation", `{"revision":"1","values":{"note":"keep"}}`); err != nil {
		t.Fatal(err)
	}
	part, err := mw.CreateFormFile("files[contract]", "blocked.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("should-never-hit-disk")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	httpReq := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/panel/orders/1", &body)
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-CSRF-TOKEN", editPage.Request.Session().Token())
	resp := app.Do(httpReq)
	if resp.Status != http.StatusForbidden {
		t.Fatalf("multipart upload to hidden file field status = %d, want 403 (body=%s)", resp.Status, resp.Body)
	}
	afterFiles := listContracts()
	if !slices.Equal(beforeFiles, afterFiles) {
		t.Fatalf("upload wrote bytes before checking field policy: before=%v after=%v", beforeFiles, afterFiles)
	}
}

func TestFieldPolicyMCPReaderEndToEnd(t *testing.T) {
	t.Parallel()
	var financeGranted atomic.Bool
	financeGranted.Store(true)

	spec := mcp.Resource{
		Key: "orders", List: []string{"id", "customer", "cost"}, Detail: []string{"id", "customer", "note", "cost"},
		Summary: []string{"cost"}, Filters: []string{"cost"}, Sorts: []string{"cost"},
		ProposeUpdate: []string{"note", "cost"},
	}
	reg := flint.Model(flint.Resource[fpHTTPOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Integer("id", "ID"),
			fields.Text("customer", "Customer", fields.Editable()),
			fields.Text("note", "Note", fields.Editable()),
			fields.Integer("cost", "Cost", fields.Editable(), fields.Sortable(), fields.Filterable()),
			fields.Boolean("settled", "Settled"),
		},

		Scope:     func(_ context.Context, q *model.Builder[fpHTTPOrder]) *model.Builder[fpHTTPOrder] { return q },
		Authorize: func(context.Context, resource.Operation, *fpHTTPOrder) error { return nil },
		AuthorizeFields: func(context.Context) (resource.FieldPolicy, error) {
			if financeGranted.Load() {
				return resource.AllFields(), nil
			}
			return resource.AllFields().Hide("cost"), nil
		},
		AuthorizeRecordFields: func(_ context.Context, row fpHTTPOrder) (resource.FieldPolicy, error) {
			if row.Settled {
				return resource.AllFields().ReadOnly("cost"), nil
			}
			return resource.AllFields(), nil
		},
		History: history.For[fpHTTPOrder]().
			Fields("customer", "note", "cost").
			AuthorizeView(func(context.Context, fpHTTPOrder) error { return nil }),
	},
	)

	j := audit.New(audit.Config{Prefix: "fp_mcp_audit_", Authorize: func(context.Context, audit.Entry) error { return nil }})
	panel := flint.New(flint.Config{BasePath: "/panel", Journal: j},
		adminauth.Module(),
		access.Module(access.Config{Headless: true}),
		flint.Dashboard(), flint.Settings(), flint.CRUD(reg),
		mcp.Module(mcp.Config{}, testMCPPackage{}, spec))
	opts := appearanceAppOptions(t, panel, bootstrapGuardPrefix)
	opts.Migrations = append(opts.Migrations, j.Migrations()...)
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	seedFPHTTPOrders(t, app.Context())

	bootstrapAdmin(t, app, mcpStaffEmail)
	startInvitationTestAccess(t, app.Context(), panel)
	cookie := signInForInvitation(t, app.Client.WithoutRedirects(), mcpStaffEmail, mcpPassword)
	page := sendAdminCookieRequest(t, app.Client.WithoutRedirects(), http.MethodGet, mcpPath, nil, cookie).AssertOK()

	issueBody := `{"name":"CLI","resources":["orders"],"summary":["orders"],` +
		`"proposeUpdate":["orders"],"current":"` + mcpPassword + `"}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, recoveryOrigin+mcpPath, strings.NewReader(issueBody))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-TOKEN", page.Request.Session().Token())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	issued := app.Client.WithoutRedirects().Do(req).AssertOK()
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(issued.Body), &body); err != nil || body.Token == "" {
		t.Fatalf("issue MCP key: %v, body=%s", err, issued.Body)
	}

	reader, err := ext.MCP(panel).Open(app.Context(), body.Token)
	if err != nil {
		t.Fatal(err)
	}

	// With finance granted: Catalog includes cost, Summary sums cost, ProposeUpdate works on open #1 but fails on settled #2.
	cat, err := reader.Catalog(app.Context())
	if err != nil || len(cat) != 1 || len(cat[0].Summary) != 1 || len(cat[0].ProposeUpdate) != 2 {
		t.Fatalf("Catalog with finance = %+v, %v", cat, err)
	}
	sum, err := reader.Summary(app.Context(), "orders", nil)
	if err != nil || sum.Sums["cost"] != "4000" {
		t.Fatalf("Summary with finance = %+v, %v", sum, err)
	}
	_, err = reader.ProposeUpdate(app.Context(), "orders", "2", map[string]any{"cost": "99"}, "req-settled")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("ProposeUpdate locked cost on settled #2 = %v, want ErrForbidden", err)
	}

	// Revoke finance dynamically -> SAME key immediately loses cost across Catalog, List, Read, Summary, ProposeUpdate!
	financeGranted.Store(false)
	cat, err = reader.Catalog(app.Context())
	if err != nil || len(cat) != 1 {
		t.Fatalf("Catalog without finance = %+v, %v", cat, err)
	}
	if len(cat[0].Summary) != 0 || len(cat[0].Sorts) != 0 || len(cat[0].Filters) != 0 || len(cat[0].ProposeUpdate) != 1 {
		t.Fatalf("Catalog without finance leaked cost: %+v", cat[0])
	}
	listPage, err := reader.List(app.Context(), "orders", resource.Query{})
	if err != nil || len(listPage.Items) != 2 {
		t.Fatalf("List without finance = %+v, %v", listPage, err)
	}
	if _, leaked := listPage.Items[0]["cost"]; leaked {
		t.Fatal("MCP List leaked hidden cost")
	}
	row, err := reader.Read(app.Context(), "orders", "1")
	if err != nil {
		t.Fatal(err)
	}
	if _, leaked := row["cost"]; leaked {
		t.Fatal("MCP Read leaked hidden cost")
	}
	if _, err := reader.Summary(app.Context(), "orders", nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("MCP Summary without finance = %v, want ErrForbidden", err)
	}
	_, err = reader.ProposeUpdate(app.Context(), "orders", "1", map[string]any{"cost": "99"}, "req-hidden")
	if !errors.Is(err, resource.ErrInvalidQuery) && !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("MCP ProposeUpdate hidden cost = %v, want ErrInvalidQuery or ErrForbidden", err)
	}
}

func seedFPHTTPOrders(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, sql := range []string{
		`CREATE TABLE fp_http_orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			customer TEXT NOT NULL,
			note TEXT NOT NULL,
			cost INTEGER NOT NULL,
			margin INTEGER NOT NULL,
			contract TEXT NOT NULL DEFAULT '',
			settled BOOLEAN NOT NULL DEFAULT 0,
			revision INTEGER NOT NULL DEFAULT 1
		)`,
		`INSERT INTO fp_http_orders (id, customer, note, cost, margin, contract, settled, revision) VALUES
			(1, 'West', 'Rush', 1500, 400, '', 0, 1),
			(2, 'North', 'Locked', 2500, 700, '', 1, 1)`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}
