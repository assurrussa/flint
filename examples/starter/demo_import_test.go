package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
)

func checkDemoProductImport(t *testing.T, app *laraveltest.Client, browser starterBrowser, token string) {
	t.Helper()
	seedImportConflicts(t, app)
	before := importSnapshot(t, app)
	const csv = `name,sku,price,seller
Signal Lamp,DEMO-LAMP,250001,Northwind Works
New lamp,DEMO-LAMP,12000,Original seller
Lamp case,demo-lamp,0,Northwind Works
New fixture,0001,1000000000,Northwind Works
Desk Mat,NEW-MAT,12000,Northwind Works
Cable Clip,NEW-CLIP,12000,Northwind Works
Ambiguous,SHARED,12500,Northwind Works
Trashed SKU,RETIRED,12500,Northwind Works
Retired product,NEW-SKU,12500,Northwind Works
Repeated once,DUP,1600,Northwind Works
Repeated twice, DUP ,1700,Northwind Works
Unknown shop,AB-1,1700,northwind works
Price error,AB-2,1000000001,Northwind Works
Missing article,,1250,Northwind Works
`
	result := importResult(t, previewProducts(t, browser, token, csv))
	if !result.Ready || result.Total != 14 || result.Create != 3 || result.Update != 1 ||
		result.Conflicts != 7 || result.Invalid != 3 || len(result.Rows) != result.Total {
		t.Fatalf("unexpected product preview: %+v", result)
	}
	if result.Rows[0].Status != "update" || result.Rows[3].Values["sku"] != "0001" {
		t.Fatalf("wrong match or lossy SKU: %+v", result.Rows)
	}
	codes := map[int]string{}
	for _, problem := range result.Errors {
		codes[problem.Number] = problem.Code
	}
	want := map[int]string{
		6: "unique_conflict", 7: "unique_conflict", 8: "ambiguous_match", 9: "trashed_match", 10: "unique_conflict",
		11: "duplicate_key", 12: "duplicate_key", 13: "unavailable_relation", 14: "validation_failed", 15: "field_required",
	}
	if !maps.Equal(codes, want) {
		t.Fatalf("problems by source row: got %v, want %v", codes, want)
	}
	const valid = "name,sku,price,seller\nRevised lamp,DEMO-LAMP,250001,Northwind Works\nBulb,0001,0,Northwind Works\n"
	ready := importResult(t, previewProducts(t, browser, token, valid))
	if ready.Create != 1 || ready.Update != 1 || ready.ErrorCount != 0 {
		t.Fatalf("unexpected clean preview: %+v", ready)
	}
	checkImportTextLimits(t, browser, token)
	checkImportDuplicateValidation(t, browser, token)
	checkImportNameCollation(t, app, browser, token)
	checkImportLegacySKU(t, browser, token)
	checkImportFileLimits(t, browser, token)
	// A late parse failure must also leave earlier valid rows untouched.
	previewProducts(t, browser, token, valid+"broken,row\n").wantStatus(t, http.StatusUnprocessableEntity)
	if !reflect.DeepEqual(before, importSnapshot(t, app)) {
		t.Fatal("import preview changed products, revisions, details, sellers or journal")
	}
}

func checkImportNameCollation(t *testing.T, app *laraveltest.Client, browser starterBrowser, token string) {
	t.Helper()
	// Ask the actual column how it compares case. This also covers a MySQL
	// installation configured with a binary collation.
	foldsCase, err := db.Table("demo_products").WhereEq("name", "signal lamp").Exists(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	var file strings.Builder
	_, _ = file.WriteString("name,sku,price,seller\nNew torch,ONE,1,Northwind Works\n")
	for i := range 63 {
		_, _ = fmt.Fprintf(&file, "Spacer %d,X-%d,1,Northwind Works\n", i, i)
	}
	_, _ = file.WriteString("NEW TORCH,TWO,1,Northwind Works\nNew torch,THREE,1,Northwind Works\n")
	got := importResult(t, previewProducts(t, browser, token, file.String()))
	want := []int{2, 67}
	if foldsCase {
		want = []int{2, 66, 67}
	}
	if got.Conflicts != len(want) || got.Create != 66-len(want) || got.ErrorCount != len(want) || len(got.Errors) != len(want) {
		t.Fatalf("wrong duplicate names for case folding %t: %+v", foldsCase, got.Errors)
	}
	for i, row := range want {
		if e := got.Errors[i]; e.Number != row || e.Field != "name" || e.Code != "duplicate_value" {
			t.Fatalf("expected duplicate names on rows %v, got %+v", want, got.Errors)
		}
	}
}

func checkImportFileLimits(t *testing.T, browser starterBrowser, token string) {
	t.Helper()
	var file strings.Builder
	_, _ = file.WriteString("name,sku,price,seller\n")
	for i := range 5000 {
		_, _ = fmt.Fprintf(&file, "Sample %d,CODE%06d,100,Northwind Works\n", i, i)
	}
	got := importResult(t, previewProducts(t, browser, token, file.String()))
	if got.Total != 5000 || got.Create != got.Total || got.ErrorCount != 0 || len(got.Rows) != 50 {
		t.Fatalf("wrong totals at row limit: %d rows, %d creates, %d errors, %d shown",
			got.Total, got.Create, got.ErrorCount, len(got.Rows))
	}
	_, _ = file.WriteString("Extra,LAST,1,Northwind Works\n")
	previewProducts(t, browser, token, file.String()).wantStatus(t, http.StatusRequestEntityTooLarge)
	// Exercise the file limit and the enclosing multipart request budget.
	for _, size := range []int{5<<20 + 1, 6 << 20} {
		previewProducts(t, browser, token, strings.Repeat("x", size)).wantStatus(t, http.StatusRequestEntityTooLarge)
	}
}

func checkImportLegacySKU(t *testing.T, browser starterBrowser, token string) {
	t.Helper()
	const csv = "name,sku,price,seller\n" +
		"Revised old item, PADDED ,100,Northwind Works\n" +
		"Unclear item, BOTH ,100,Northwind Works\n" +
		"Revised lamp, DEMO-LAMP ,100,Northwind Works\n"
	got := importResult(t, previewProducts(t, browser, token, csv))
	if got.Update != 2 || got.Conflicts != 1 || len(got.Errors) != 1 ||
		got.Errors[0].Number != 3 || got.Errors[0].Code != "ambiguous_match" {
		t.Fatalf("unexpected matches for padded SKUs: %+v", got)
	}
}

func checkImportDuplicateValidation(t *testing.T, browser starterBrowser, token string) {
	t.Helper()
	for _, gap := range []int{0, 63} {
		var file strings.Builder
		_, _ = file.WriteString("name,sku,price,seller\nFirst lamp,DUP,-1,Northwind Works\n")
		for i := range gap {
			_, _ = fmt.Fprintf(&file, "Extra %d,EXTRA-%d,1,Northwind Works\n", i, i)
		}
		_, _ = file.WriteString("Second lamp,DUP,-2,Northwind Works\n")
		got := importResult(t, previewProducts(t, browser, token, file.String()))
		if got.Conflicts != 2 || got.Create != gap || len(got.Errors) != 4 {
			t.Fatalf("gap %d: expected conflicts and price validation on both rows, got %+v", gap, got.Errors)
		}
		for i, row := range []int{2, gap + 3} {
			price, key := got.Errors[i*2], got.Errors[i*2+1]
			if price.Number != row || price.Field != "price" || price.Code != "validation_failed" ||
				key.Number != row || key.Code != "duplicate_key" {
				t.Fatalf("gap %d: unexpected diagnostics for row %d: %+v", gap, row, got.Errors)
			}
		}
	}
}

func checkImportTextLimits(t *testing.T, browser starterBrowser, token string) {
	t.Helper()
	limit := strings.Repeat("Я", 255)
	file := "name,sku,price,seller\n" +
		limit + "," + limit + ",1,Northwind Works\n" +
		limit + "X,TOO-LONG,1,Northwind Works\n" +
		"Too long," + limit + "Y,1,Northwind Works\n"
	got := importResult(t, previewProducts(t, browser, token, file))
	if got.Create != 1 || got.Invalid != 2 || len(got.Errors) != 2 || got.Errors[0].Field != "name" || got.Errors[1].Field != "sku" {
		t.Fatalf("wrong character limits: %+v", got)
	}
	for _, problem := range got.Errors {
		if problem.Code != "import_max_length" || problem.Params["limit"] != 255 {
			t.Fatalf("missing length information: %+v", problem)
		}
	}
}

func importResult(t *testing.T, response starterResponse) flint.ImportPreview {
	t.Helper()
	response.wantStatus(t, http.StatusOK)
	var result flint.ImportPreview
	if err := json.Unmarshal([]byte(response.body), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func seedImportConflicts(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	ctx := app.Context()
	seller, err := model.Query[models.DemoSeller]().WhereEq("name", "Northwind Works").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The legacy fixture inserts ID 11 without advancing the PostgreSQL sequence.
	for i, item := range []struct{ name, sku string }{
		{"First duplicate", "SHARED"},
		{"Second duplicate", "SHARED"},
		{"Retired product", "RETIRED"},
		{"Original padded", " PADDED "},
		{"Ambiguous padded", " BOTH "},
		{"Ambiguous trimmed", "BOTH"},
	} {
		product := models.DemoProduct{ID: int64(1000 + i), Name: item.name, SellerID: seller.ID, Revision: 1}
		if err := model.Create(ctx, &product); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(ctx, &models.DemoProductDetail{ProductID: product.ID, SKU: item.sku}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, "UPDATE demo_products SET deleted_at = CURRENT_TIMESTAMP WHERE name = 'Retired product'"); err != nil {
		t.Fatal(err)
	}
}

func previewProducts(t *testing.T, browser starterBrowser, token, csv string) starterResponse {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("format", "csv"); err != nil {
		t.Fatal(err)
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
	return browser.send(http.MethodPost, "/admin/demo-products/import/preview", body.String(), http.Header{
		"Content-Type": {form.FormDataContentType()}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {token},
	})
}

type importState struct {
	products []models.DemoProduct
	details  []models.DemoProductDetail
	sellers  []models.DemoSeller
	events   int
	versions int
}

func importSnapshot(t *testing.T, app *laraveltest.Client) importState {
	t.Helper()
	count := func(table string) int {
		t.Helper()
		n, err := db.Table(table).Count(app.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	return importState{
		products: importRecords[models.DemoProduct](t, app), details: importRecords[models.DemoProductDetail](t, app),
		sellers: importRecords[models.DemoSeller](t, app), events: count("audit_events"), versions: count("audit_versions"),
	}
}

func importRecords[T any](t *testing.T, app *laraveltest.Client) []T {
	t.Helper()
	rows, err := model.Query[T]().OrderBy("id").Get(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
