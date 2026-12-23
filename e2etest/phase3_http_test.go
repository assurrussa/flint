package e2etest_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type phase3HTTPOrder struct {
	ID        int64      `db:"id,primary"`
	Revision  int64      `db:"revision"`
	Title     string     `db:"title"`
	Amount    int64      `db:"amount"`
	DeletedAt *time.Time `db:"deleted_at"`
}

func (phase3HTTPOrder) TableName() string { return "phase3_http_orders" }

func TestPhase3HTTPForceDeleteSummariesAndEffectAction(t *testing.T) {
	t.Parallel()
	type receiptInput struct {
		Channel string `db:"channel"`
	}
	effectRuns := 0
	sendReceipt := flint.FormEffectAction[phase3HTTPOrder, receiptInput]("send-receipt", "Send receipt").
		Fields(fields.Select("channel", "Channel", nil, fields.Required())).
		ChoiceLoader("channel", func(_ context.Context, term string) ([]resource.Choice, error) {
			all := []resource.Choice{
				{Value: "email", Label: "Email"},
				{Value: "sms", Label: "SMS"},
			}
			var out []resource.Choice
			for _, item := range all {
				if term == "" || strings.Contains(strings.ToLower(item.Value), strings.ToLower(term)) {
					out = append(out, item)
				}
			}
			return out, nil
		}).
		Authorize(func(context.Context, phase3HTTPOrder) error { return nil }).
		Effect(func(_ context.Context, row phase3HTTPOrder, in receiptInput) (flint.ActionEffect, error) {
			effectRuns++
			return flint.ActionEffect{
				Notice:      "Sent via " + in.Channel,
				Tone:        "success",
				OperationID: "op-receipt-1",
				Download: &flint.ActionDownload{
					Filename:    "receipt.txt",
					ContentType: "text/plain",
					Data:        []byte(row.Title + ":" + in.Channel),
				},
			}, nil
		})

	def := flint.Resource[phase3HTTPOrder]{
		Key: "orders", Title: "Orders",
		Concurrency:     flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:      true,
		ForceDelete:     true,
		BulkTrash:       true,
		BulkRestore:     true,
		BulkForceDelete: true,
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable()),
			fields.Integer("amount", "Amount", fields.Editable(), fields.Summarize(resource.SummarySum, resource.SummaryCount)),
		},
	}
	reg := flint.Model(withOptions(def, modelOptions[phase3HTTPOrder]{
		Scope:     flint.AllRows[phase3HTTPOrder],
		Authorize: func(context.Context, flint.ResourceOperation, *phase3HTTPOrder) error { return nil },
		Actions:   []flint.RecordAction[phase3HTTPOrder]{sendReceipt},
	}))

	cfg := panelConfig()
	cfg.BasePath = "/office"
	cfg.ClientFS = nil
	panel := flint.New(cfg, flint.CRUD(reg))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "p3_"))
	const ddl = `CREATE TABLE phase3_http_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		revision INTEGER NOT NULL DEFAULT 1,
		title TEXT NOT NULL,
		amount INTEGER NOT NULL,
		deleted_at DATETIME NULL
	)`
	if _, err := db.From(app.Context()).Pool().ExecContext(app.Context(), ddl); err != nil {
		t.Fatal(err)
	}
	const seed = `INSERT INTO phase3_http_orders (id, revision, title, amount) VALUES
		(1, 1, 'Alpha', 100),
		(2, 1, 'Beta', 250)`
	if _, err := db.From(app.Context()).Pool().ExecContext(app.Context(), seed); err != nil {
		t.Fatal(err)
	}

	const base = "/office/orders"
	app.Get(base).AssertOK().
		AssertProp("summaries.amount.0.kind", "sum").
		AssertProp("summaries.amount.0.value", "350").
		AssertProp("recordActions.0.sideEffectOnly", true).
		AssertProp("recordActions.0.form.choicesUrl", base+"/actions/send-receipt/choices")

	app.GetJSON(base+"/actions/send-receipt/choices?field=channel&q=em").AssertOK().
		AssertJSONPath("choices.0.value", "email")

	wantB64 := base64.StdEncoding.EncodeToString([]byte("Alpha:email"))
	app.PostJSON(base+"/1/actions/send-receipt", map[string]any{
		"revision": "1",
		"values":   map[string]any{"channel": "email"},
	}).AssertOK().
		AssertJSONPath("effect.notice", "Sent via email").
		AssertJSONPath("effect.operationId", "op-receipt-1").
		AssertJSONPath("effect.download.filename", "receipt.txt").
		AssertJSONPath("effect.download.dataBase64", wantB64)
	if effectRuns != 1 {
		t.Fatalf("expected 1 effect run, got %d", effectRuns)
	}

	// Soft-delete row 1, then verify 3-mode trash filtering and permanent delete.
	app.DeleteJSON(base+"/1", map[string]any{"revision": "1"}).AssertOK()
	app.Get(base).AssertOK().AssertProp("total", float64(1))
	app.Get(base+"?filter.deleted=with").AssertOK().AssertProp("total", float64(2))
	app.Get(base+"?filter.deleted=only").AssertOK().
		AssertProp("total", float64(1)).
		AssertProp("rows.0.forceDeleteUrl", base+"/1/force").
		AssertProp("bulkForceDeleteUrl", base+"/bulk-force-delete")

	app.DeleteJSON(base+"/1/force", map[string]any{"revision": "2"}).AssertOK()
	app.Get(base+"?filter.deleted=with").AssertOK().AssertProp("total", float64(1))

	// Active (non-trashed) row cannot be force-deleted before soft deletion.
	app.DeleteJSON(base+"/2/force", map[string]any{"revision": "1"}).AssertStatus(http.StatusNotFound)

	// Soft-delete row 2 and verify bulk force delete.
	app.DeleteJSON(base+"/2", map[string]any{"revision": "1"}).AssertOK()
	app.PostJSON(base+"/bulk-force-delete", map[string]any{
		"records": []map[string]string{{"id": "2", "revision": "2"}},
	}).AssertOK()
	app.Get(base+"?filter.deleted=with").AssertOK().AssertProp("total", float64(0))
}

func TestPhase3HTTPRolePreviewBlocksEffectChoicesAndForceDelete(t *testing.T) {
	t.Parallel()
	type receiptInput struct {
		Channel string `db:"channel"`
	}
	effectRuns := 0
	sendReceipt := flint.FormEffectAction[phase3HTTPOrder, receiptInput]("send-receipt", "Send receipt").
		Fields(fields.Select("channel", "Channel", nil, fields.Required())).
		ChoiceLoader("channel", func(context.Context, string) ([]resource.Choice, error) {
			return []resource.Choice{{Value: "email", Label: "Email"}}, nil
		}).
		Authorize(func(context.Context, phase3HTTPOrder) error { return nil }).
		Effect(func(_ context.Context, _ phase3HTTPOrder, _ receiptInput) (flint.ActionEffect, error) {
			effectRuns++
			return flint.ActionEffect{Notice: "Sent"}, nil
		})

	ordersReg := flint.Model(withOptions(flint.Resource[phase3HTTPOrder]{
		Key: "orders", Title: "Orders",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
		ForceDelete: true,
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable()),
			fields.Integer("amount", "Amount", fields.Editable(), fields.Summarize(resource.SummarySum)),
		},
	}, modelOptions[phase3HTTPOrder]{
		Scope:     flint.AllRows[phase3HTTPOrder],
		Authorize: func(context.Context, flint.ResourceOperation, *phase3HTTPOrder) error { return nil },
		Actions:   []flint.RecordAction[phase3HTTPOrder]{sendReceipt},
	}))

	cfg := panelConfig()
	cfg.Authorize = nil
	cfg.BasePath = "/panel"
	cfg.ClientFS = nil
	owner := flint.Principal{Namespace: "test", Subject: "owner"}
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		sub := r.Header.Get("X-Test-Subject")
		if sub == "" {
			return flint.Principal{}, false, nil
		}
		return flint.Principal{Namespace: "test", Subject: sub}, true, nil
	}
	accessCfg := access.Config{
		RefreshInterval: time.Hour,
		Headless:        true,
		Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1,
			Members:    []flint.Principal{owner},
			Superusers: []flint.Principal{owner},
			Roles: []access.Role{
				{
					ID:          "viewer",
					Name:        "Viewer",
					Permissions: []string{flint.ResourcePermission("orders", resource.List)},
				},
			},
		}},
	}
	panel := flint.New(cfg, access.Module(accessCfg), flint.RolePreview(), flint.CRUD(ordersReg))
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "p3_preview_"))
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	const ddl = `CREATE TABLE phase3_http_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		revision INTEGER NOT NULL DEFAULT 1,
		title TEXT NOT NULL,
		amount INTEGER NOT NULL,
		deleted_at DATETIME NULL
	)`
	if _, err := db.From(app.Context()).Pool().ExecContext(app.Context(), ddl); err != nil {
		t.Fatal(err)
	}
	if _, err := db.From(app.Context()).Pool().ExecContext(app.Context(),
		`INSERT INTO phase3_http_orders (id, revision, title, amount, deleted_at) VALUES (1, 1, 'Alpha', 100, '2026-01-01 00:00:00')`,
	); err != nil {
		t.Fatal(err)
	}

	client := app.WithHeader("X-Test-Subject", "owner")
	previewRoot := "/panel/access/preview/view/viewer/" + base64.RawURLEncoding.EncodeToString([]byte("/panel/orders"))

	// Read-only list in Role Preview renders summaries but omits mutation links.
	client.Get(previewRoot+"/orders?filter.deleted=only").AssertOK().
		AssertProp("summaries.amount.0.value", "100").
		AssertPropMissing("rows.0.forceDeleteUrl")

	// Mutation endpoints (action choices GET not AllowInPreview -> 404, POST/DELETE -> 403) are denied in Role Preview.
	client.GetJSON(previewRoot + "/orders/actions/send-receipt/choices?field=channel&q=em").AssertStatus(http.StatusNotFound)
	client.PostJSON(previewRoot+"/orders/1/actions/send-receipt", map[string]any{
		"revision": "1", "values": map[string]any{"channel": "email"},
	}).AssertStatus(http.StatusForbidden)
	client.DeleteJSON(previewRoot+"/orders/1/force", map[string]any{"revision": "1"}).AssertStatus(http.StatusForbidden)
	if effectRuns != 0 {
		t.Fatalf("expected 0 effect runs in Role Preview, got %d", effectRuns)
	}
}
