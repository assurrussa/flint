package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

func createLegacyOrder(t *testing.T, options laravel.Options) {
	t.Helper()
	upgrade := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == "2026_12_12_170000_add_demo_order_lifecycle"
	})
	if upgrade < 0 {
		t.Fatal("the order lifecycle migration is missing")
	}
	legacy := laraveltest.New(t, laravel.Options{
		Env: options.Env, Drivers: options.Drivers, Migrations: slices.Clone(migrations.All[:upgrade]),
	})
	legacy.Command("migrate --force").AssertSuccessful()
	for _, statement := range []string{
		"INSERT INTO demo_orders (id,seller_id,fulfillment,address,total,revision) VALUES (21,11,'pickup','',1277,7)",
		"INSERT INTO demo_order_items (id,order_id,product_id,quantity,price,amount,position) VALUES (21,21,11,1,1277,1277,1)",
	} {
		if _, err := db.Exec(legacy.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
}

func checkLegacyOrder(t *testing.T, setup *laraveltest.Client) {
	t.Helper()
	ctx := setup.Context()
	order, err := model.Find[models.DemoOrder](ctx, 21)
	if err != nil || order.Status != models.OrderDraft || order.CancelReason != "" || order.CancelComment != nil ||
		order.BillingAddress != "" || order.Revision != 7 || order.Total != 1277 || order.SellerID != 11 {
		t.Fatalf("legacy order after upgrade: %+v, %v", order, err)
	}
	if item, err := model.Find[models.DemoOrderItem](ctx, 21); err != nil || item.OrderID != order.ID || item.Price != 1277 {
		t.Fatalf("legacy item after upgrade: %+v, %v", item, err)
	}
	// Leave the same empty orders table as a fresh install for the seeding checks.
	if _, err := db.Exec(ctx, "DELETE FROM demo_orders WHERE id = 21"); err != nil {
		t.Fatal(err)
	}
}

func orderCommand(revision string, values map[string]string) map[string]any {
	return map[string]any{"revision": revision, "confirmed": true, "values": values}
}

func (f orderFixture) checkOrderActions(t *testing.T, matID int64) {
	t.Helper()
	// Start with the draft created on the seller's Orders tab.
	draft, items := f.latest(t, 1, 40000, 1)
	if draft.Status != models.OrderDraft {
		t.Fatalf("unexpected status %q", draft.Status)
	}
	record := fmt.Sprintf("%s/%d", demoOrdersPath, draft.ID)
	for _, field := range []string{"status", "cancel_reason", "cancel_comment"} {
		f.send(t, http.MethodPatch, record, changes("1", map[string]any{field: "cancelled"}), http.StatusUnprocessableEntity)
	}
	f.send(t, http.MethodPost, record+"/actions/complete", orderCommand("1", nil), http.StatusConflict)
	productURL := fmt.Sprintf("/admin/demo-products/%d", items[0].ProductID)
	f.send(t, http.MethodPatch, productURL, changes("1", map[string]any{"price": "25000"}), http.StatusOK)
	f.send(t, http.MethodPost, record+"/actions/confirm", orderCommand("1", nil), http.StatusOK)
	f.send(t, http.MethodPost, record+"/actions/process", orderCommand("1", nil), http.StatusConflict)
	f.checkConfirmed(t, draft, record)
	// Processing and completion must keep using stored lines after the product leaves the catalogue.
	f.send(t, http.MethodDelete, productURL, map[string]string{"revision": "2"}, http.StatusOK)
	f.send(t, http.MethodPost, record+"/actions/process", orderCommand("2", nil), http.StatusOK)
	f.send(t, http.MethodPost, record+"/actions/complete", orderCommand("3", nil), http.StatusOK)
	cancel := orderCommand("4", map[string]string{"reason": "stock"})
	f.send(t, http.MethodPost, record+"/actions/cancel", cancel, http.StatusConflict)
	done, saved := f.latest(t, 1, 40000, 4)
	if done.Status != models.OrderCompleted || !slices.Equal(items, saved) {
		t.Fatalf("completed order: %+v, %+v", done, saved)
	}
	f.checkBulkOrders(t, draft.SellerID, matID, items[0].ProductID)
}

func (f orderFixture) checkConfirmed(t *testing.T, draft models.DemoOrder, record string) {
	t.Helper()
	confirmed, _ := f.latest(t, 1, 40000, 2)
	if confirmed.Status != models.OrderConfirmed {
		t.Fatalf("expected confirmation: %+v", confirmed)
	}
	rows := catalogResult(t, f.browser.get(demoOrdersPath+"?filter.status=confirmed"))
	if len(rows) != 1 || rows[0].Values["status"] != models.OrderConfirmed {
		t.Fatalf("filtered orders: %+v", rows)
	}
	nested := fmt.Sprintf("/admin/demo-sellers/%d/relations/orders/records/%d", draft.SellerID, draft.ID)
	for _, path := range []string{record, nested} {
		f.browser.get(path+"/edit").wantStatus(t, http.StatusForbidden)
		f.send(t, http.MethodPatch, path, changes("2", map[string]any{"address": "new address"}), http.StatusForbidden)
	}
	f.send(t, http.MethodDelete, record, map[string]string{"revision": "2"}, http.StatusForbidden)
}

func (f orderFixture) checkBulkOrders(t *testing.T, seller, matID, clipID int64) {
	t.Helper()
	// A valid draft first, then a draft with an item that becomes unavailable.
	f.send(t, http.MethodPost, demoOrdersPath, orderDraft(seller, orderLine(matID, 1, 180000)), http.StatusOK)
	valid, _ := f.latest(t, 1, 180000, 1)
	productURL := fmt.Sprintf("/admin/demo-products/%d", clipID)
	f.send(t, http.MethodPatch, productURL+"/restore", map[string]string{"revision": "3"}, http.StatusOK)
	f.send(t, http.MethodPost, demoOrdersPath, orderDraft(seller, orderLine(clipID, 1, 25000)), http.StatusOK)
	invalid, _ := f.latest(t, 1, 25000, 1)
	refs := []resource.RevisionedID{
		{ID: strconv.FormatInt(valid.ID, 10), Revision: "1"},
		{ID: strconv.FormatInt(invalid.ID, 10), Revision: "2"},
	}
	command := map[string]any{"records": refs, "confirmed": true}
	const bulk = demoOrdersPath + "/bulk-actions/"
	f.send(t, http.MethodPost, bulk+"confirm", command, http.StatusConflict)
	refs[1].Revision = "1"
	f.send(t, http.MethodDelete, productURL, map[string]string{"revision": "4"}, http.StatusOK)
	localized := f
	localized.headers = f.headers.Clone()
	localized.headers.Set("X-Flint-Locale", "ru")
	reply := localized.send(t, http.MethodPost, bulk+"confirm", command, http.StatusUnprocessableEntity)
	if !strings.Contains(reply.body, "Проверьте состав заказа.") {
		t.Fatalf("missing localized availability message: %.500s", reply.body)
	}
	command["values"] = map[string]string{"reason": "other"}
	f.send(t, http.MethodPost, bulk+"cancel", command, http.StatusUnprocessableEntity)
	f.checkInvalidCancelComment(t, refs, "duplicate\x00order", "unsupported characters")
	localized.checkInvalidCancelComment(t, refs, strings.Repeat("я", 32768), "65 535 байт")
	for _, id := range []int64{valid.ID, invalid.ID} {
		order, err := model.Find[models.DemoOrder](f.setup.Context(), id)
		if err != nil || order.Status != models.OrderDraft || order.Revision != 1 {
			t.Fatalf("partial write: %+v, %v", order, err)
		}
	}
	command["values"] = map[string]string{"reason": "other", "comment": "  Closed for the season  "}
	f.send(t, http.MethodPost, bulk+"cancel", command, http.StatusOK)
	for _, id := range []int64{valid.ID, invalid.ID} {
		order, err := model.Find[models.DemoOrder](f.setup.Context(), id)
		if err != nil || order.Status != models.OrderCancelled || order.Revision != 2 || order.CancelReason != "other" ||
			order.CancelComment == nil || *order.CancelComment != "Closed for the season" {
			t.Fatalf("cancelled order: %+v, %v", order, err)
		}
	}
}

func (f orderFixture) checkInvalidCancelComment(t *testing.T, refs []resource.RevisionedID, comment, want string) {
	t.Helper()
	command := map[string]any{
		"records": refs, "confirmed": true,
		"values": map[string]string{"reason": "other", "comment": comment},
	}
	reply := f.send(t, http.MethodPost, demoOrdersPath+"/bulk-actions/cancel", command, http.StatusUnprocessableEntity)
	var problem struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(reply.body), &problem); err != nil || !strings.Contains(problem.Errors["comment"], want) {
		t.Fatalf("expected cancellation comment error containing %q, got %.500s (%v)", want, reply.body, err)
	}
}
