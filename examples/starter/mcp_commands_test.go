package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func seedMCPCommands(ctx context.Context, t *testing.T, p *flint.Panel, browser managedTestBrowser,
	binary, dir, password string, env []string,
) {
	t.Helper()
	const path = "/panel/settings/mcp-keys"
	body := `{"name":"Batch fixture","current":"` + password + `","resources":["demo-products","cancel-orders","my-posts"],
 "proposeUpdate":["demo-products","cancel-orders","my-posts"],"directUpdate":{"demo-products":["name"],"my-posts":["title"]},
 "bulkUpdate":{"demo-products":["name"]},"queueUpdate":{"demo-products":["name"]}}`
	data := browser.request(ctx, t, http.MethodPost, path, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, path), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Token == "" {
		t.Fatal("missing MCP batch key", err)
	}
	reader, err := p.OpenMCP(ctx, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	checkMyPosts(ctx, t, reader)
	order, err := reader.ProposeUpdate(ctx, "cancel-orders", "1", map[string]any{"reason": "customer"}, "cancel-1")
	if err != nil || order.Status != "pending" {
		t.Fatal("order proposal", order.Status, err)
	}
	applyFromPanel(ctx, t, browser, proposed{ReviewPath: order.ReviewPath})
	row, err := model.Query[models.DemoOrder]().Find(ctx, 1)
	if err != nil || row.Status != models.OrderCancelled || row.CancelReason != "customer" {
		t.Fatal("order not cancelled", err)
	}
	var ids []string
	err = db.Transaction(ctx, func(tx context.Context) error {
		for i := 1; i <= 250; i++ {
			product := models.DemoProduct{Name: fmt.Sprintf("MCP Sample %03d", i), Price: 0, Revision: 1, SellerID: 1}
			if e := model.Create(tx, &product); e != nil {
				return e
			}
			ids = append(ids, strconv.FormatInt(product.ID, 10))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	changes := make([]flint.MCPChange, 0, len(ids))
	for i, id := range ids {
		current, e := reader.Read(ctx, "demo-products", id)
		if e != nil {
			t.Fatal(e)
		}
		version, _ := current["_version"].(string)
		changes = append(changes, flint.MCPChange{
			ID: id, Version: version,
			Values: map[string]any{"name": fmt.Sprintf("MCP Verified %03d", i+1)},
		})
	}
	session := proposalSession(ctx, t, binary, dir, env, issued.Token)
	args := map[string]any{"resource": "demo-products", "requestId": "rename-250", "changes": changes, "queued": true}
	result := callMCP(ctx, t, session, "flint_update_records", args)
	var queued flint.MCPProposal
	if err = json.Unmarshal(result, &queued); err != nil || queued.Status != "queued" || queued.OperationID == "" {
		t.Fatal("MCP did not queue the batch", queued.Status, err)
	}
}

func checkMyPosts(ctx context.Context, t *testing.T, r *flint.MCPReader) {
	t.Helper()
	account, err := adminauth.FindEmail(ctx, "directory-owner@example.test")
	if err != nil {
		t.Fatal(err)
	}
	author := posts.AuthorKey(panel.AdminNamespace, strconv.FormatInt(account.ID, 10))
	own := posts.Post{Author: author, Title: "Rename me", Body: "Body stays private", Revision: 1}
	other := posts.Post{Author: "someone-else", Title: "Private post", Body: "Not for the assistant", Revision: 1}
	for _, post := range []*posts.Post{&own, &other} {
		if e := model.Create(ctx, post); e != nil {
			t.Fatal(e)
		}
	}
	if _, err = r.Read(ctx, "my-posts", strconv.FormatInt(other.ID, 10)); err == nil {
		t.Fatal("foreign post exposed")
	}
	page, err := r.List(ctx, "my-posts", resource.Query{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range page.Items {
		if len(item) != 2 || item["title"] == other.Title || item["body"] != nil {
			t.Fatal("post selection leaked private data")
		}
	}
	id := strconv.FormatInt(own.ID, 10)
	row, err := r.Read(ctx, "my-posts", id)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := row["_version"].(string)
	change := flint.MCPChange{ID: id, Version: v, Values: map[string]any{"title": "Renamed"}}
	out, err := r.Update(ctx, "my-posts", "rename-post", []flint.MCPChange{change}, false)
	if err != nil || out.Status != "applied" {
		t.Fatal("post rename", out.Status, err)
	}
	stored, err := posts.Find(ctx, author, own.ID)
	if err != nil || stored.Title != "Renamed" || stored.Revision != 2 || stored.Body != own.Body {
		t.Fatal("unexpected post content", err)
	}
}
