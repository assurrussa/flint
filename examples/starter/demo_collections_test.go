package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

// Exercise the native relation and its pivot on each catalogue database.
func checkDemoCollections(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, seller models.DemoSeller,
) {
	t.Helper()
	const path = "/admin/demo-collections"
	ctx := setup.Context()
	browser.get(path+"/create").wantStatus(t, http.StatusOK)
	productID := func(name string) int64 {
		t.Helper()
		product, err := model.Query[models.DemoProduct]().WhereEq("name", name).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return product.ID
	}
	// The order tests use the seeded products at their original revisions.
	browser.send(http.MethodPost, "/admin/demo-products",
		fmt.Sprintf(`{"values":{"name":"Binder Clip","seller":"%d"}}`, seller.ID), headers).wantStatus(t, http.StatusOK)
	desk, clip := productID("Desk Mat"), productID("Binder Clip")
	body := fmt.Sprintf(`{"values":{"name":"Office kit","seller":"%d","products":["%d","%d"]}}`, seller.ID, desk, clip)
	browser.send(http.MethodPost, path, body, headers).wantStatus(t, http.StatusOK)
	load := func(revision int64, count int) models.DemoCollection {
		t.Helper()
		row, err := model.Query[models.DemoCollection]().With("products").WhereEq("name", "Office kit").First(ctx)
		if err != nil || row.Revision != revision || row.SellerID != seller.ID || len(row.Products) != count {
			t.Fatalf("collection after save = %+v, %v", row, err)
		}
		return row
	}
	row := load(1, 2)
	record := fmt.Sprintf("%s/%d", path, row.ID)
	browser.get(record+"/edit").wantStatus(t, http.StatusOK)
	patch := func(body string, status int) {
		t.Helper()
		browser.send(http.MethodPatch, record, body, headers).wantStatus(t, status)
	}
	// The upgrade fixture includes a different seller with ID 11.
	patch(`{"revision":"1","values":{"seller":"11"}}`, http.StatusUnprocessableEntity)
	patch(`{"revision":"1","values":{"products":[]}}`, http.StatusUnprocessableEntity)
	// Existing links must remain editable through both sides of the catalog.
	browser.send(http.MethodDelete, fmt.Sprintf("/admin/demo-sellers/%d", seller.ID),
		fmt.Sprintf(`{"revision":"%d"}`, seller.Revision), headers).wantStatus(t, http.StatusForbidden)
	productPath := fmt.Sprintf("/admin/demo-products/%d", clip)
	const transfer = `{"revision":"1","values":{"seller":"11"}}`
	reject := func(method, body, field string) {
		t.Helper()
		response := browser.send(method, productPath, body, headers)
		response.wantStatus(t, http.StatusUnprocessableEntity)
		var result struct {
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(response.body), &result); err != nil || !strings.Contains(result.Errors[field], "collection") {
			t.Fatalf("missing collection guidance for %s: %s", method, response.body)
		}
	}
	reject(http.MethodPatch, transfer, "seller")
	reject(http.MethodDelete, `{"revision":"1"}`, "_form")
	product, err := model.Find[models.DemoProduct](ctx, clip)
	if err != nil || product.SellerID != seller.ID || product.DeletedAt != nil || product.Revision != 1 {
		t.Fatalf("linked product changed after rejected writes: %+v, %v", product, err)
	}
	browser.get(record+"/edit").wantStatus(t, http.StatusOK)
	load(1, 2)
	patch(fmt.Sprintf(`{"revision":"1","values":{"products":["%d"]}}`, desk), http.StatusOK)
	patch(fmt.Sprintf(`{"revision":"1","values":{"products":["%d"]}}`, clip), http.StatusConflict)
	if current := load(2, 1); current.Products[0].ID != desk {
		t.Fatalf("stale edit changed product links: %+v", current.Products)
	}
	// Removing just this link frees the product for a seller change and trash.
	browser.send(http.MethodPatch, productPath, transfer, headers).wantStatus(t, http.StatusOK)
	browser.send(http.MethodDelete, productPath, `{"revision":"2"}`, headers).wantStatus(t, http.StatusOK)
	product, err = model.Find[models.DemoProduct](ctx, clip)
	if err != nil || product.SellerID != 11 || product.DeletedAt == nil || product.Revision != 3 {
		t.Fatalf("unlinked product did not move to the new seller and trash: %+v, %v", product, err)
	}
	load(2, 1)
}
