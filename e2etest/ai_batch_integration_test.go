package e2etest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/ai"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func TestAIPanelReviewChecksEachRowBeforeDisclosure(t *testing.T) {
	t.Parallel()
	var calls []ai.Input
	provider := ai.Provider("local", func(_ context.Context, in ai.Input) (string, error) {
		calls = append(calls, in)
		return "Draft", nil
	}).Allow(exportKey, "name")
	mod := ai.New(ai.Config{
		Tools: []ai.Tool{
			ai.Action(exportKey, "name", "rewrite").ReviewBatch(),
			ai.Translate(exportKey, "name", "en"),
		},
		Providers: []ai.ProviderConfig{provider},
		Authorize: func(context.Context, ai.Tool, string) error { return nil },
	})
	f := proposalPanelModules(nil, []flint.Module{mod})
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	f.bootstrapProposal(t, nil)
	f.permissions(t, "ai.use")
	f.denyUpdateID = 2
	for i, name := range []string{"First", "Second"} {
		row := db.Values{"id": i + 1, "name": name, "revision": 1, "team": "north", "secret": "hidden", "price": 1}
		if err := db.Table("history_products").Insert(f.app.Context(), row); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/panel/ai/draft"
	const field = `{"tool":{"resource":"` + exportKey + `","field":"name","task":"`
	const review = field + `rewrite"},`
	f.post(t, f.cookie, path, review+`"id":"2"}`).AssertStatus(http.StatusForbidden)
	f.post(t, f.cookie, path, review+`"records":[{"id":"1"},{"id":"2"}]}`).AssertStatus(http.StatusForbidden)
	f.change(t, access.Change{Operation: access.PutRole, Role: access.Role{
		ID: "editor", Name: "Editor", Permissions: []string{flint.ResourcePermission(exportKey, resource.List)},
	}})
	f.post(t, f.cookie, path, review+`"id":"1"}`).AssertStatus(http.StatusForbidden)
	if len(calls) != 0 {
		t.Fatal("model received data before edit authorization", calls)
	}
	f.post(t, f.cookie, path, field+`translate"},"id":"2","locale":"en"}`).AssertOK()
	if len(calls) != 1 || calls[0] != (ai.Input{Task: "translate", Locale: "en", Text: "Second"}) {
		t.Fatal("read-only translation was not isolated", calls)
	}
}

func TestAIPanelBatchRequiresOneFreshConfirmation(t *testing.T) {
	t.Parallel()
	calls := 0
	provider := ai.Provider("batch", func(_ context.Context, in ai.Input) (string, error) {
		calls++
		return "Reviewed " + in.Text, nil
	}).Allow(exportKey, "name")
	tool := ai.Action(exportKey, "name", "rewrite").ReviewBatch()
	mod := ai.New(ai.Config{
		Tools: []ai.Tool{tool}, Providers: []ai.ProviderConfig{provider},
		Authorize: func(context.Context, ai.Tool, string) error { return nil },
	})
	f := proposalPanelModules(nil, []flint.Module{mod})
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	f.bootstrapProposal(t, nil)
	f.permissions(t, mcp.Use, mcp.Propose, "ai.use")
	const table = "history_products"
	for i, name := range []string{"First", "Second"} {
		values := db.Values{"id": i + 1, "name": name, "revision": 1, "team": "north", "secret": "hidden", "price": 1}
		if err := db.Table(table).Insert(f.app.Context(), values); err != nil {
			t.Fatal(err)
		}
	}
	payload := func(records []map[string]string, confirmed bool) string {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"tool":    map[string]string{"field": tool.Field, "resource": tool.Resource, "task": tool.Task},
			"records": records, "confirmed": confirmed,
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	draft := payload([]map[string]string{{"id": "1"}, {"id": "2"}}, false)
	const confirm = "/panel/ai/confirm"
	f.post(t, f.cookie, confirm, draft).AssertStatus(http.StatusUnprocessableEntity)
	result := f.post(t, f.cookie, "/panel/ai/draft", draft).AssertOK()
	var response struct {
		Records []map[string]string  `json:"records"`
		Changes []mcp.ProposalChange `json:"changes"`
	}
	if err := json.Unmarshal([]byte(result.Body), &response); err != nil || len(response.Records) != 2 ||
		len(response.Changes) != 2 || response.Changes[1].Field != "2.name" {
		t.Fatal("missing batch review", err, result.Body)
	}
	accept := payload(response.Records, true)
	response.Records[1]["version"] = "stale"
	f.post(t, f.cookie, confirm, payload(response.Records, true)).AssertStatus(http.StatusConflict)
	f.app.AssertDatabaseHas(table, db.Values{"id": 1, "name": "First", "revision": 1})
	f.app.AssertDatabaseHas(table, db.Values{"id": 2, "name": "Second", "revision": 1})
	f.post(t, f.cookie, confirm, accept).AssertOK()
	f.post(t, f.cookie, confirm, accept).AssertStatus(http.StatusConflict)
	f.app.AssertDatabaseHas(table, db.Values{"id": 1, "name": "Reviewed First", "revision": 2})
	f.app.AssertDatabaseHas(table, db.Values{"id": 2, "name": "Reviewed Second", "revision": 2})
	if calls != 2 {
		t.Fatal("a confirmation generated a new suggestion")
	}
}
