package e2etest_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func importRequest(contents string) operations.ImportRequest {
	return operations.ImportRequest{Format: excel.CSV, Reader: strings.NewReader(contents), Size: int64(len(contents))}
}

func importPanel(t *testing.T, allow *bool) historyFixture {
	t.Helper()
	actor := flint.Principal{Namespace: "staff", Subject: "staff"}
	cfg := flint.Config{
		BasePath:         "/manage",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
		Authorize:        func(context.Context, flint.Principal) error { return nil },
	}
	def := flint.Resource[historyProduct]{
		Key: "catalog", Title: "Catalog", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Product", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	noWrites := func() { t.Fatal("preview attempted a write") }
	options := modelOptions[historyProduct]{
		Scope: func(_ context.Context, query *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return query.WhereEq("team", "north")
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		AuthorizeEdit: func(_ context.Context, row historyProduct) error {
			if row.Name == "Three" {
				return resource.ErrForbidden
			}
			return nil
		},
		Create:     func(context.Context, *historyProduct) error { noWrites(); return nil },
		Update:     func(context.Context, *historyProduct, db.Values) error { noWrites(); return nil },
		AfterWrite: func(context.Context, resource.Operation, historyProduct) error { noWrites(); return nil },
		Import: operations.Import[historyProduct]().Fields("name", "price").MatchBy("name").
			AllowCreate().AllowUpdate().Formats(excel.CSV).Limits(100, 4096).
			Authorize(func(context.Context) error {
				if !*allow {
					return resource.ErrForbidden
				}
				return nil
			}),
	}
	p := flint.New(cfg, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, options))))
	client := laraveltest.New(t, appearanceAppOptions(t, p, "fixture_"))
	seedReports(t, client.Context())
	return historyFixture{panel: p, client: client}
}

func TestPreviewImportOutsideHTTP(t *testing.T) {
	t.Parallel()
	allowed := true
	h := importPanel(t, &allowed)
	const path = "/manage/catalog"
	h.client.Get(path).AssertOK().AssertSee("importPreviewUrl")
	in := importRequest("Product,price\nOne,99\nNew,42\nThree,10\nBad,1.5\nTwo,7\n")
	p, err := h.panel.Records().PreviewImport(h.actor(), "catalog", in)
	if err != nil || !p.Ready || p.Total != 5 || p.Create != 2 || p.Update != 1 || p.Invalid != 2 ||
		p.Rows[0].Status != "update" || p.Rows[4].Status != "create" || p.Errors[0].Code != "operation_denied" ||
		p.Errors[1].Field != "price" {
		t.Fatalf("unexpected preview: %+v, %v", p, err)
	}
	allowed = false
	h.client.Get(path).AssertOK().AssertDontSee("importPreviewUrl")
	h.client.Post(path+"/import/preview", nil).AssertStatus(http.StatusForbidden)
	if _, err := h.panel.Records().PreviewImport(h.actor(), "catalog", in); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked access accepted: %v", err)
	}
	if _, err := h.panel.Records().PreviewImport(h.client.Context(), "catalog", in); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("anonymous import: %v", err)
	}
	if _, err := h.panel.Records().PreviewImport(h.actor(), "other", in); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("unknown import: %v", err)
	}
}

func TestImportChecksRowsOutsideDisplayedSample(t *testing.T) {
	t.Parallel()
	allowed := true
	h := importPanel(t, &allowed)
	ctx := h.actor()
	var file strings.Builder
	_, _ = file.WriteString("name,price\n")
	for i := range 70 {
		_, _ = fmt.Fprintf(&file, "Item-%d,10\n", i)
	}
	_, _ = file.WriteString("Item-0,20\nAnother,BAD\n")
	p, err := h.panel.Records().PreviewImport(ctx, "catalog", importRequest(file.String()))
	if err != nil || len(p.Rows) != 50 || p.Total != 72 || p.Create != 69 || p.Invalid != 1 || p.Conflicts != 2 ||
		p.Rows[0].Status != "conflict" || len(p.Errors) != 3 || p.Errors[2].Number != 73 {
		t.Fatalf("cross-batch results: %+v, %v", p, err)
	}
	_, _ = file.WriteString("broken\n")
	if got, err := h.panel.Records().PreviewImport(
		ctx, "catalog", importRequest(file.String()),
	); !errors.Is(err, operations.ErrInvalidImport) ||
		got.Total != 0 || len(got.Rows) != 0 {
		t.Fatalf("partial result on malformed file: %+v, %v", got, err)
	}
	in := importRequest("name,price\n" + strings.Repeat("Item,99\n", 101))
	if _, err := h.panel.Records().PreviewImport(ctx, "catalog", in); !errors.Is(err, operations.ErrImportLimit) {
		t.Fatalf("ignored row limit: %v", err)
	}
	in.Format = excel.XLSX
	if _, err := h.panel.Records().PreviewImport(ctx, "catalog", in); !errors.Is(err, operations.ErrInvalidImport) {
		t.Fatalf("accepted disabled format: %v", err)
	}
}
