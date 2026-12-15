package main_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

const demoOrdersPath = "/admin/demo-orders"

type orderFixture struct {
	setup   *laraveltest.Client
	browser starterBrowser
	headers http.Header
}

func (f orderFixture) send(t *testing.T, method, path string, input any, status int) starterResponse {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	r := f.browser.send(method, path, string(body), f.headers)
	if r.status != status {
		t.Fatalf("%s %s: got %d, want %d, %.500s", method, path, r.status, status, r.body)
	}
	return r
}

func (f orderFixture) preview(t *testing.T, path string, draft map[string]any) resource.FormPreview {
	t.Helper()
	// Only the seller drives the preview. Fulfillment belongs to the final save.
	input := maps.Clone(draft)
	values, ok := draft["values"].(map[string]string)
	if !ok {
		t.Fatal("invalid draft")
	}
	deps := maps.Clone(values)
	delete(deps, "fulfillment")
	input["values"] = deps
	response := f.send(t, http.MethodPost, path+"/preview", input, http.StatusOK)
	var result resource.FormPreview
	if err := json.Unmarshal([]byte(response.body), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func (f orderFixture) latest(t *testing.T, count int, total, revision int64) (models.DemoOrder, []models.DemoOrderItem) {
	t.Helper()
	ctx := f.setup.Context()
	order, err := model.Query[models.DemoOrder]().OrderByDesc("id").First(ctx)
	if err != nil || order.Total != total || order.Revision != revision {
		t.Fatalf("unexpected order: %+v, %v", order, err)
	}
	items, err := model.Query[models.DemoOrderItem]().WhereEq("order_id", order.ID).OrderBy("position").Get(ctx)
	if err != nil || len(items) != count {
		t.Fatalf("wrong item count for order %d: %+v, %v", order.ID, items, err)
	}
	var sum int64
	for index, item := range items {
		if item.Position != int64(index+1) || item.Amount != item.Price*item.Quantity {
			t.Fatalf("wrong amount or position at index %d: %+v", index, item)
		}
		sum += item.Amount
	}
	if sum != total {
		t.Fatalf("order %d: items sum to %d, want %d", order.ID, sum, total)
	}
	return order, items
}

func orderLine(product, quantity, price int64) map[string]any {
	return map[string]any{
		"values":   map[string]string{"product": strconv.FormatInt(product, 10), "quantity": strconv.FormatInt(quantity, 10)},
		"expected": map[string]string{"price": strconv.FormatInt(price, 10)},
	}
}

func orderDraft(seller int64, items ...map[string]any) map[string]any {
	values := map[string]string{"fulfillment": "pickup"}
	if seller != 0 {
		values["seller"] = strconv.FormatInt(seller, 10)
	}
	return map[string]any{
		"values":    values,
		"repeaters": map[string]any{"items": items},
	}
}

func checkDemoOrders(
	t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header, seller models.DemoSeller,
) {
	t.Helper()
	f := orderFixture{setup: setup, browser: browser, headers: headers}
	seed, items := f.latest(t, 2, 360000, 1)
	if seed.SellerID != seller.ID || items[0].Price != 150000 || items[1].Price != 20000 {
		t.Fatalf("unexpected seed: %+v, %+v", seed, items)
	}
	for _, filter := range []string{"search=Northwind", "seller.name=Northwind+Works", "fulfillment=pickup"} {
		rows := catalogResult(t, browser.get(demoOrdersPath+"?filter."+filter))
		if len(rows) != 1 || rows[0].Values["seller.name"] != seller.Name {
			t.Fatalf("filter %q: unexpected orders: %+v", filter, rows)
		}
	}
	if len(catalogResult(t, browser.get(demoOrdersPath+"?filter.fulfillment=delivery"))) != 0 {
		t.Fatal("pickup order matched delivery")
	}
	f.checkDraft(t, seller.ID, items)
	f.checkPriceChange(t, seller.ID, items)
	f.checkOrderEdit(t, items[0])
	f.checkSellerOrders(t, seller, items[1].ProductID)
	f.checkOrderActions(t, items[0].ProductID)
}

func (f orderFixture) checkDraft(t *testing.T, seller int64, seed []models.DemoOrderItem) {
	t.Helper()
	const create = demoOrdersPath + "/create"
	f.browser.get(create).wantStatus(t, http.StatusOK)
	line := orderLine(seed[0].ProductID, 3, seed[0].Price)
	empty := f.preview(t, create, orderDraft(0, map[string]any{"values": map[string]string{"quantity": "1"}}))
	emptyRows := empty.Rows["items"]
	if len(emptyRows) != 1 || !slices.Contains(emptyRows[0].Disabled, "product") || len(emptyRows[0].Choices["product"]) != 0 {
		t.Fatalf("product must be disabled until a seller is selected: %+v", empty)
	}
	draft := orderDraft(seller, line)
	preview := f.preview(t, create, draft)
	rows := preview.Rows["items"]
	if len(rows) != 1 || preview.Computed["total"] != "450000" || rows[0].Computed["price"] != "150000" ||
		rows[0].Computed["amount"] != "450000" {
		t.Fatalf("incorrect preview: %+v", preview)
	}
	if !slices.ContainsFunc(rows[0].Choices["product"], func(c resource.Choice) bool { return c.Label == "Desk Mat" }) ||
		slices.ContainsFunc(rows[0].Choices["product"], func(c resource.Choice) bool { return c.Label == "Original product" }) {
		t.Fatalf("unexpected choices: %+v", rows[0].Choices)
	}
	wrongSeller := orderDraft(11, line)
	mismatch := f.preview(t, create, wrongSeller)
	rows = mismatch.Rows["items"]
	if len(rows) != 1 || rows[0].Invalid["product"] == "" || fmt.Sprint(rows[0].Values["quantity"]) != "3" {
		t.Fatalf("mismatched selection lost its error or quantity: %+v", mismatch)
	}
	f.send(t, http.MethodPost, demoOrdersPath, wrongSeller, http.StatusUnprocessableEntity)
	delete(line, "expected")
	f.send(t, http.MethodPost, demoOrdersPath, draft, http.StatusUnprocessableEntity)
	line["expected"] = map[string]string{"price": "150000"}
	badQuantity := orderDraft(seller, line, orderLine(seed[1].ProductID, 0, seed[1].Price))
	f.send(t, http.MethodPost, demoOrdersPath, badQuantity, http.StatusUnprocessableEntity)
	draft["values"] = map[string]string{"seller": strconv.FormatInt(seller, 10), "fulfillment": "delivery"}
	f.send(t, http.MethodPost, demoOrdersPath, draft, http.StatusUnprocessableEntity)
	line["values"] = map[string]string{"product": strconv.FormatInt(seed[0].ProductID, 10), "quantity": "3", "price": "1"}
	f.send(t, http.MethodPost, demoOrdersPath, orderDraft(seller, line), http.StatusUnprocessableEntity)
}

func (f orderFixture) checkPriceChange(t *testing.T, seller int64, seed []models.DemoOrderItem) {
	t.Helper()
	productURL := fmt.Sprintf("/admin/demo-products/%d", seed[0].ProductID)
	f.send(t, http.MethodPatch, productURL, changes("1", map[string]any{"price": "-1"}), http.StatusUnprocessableEntity)
	f.send(t, http.MethodPatch, productURL, changes("1", map[string]any{"price": "155000"}), http.StatusOK)
	mat := orderLine(seed[0].ProductID, 3, 150000)
	draft := orderDraft(seller, mat, orderLine(seed[1].ProductID, 1, 20000))
	response := f.send(t, http.MethodPost, demoOrdersPath, draft, http.StatusUnprocessableEntity)
	var result struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(response.body), &result); err != nil || result.Errors["items.0.price"] == "" {
		t.Fatalf("stale price was not flagged: %+v, %v", result, err)
	}
	ctx := f.setup.Context()
	if n, err := model.Query[models.DemoOrder]().Count(ctx); err != nil || n != 1 {
		t.Fatalf("preview or failed save wrote orders: %d, %v", n, err)
	}
	if n, err := model.Query[models.DemoOrderItem]().Count(ctx); err != nil || n != 2 {
		t.Fatalf("preview or failed save wrote items: %d, %v", n, err)
	}
	f.latest(t, 2, 360000, 1)
	mat["expected"] = map[string]string{"price": "155000"}
	f.send(t, http.MethodPost, demoOrdersPath, draft, http.StatusOK)
	f.send(t, http.MethodPatch, productURL, changes("2", map[string]any{"price": "180000"}), http.StatusOK)
}

func (f orderFixture) checkOrderEdit(t *testing.T, foreign models.DemoOrderItem) {
	t.Helper()
	order, items := f.latest(t, 2, 485000, 1)
	record := fmt.Sprintf("%s/%d", demoOrdersPath, order.ID)
	f.browser.get(record+"/edit").wantStatus(t, http.StatusOK)
	mat := orderLine(items[0].ProductID, 4, 155000)
	clip := orderLine(items[1].ProductID, 1, 20000)
	mat["id"], mat["revision"] = strconv.FormatInt(items[0].ID, 10), "1"
	clip["id"], clip["revision"] = strconv.FormatInt(items[1].ID, 10), "1"
	draft := orderDraft(order.SellerID, clip, mat)
	draft["revision"] = "1"
	preview := f.preview(t, record+"/edit", draft)
	if preview.Computed["total"] != "640000" {
		t.Fatalf("preview repriced saved items: %+v", preview)
	}
	mat["id"] = strconv.FormatInt(foreign.ID, 10)
	f.send(t, http.MethodPatch, record, draft, http.StatusConflict)
	mat["id"] = strconv.FormatInt(items[0].ID, 10)
	f.send(t, http.MethodPatch, record, draft, http.StatusOK)
	f.send(t, http.MethodPatch, record, draft, http.StatusConflict)
	draft["revision"] = "2"
	f.send(t, http.MethodPatch, record, draft, http.StatusConflict)
	mat["revision"], clip["revision"] = "2", "2"
	f.send(t, http.MethodPatch, record, draft, http.StatusOK)
	_, updated := f.latest(t, 2, 640000, 2)
	if updated[0].ID != items[1].ID || updated[1].ID != items[0].ID || updated[1].Price != 155000 ||
		updated[0].Revision != 2 || updated[1].Revision != 2 {
		t.Fatalf("reorder or no-op changed item identity, price or revision: %+v", updated)
	}
	draft = orderDraft(order.SellerID, clip)
	draft["revision"] = "2"
	f.send(t, http.MethodPatch, record, draft, http.StatusConflict)
	draft["removed"] = map[string]any{"items": []resource.RevisionedID{{ID: strconv.FormatInt(updated[1].ID, 10), Revision: "2"}}}
	f.send(t, http.MethodPatch, record, draft, http.StatusOK)
	_, remaining := f.latest(t, 1, 20000, 3)
	if remaining[0].ID != updated[0].ID || remaining[0].Revision != 2 {
		t.Fatalf("explicit removal changed an unrelated item: %+v", remaining)
	}
	// Omitting the group preserves the rows and still validates them against the new seller.
	sellerOnly := changes("3", map[string]any{"seller": "11"})
	f.send(t, http.MethodPatch, record, sellerOnly, http.StatusUnprocessableEntity)
	f.browser.send(http.MethodDelete, record, `{"revision":"3"}`, f.headers).wantStatus(t, http.StatusOK)
	f.browser.get(record+"/edit").wantStatus(t, http.StatusNotFound)
	f.browser.send(http.MethodPatch, record+"/restore", `{"revision":"4"}`, f.headers).wantStatus(t, http.StatusOK)
	f.checkOrderSections(t, record)
}

func (f orderFixture) checkOrderSections(t *testing.T, record string) {
	t.Helper()
	_, items := f.latest(t, 1, 20000, 5)
	type section struct {
		SaveURL  string `json:"saveUrl"`
		Snapshot string `json:"snapshot"`
	}
	var page struct {
		Props struct {
			SectionState struct {
				Sections map[string]section `json:"sections"`
			} `json:"sectionState"`
		} `json:"props"`
	}
	readCatalogPage(t, f.browser.get(record+"/edit"), &page)
	save := func(key string, values map[string]string, status int) {
		t.Helper()
		s := page.Props.SectionState.Sections[key]
		if s.SaveURL != record+"/sections/"+key || s.Snapshot == "" {
			t.Fatalf("missing or incorrect %s section", key)
		}
		f.send(t, http.MethodPatch, s.SaveURL, map[string]any{"snapshot": s.Snapshot, "values": values}, status)
	}
	save("shipping", map[string]string{"fulfillment": "delivery"}, http.StatusUnprocessableEntity)
	shipping := map[string]string{"fulfillment": "delivery", "address": "42 Market Street"}
	save("shipping", shipping, http.StatusOK)
	// The billing snapshot predates the shipping change. It must still work.
	save("billing", map[string]string{"billing_address": "18 Park Avenue"}, http.StatusOK)
	save("shipping", map[string]string{"address": "Stale"}, http.StatusConflict)
	order, after := f.latest(t, 1, 20000, 7)
	if order.Fulfillment != "delivery" || order.Address != shipping["address"] ||
		order.BillingAddress != "18 Park Avenue" || !slices.Equal(items, after) {
		t.Fatalf("section edits changed unrelated data: %+v, %+v", order, after)
	}
}

func (f orderFixture) checkSellerOrders(t *testing.T, seller models.DemoSeller, product int64) {
	t.Helper()
	path := fmt.Sprintf("/admin/demo-sellers/%d/relations/orders", seller.ID)
	draft := orderDraft(0, orderLine(product, 2, 20000))
	f.browser.get(path+"/create").wantStatus(t, http.StatusOK)
	if preview := f.preview(t, path+"/create", draft); preview.Computed["total"] != "40000" {
		t.Fatalf("seller-scoped preview: %+v", preview)
	}
	f.send(t, http.MethodPost, path+"/records", draft, http.StatusOK)
	order, _ := f.latest(t, 1, 40000, 1)
	if order.SellerID != seller.ID || len(relationRows(t, f.browser, path)) != 3 {
		t.Fatalf("order saved outside the seller tab: %+v", order)
	}
	current, err := model.Find[models.DemoSeller](f.setup.Context(), seller.ID)
	if err != nil || current.Revision != seller.Revision {
		t.Fatalf("saving an order modified its seller: %+v, %v", current, err)
	}
}
