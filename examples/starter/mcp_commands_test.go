package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func seedMCPCommands(ctx context.Context, t *testing.T, p *flint.Panel, browser managedTestBrowser,
	binary, dir, password string, env []string,
) {
	t.Helper()
	const path = "/panel/settings/mcp-keys"
	body := `{"name":"Batch fixture","current":"` + password + `",
 "resources":["demo-products","cancel-orders","my-posts","trash-my-posts"],
 "proposeUpdate":["demo-products","cancel-orders","my-posts","trash-my-posts"],
 "directUpdate":{"demo-products":["name"],"my-posts":["title"]},
 "bulkUpdate":{"demo-products":["name"]},"queueUpdate":{"demo-products":["name"]}}`
	data := browser.request(ctx, t, http.MethodPost, path, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, path), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Token == "" {
		t.Fatal("missing MCP batch key", err)
	}
	reader, err := ext.MCP(p).Open(ctx, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	checkRevokedBatch(ctx, t, p, browser, binary, dir, env, body)
	checkMyPosts(ctx, t, reader, browser)
	order, err := reader.ProposeUpdate(ctx, "cancel-orders", "1", map[string]any{"reason": "customer"}, "cancel-1")
	if err != nil || order.Status != "pending" {
		t.Fatal("order proposal", order.Status, err)
	}
	applyFromPanel(ctx, t, browser, proposed{ReviewPath: order.ReviewPath})
	row, err := model.Query[models.DemoOrder]().Find(ctx, 1)
	if err != nil || row.Status != models.OrderCancelled || row.CancelReason != "customer" {
		t.Fatal("order not cancelled", err)
	}
	changes := seedProductChanges(ctx, t, reader, "MCP")
	session := proposalSession(ctx, t, binary, dir, env, issued.Token)
	args := map[string]any{"resource": "demo-products", "requestId": "rename-250", "changes": changes, "queued": true}
	result := callMCP(ctx, t, session, "flint_update_records", args)
	var queued flint.MCPProposal
	if err = json.Unmarshal(result, &queued); err != nil || queued.Status != "queued" || queued.OperationID == "" {
		t.Fatal("MCP did not queue the batch", queued.Status, err)
	}
}

func seedProductChanges(ctx context.Context, t *testing.T, reader *flint.MCPReader, prefix string) []flint.MCPChange {
	t.Helper()
	var ids []string
	err := db.Transaction(ctx, func(tx context.Context) error {
		for i := 1; i <= 250; i++ {
			product := models.DemoProduct{Name: fmt.Sprintf("%s Sample %03d", prefix, i), Price: 0, Revision: 1, SellerID: 1}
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
			Values: map[string]any{"name": fmt.Sprintf("%s Verified %03d", prefix, i+1)},
		})
	}
	return changes
}

func checkRevokedBatch(ctx context.Context, t *testing.T, p *flint.Panel, browser managedTestBrowser,
	binary, dir string, env []string, body string,
) {
	t.Helper()
	const path = "/panel/settings/mcp-keys"
	revoked := strings.Replace(body, "Batch fixture", "Revoked batch", 1)
	data := browser.request(ctx, t, http.MethodPost, path, strings.NewReader(revoked),
		"application/json", browser.csrf(ctx, t, path), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
		Key   struct {
			RevokeURL string `json:"revokeUrl"`
		} `json:"key"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Key.RevokeURL == "" {
		t.Fatal("missing revoke action", err)
	}
	reader, err := ext.MCP(p).Open(ctx, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	changes := seedProductChanges(ctx, t, reader, "Revoked")
	queued, err := reader.Update(ctx, "demo-products", "partial-250", changes, true)
	if err != nil || queued.Status != "queued" {
		t.Fatal("missing partial batch", queued.Status, err)
	}
	// Each invocation starts a fresh application with the same private database.
	run := func() {
		t.Helper()
		job, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		// #nosec G204 G702 -- same local Starter test build as the MCP subprocess.
		cmd := exec.CommandContext(job, binary, "queue:work", "--sleep=1", "--max-jobs=1")
		cmd.Env, cmd.Dir = env, dir
		if err := cmd.Run(); err != nil {
			t.Fatal("batch worker", err)
		}
		for prefix, want := range map[string]int{"Revoked Verified %": 100, "Revoked Sample %": 150} {
			revision := 1
			if want == 100 {
				revision = 2
			}
			got, err := db.Table("demo_products").WhereLike("name", prefix, false).WhereEq("revision", revision).Count(ctx)
			if err != nil || got != want {
				t.Fatalf("batch %s: got %d want %d: %v", prefix, got, want, err)
			}
		}
	}
	run()
	browser.request(ctx, t, http.MethodPost, issued.Key.RevokeURL, strings.NewReader("{}"), "application/json",
		browser.csrf(ctx, t, path), http.StatusOK)
	run()
}

func checkMyPosts(ctx context.Context, t *testing.T, r *flint.MCPReader, browser managedTestBrowser) {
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
	for _, term := range []string{"name me", other.Title} {
		filtered, e := r.List(ctx, "my-posts", resource.Query{Filters: map[string]string{"title": term}})
		if e != nil || term == other.Title && len(filtered.Items) != 0 ||
			term != other.Title && (len(filtered.Items) != 1 || filtered.Items[0]["title"] != own.Title) {
			t.Fatal("scoped title filter", e)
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
	checkPostTrash(ctx, t, r, browser, stored, other)
}

func checkPostTrash(ctx context.Context, t *testing.T, r *flint.MCPReader, browser managedTestBrowser, own, other posts.Post) {
	t.Helper()
	const key = "trash-my-posts"
	trash := func(id int64, request string) (flint.MCPProposal, error) {
		return r.ProposeUpdate(ctx, key, strconv.FormatInt(id, 10), map[string]any{"state": "trash"}, request)
	}
	if _, err := trash(other.ID, "foreign"); err == nil {
		t.Fatal("accepted another author's post")
	}
	proposal, err := trash(own.ID, "trash-post")
	if err != nil || proposal.Status != "pending" {
		t.Fatal("missing trash review", proposal.Status, err)
	}
	if _, err = posts.Find(ctx, own.Author, own.ID); err != nil {
		t.Fatal("post removed before approval", err)
	}
	applyFromPanel(ctx, t, browser, proposed{ReviewPath: proposal.ReviewPath})
	again, err := trash(own.ID, "trash-post")
	if err != nil || again.Status != "applied" || again.ProposalID != proposal.ProposalID {
		t.Fatal("trash replay", again.Status, err)
	}
	row, err := model.Query[posts.Post]().Find(ctx, own.ID)
	if err != nil || row.DeletedAt == nil || row.Revision != own.Revision+1 || row.Body != own.Body {
		t.Fatal("expected one reversible deletion", err)
	}
}
