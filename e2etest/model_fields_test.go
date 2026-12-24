package e2etest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/monitor"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type renamedInvoice struct {
	ID       int64
	Heading  string `db:"subject"`
	Revision int64
}

func (renamedInvoice) TableName() string { return "billing_invoices" }

func diagnosticInvoice(key, column string) flint.Registration {
	return flint.Model(flint.Resource[renamedInvoice]{
		Key: key, Title: "Billing", Fields: []flint.Field{fields.Text("title", "Title", fields.Column(column))},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},

		Scope:     func(_ context.Context, q *model.Builder[renamedInvoice]) *model.Builder[renamedInvoice] { return q },
		Authorize: func(context.Context, resource.Operation, *renamedInvoice) error { return resource.ErrForbidden },
	},
	)
}

func TestModelFieldsRegistrationFailure(t *testing.T) {
	t.Parallel()
	cfg := panelConfig()
	cfg.ClientFS = nil
	assertStartupError(t, flint.New(cfg, flint.CRUD(diagnosticInvoice("invoices", "previous_subject"))),
		`resource invoices: field "title": column "previous_subject" is not mapped by the Laravel model`)
	assertStartupError(t, flint.New(cfg, monitor.ModelFields(nil)), "require an explicit resource policy")
}

func TestModelFieldsDoctorAndPanel(t *testing.T) {
	t.Parallel()
	cfg := panelConfig()
	cfg.BasePath = "/office"
	cfg.ClientFS = nil
	var granted atomic.Bool
	panel := flint.New(cfg, flint.Dashboard(),
		flint.CRUD(diagnosticInvoice("invoices", "subject"), diagnosticInvoice("internal-bills", "subject")),
		monitor.ModelFields(func(_ *web.Request, key string) bool { return key == "invoices" && granted.Load() }))
	var reads atomic.Int64
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel}, Drivers: []db.Driver{sqlite.Driver},
		QueryListener: func(_ context.Context, q db.ExecutedQuery) {
			query := strings.ToLower(q.SQL)
			if strings.HasPrefix(query, "select") && strings.Contains(query, "billing_invoices") {
				reads.Add(1)
			}
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "billing.sqlite")}))
	const ddl = "CREATE TABLE billing_invoices (id INTEGER PRIMARY KEY,revision INTEGER NOT NULL)"
	if _, err := db.Exec(client.Context(), ddl); err != nil {
		t.Fatal(err)
	}
	const command = "flint:doctor --fields=invoices"
	client.Command(command).AssertSuccessful().AssertOutputContains("renamedInvoice.Heading").
		AssertOutputContains("billing_invoices.subject")
	client.Command(command + " --strict --json").AssertExitCode(1).AssertOutputContains(`"status": "missing"`)
	client.Command("flint:doctor --fields=unknown --json").AssertExitCode(1).AssertOutputContains(`"ok": false`)
	client.Command(command + " --index-prefix=invoices:title").AssertFailed()
	client.Command(command + " --fields=invoices").AssertFailed()
	client.Command("flint:doctor --fields=").AssertFailed()
	const privateMap = "/office/developer/fields/invoices"
	const flashKey = "flintModelFields"
	client.Get(privateMap).AssertForbidden().AssertDontSee(flashKey)
	granted.Store(true)
	client.Get(privateMap).AssertOK().AssertSee("missing").AssertSee("subject")
	for _, query := range []string{
		"ALTER TABLE billing_invoices ADD COLUMN subject TEXT",
		"INSERT INTO billing_invoices (id,revision,subject) VALUES (1,1,'confidential-row')",
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	out := client.Command(command + " --strict --json").AssertSuccessful().Stdout
	var result laravelmodel.FieldMap
	if err := json.Unmarshal([]byte(out), &result); err != nil || !result.OK || len(result.Fields) != 3 ||
		result.Fields[0].Column != "subject" ||
		result.Fields[0].GoField != "Heading" || result.Fields[0].Key != "title" ||
		result.Fields[0].Status != "found" || strings.Contains(out, "confidential-row") {
		t.Fatalf("incorrect JSON: %s, %v", out, err)
	}
	client.Get("/office").AssertOK().AssertDontSee("billing_invoices").AssertDontSee(flashKey)
	version := client.WithHeader("X-Inertia", "true").Get("/office").
		AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	partial := client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
		WithHeader("X-Inertia-Partial-Component", "Flint/ModelFields").WithHeader("X-Inertia-Partial-Data", "fields")
	partial.Get(privateMap).AssertOK().AssertSee(flashKey).AssertSee("billing_invoices").AssertDontSee("confidential-row").
		AssertDontSee("/developer/fields/internal-bills").AssertHeader("Cache-Control", "private, no-store")
	client.Get("/office/developer/fields/internal-bills").AssertForbidden().AssertDontSee(flashKey)
	granted.Store(false)
	partial.Get(privateMap).AssertForbidden().AssertDontSee("billing_invoices").AssertDontSee(flashKey)
	if reads.Load() != 0 {
		t.Fatalf("field inspection read application rows %d times", reads.Load())
	}
}

func TestModelFieldsDoNotExpandDeveloperMCP(t *testing.T) {
	t.Parallel()
	cfg := panelConfig()
	cfg.ClientFS = nil
	const key = "invoices"
	access := mcp.DeveloperAccess{Subject: "test", Resources: []string{key}, ClientContract: true}
	panel := flint.New(cfg, flint.CRUD(diagnosticInvoice(key, "subject")),
		monitor.ModelFields(func(*web.Request, string) bool { return true }),
		developerModule(&access, key))
	ctx := developerApp(t, panel)
	session, err := ext.MCP(panel).OpenDeveloper(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	description, err := session.Describe(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(description)
	if err != nil || !strings.Contains(string(raw), `"key":"title"`) {
		t.Fatalf("missing public field: %s, %v", raw, err)
	}
	for _, secret := range []string{"Heading", "subject", "billing_invoices", "goField", "renamedInvoice"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("schema leaked through MCP: %s", raw)
		}
	}
}
