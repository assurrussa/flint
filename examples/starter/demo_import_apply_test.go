package main_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/operations"
)

const applyProductsPath = "/admin/demo-products/import/apply"

func confirmedProducts(t *testing.T, browser starterBrowser, token, csv string) func(starterBrowser) starterResponse {
	t.Helper()
	p := importResult(t, previewProducts(t, browser, token, csv))
	if !p.Ready || p.ErrorCount != 0 || p.Confirmation == "" {
		t.Fatalf("expected a successful preview, got %v", p.Errors)
	}
	mapping, err := json.Marshal(p.Mapping)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for key, value := range map[string]string{"format": "csv", "mapping": string(mapping), "confirmation": p.Confirmation} {
		if err := form.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	file, err := form.CreateFormFile("file", "products.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, csv); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	payload := body.String()
	contentType := form.FormDataContentType()
	return func(b starterBrowser) starterResponse {
		return b.send(http.MethodPost, applyProductsPath, payload, http.Header{
			"Content-Type": {contentType}, "Accept": {"application/json"}, "X-CSRF-Token": {token},
		})
	}
}

func checkProductApply(t *testing.T, app *laraveltest.Client, browser starterBrowser, token string, sellerID int64) {
	t.Helper()
	const csv = "name,sku,price,seller\n" +
		"Revised lamp,DEMO-LAMP,250001,Northwind Works\n" +
		"Mini lamp, 0012 ,500,Northwind Works\n" +
		"Old stock,0012,0,Original seller\n"
	apply := confirmedProducts(t, browser, token, csv)
	before := importSnapshot(t, app)
	// Both requests share one signed preview and the same thread-safe cookie jar.
	// Give send a subtest handle so transport failures fail the correct request.
	t.Run("confirm", func(t *testing.T) {
		for i := range 2 {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				b := browser
				b.t = t
				checkProductReport(t, apply(b))
			})
		}
	})
	after := importSnapshot(t, app)
	if len(after.products) != len(before.products)+1 || len(after.details) != len(before.details)+1 ||
		after.versions != before.versions+2 || after.events != before.events+2 {
		t.Fatal("expected one product and exactly two additional journal entries with snapshots")
	}
	checkImportedProducts(t, app, sellerID)
	checkProductReport(t, apply(browser))
	if !reflect.DeepEqual(after, importSnapshot(t, app)) {
		t.Fatal("replaying a confirmation changed the catalogue or history")
	}
	checkStaleProductApply(t, app, browser, token)
}

func checkProductReport(t *testing.T, response starterResponse) {
	t.Helper()
	response.wantStatus(t, http.StatusOK)
	// Decode the wire contract independently so record IDs cannot leak through
	// future additions to the public Go result.
	var got struct {
		Total     int `json:"total"`
		Created   int `json:"created"`
		Updated   int `json:"updated"`
		Unchanged int `json:"unchanged"`
		Rows      []struct {
			Number int    `json:"number"`
			Status string `json:"status"`
		} `json:"rows"`
		Errors []operations.ImportProblem `json:"errors"`
	}
	decoder := json.NewDecoder(strings.NewReader(response.body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&got); err != nil || got.Total != 3 || got.Created != 1 || got.Updated != 1 || got.Unchanged != 1 ||
		len(got.Rows) != 3 || len(got.Errors) != 0 || !strings.Contains(response.headers.Get("Cache-Control"), "no-store") {
		t.Fatalf("unexpected report: %+v, %v", got, err)
	}
	for i, status := range []string{"updated", "created", "unchanged"} {
		if got.Rows[i].Number != i+2 || got.Rows[i].Status != status {
			t.Fatalf("unexpected source row %d: %+v", i+2, got.Rows[i])
		}
	}
}

func checkImportedProducts(t *testing.T, app *laraveltest.Client, sellerID int64) {
	t.Helper()
	ctx := app.Context()
	ids := make([]string, 0, 3)
	for _, want := range []struct {
		name, sku               string
		seller, price, revision int64
	}{
		{"Revised lamp", "DEMO-LAMP", sellerID, 250001, 2},
		{"Mini lamp", "0012", sellerID, 500, 1},
		{"Old stock", "0012", 11, 0, 1},
	} {
		p, err := model.Query[models.DemoProduct]().With("detail").WhereEq("name", want.name).First(ctx)
		if err != nil || p.SellerID != want.seller || p.Price != want.price || p.Revision != want.revision ||
			p.SKU == nil || *p.SKU != want.sku || p.Detail == nil || p.Detail.SKU != want.sku {
			t.Fatalf("expected %+v, got %+v, %v", want, p, err)
		}
		ids = append(ids, strconv.FormatInt(p.ID, 10))
	}
	entries, err := db.Select[struct {
		Kind, RecordID, GroupID, Revision, Source, BeforeValues, AfterValues string
	}](ctx, `SELECT e.kind, e.record_id, e.group_id, e.revision, e.source, v.before_values, v.after_values
		FROM audit_events e JOIN audit_versions v ON e.id = v.event_id
		WHERE e.resource = 'demo-products' AND e.action = 'import' ORDER BY e.id`)
	if err != nil || len(entries) != 2 || entries[0].GroupID == "" || entries[0].GroupID != entries[1].GroupID ||
		entries[0].Kind != audit.Updated || entries[1].Kind != audit.Created || entries[0].Source != audit.Panel ||
		entries[0].RecordID != ids[0] || entries[1].RecordID != ids[1] || entries[0].Revision != "2" || entries[1].Revision != "1" ||
		!strings.Contains(entries[0].BeforeValues, "Signal Lamp") || !strings.Contains(entries[0].AfterValues, "Revised lamp") ||
		!strings.Contains(entries[1].AfterValues, "Mini lamp") {
		t.Fatalf("unexpected import history: %+v, %v", entries, err)
	}
}

func checkStaleProductApply(t *testing.T, app *laraveltest.Client, browser starterBrowser, token string) {
	t.Helper()
	const header = "name,sku,price,seller\n"
	for _, change := range []struct{ csv, sql string }{
		{
			header + "Pending,UNSAVED,1,Northwind Works\nRevised lamp,DEMO-LAMP,23,Northwind Works\n",
			"UPDATE demo_products SET revision = revision + 1 WHERE name = 'Revised lamp'",
		},
		{
			header + "Pending,UNSAVED,1,Northwind Works\nRevised lamp,DEMO-LAMP,23,Northwind Works\n",
			"UPDATE demo_products SET price = 45 WHERE name = 'Revised lamp'",
		},
		{header + "New supply,UNSAVED,2,Original seller\n", "UPDATE demo_sellers SET name = 'Moved seller' WHERE id = 11"},
	} {
		apply := confirmedProducts(t, browser, token, change.csv)
		if _, err := db.Exec(app.Context(), change.sql); err != nil {
			t.Fatal(err)
		}
		before := importSnapshot(t, app)
		response := apply(browser)
		response.wantStatus(t, http.StatusConflict)
		var rejection struct {
			Code   string                  `json:"code"`
			Report operations.ImportReport `json:"report"`
		}
		if err := json.Unmarshal([]byte(response.body), &rejection); err != nil || rejection.Code != "import_stale" ||
			rejection.Report.Total == 0 || rejection.Report.Created != 0 || rejection.Report.Updated != 0 ||
			!reflect.DeepEqual(before, importSnapshot(t, app)) {
			t.Fatalf("stale import: %+v, %v", rejection, err)
		}
	}
}

func TestStarterProductImportWithoutAudit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "http://127.0.0.1",
		"APP_BASE_PATH": dir, "DATABASE_URL": "sqlite:" + filepath.Join(dir, "catalog.sqlite"),
		"BCRYPT_ROUNDS": "4", "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true", "FLINT_DEMO_AUDIT": "false",
	}), bootstrap.DemoVideo{})
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	if exists, err := schema.HasTable(app.Context(), "flint_import_results"); err != nil || exists {
		t.Fatalf("unexpected receipt table without audit: %v %v", exists, err)
	}
	app.Command("db:seed demo-catalog").AssertSuccessful()
	app.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret),
	).AssertSuccessful()
	browser := openStarterBrowser(t, options, panel)
	browser.loginAdmin("")
	page := browser.get("/admin/demo-products")
	page.wantStatus(t, http.StatusOK)
	if strings.Contains(page.body, "importApplyUrl") {
		t.Fatal("apply URL is visible without a journal")
	}
	const file = "name,sku,price,seller\nPocket light,0012,900,Northwind Works\n"
	result := importResult(t, previewProducts(t, browser, csrfMeta(t, page.body), file))
	if result.Confirmation != "" || result.Create != 1 {
		t.Fatalf("expected a read-only preview: %+v", result)
	}
}
