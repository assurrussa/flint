package flint_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ai"
	"github.com/assurrussa/flint/resource"
)

func TestAIPanelSectionDraftRequiresOwnerAndFreshRevision(t *testing.T) {
	calls := 0
	revision := "1"
	allowed := true
	section := flint.MCPSection{
		Title: "My writing",
		Authorize: func(_ context.Context, op resource.Operation) error {
			if !allowed || op != resource.List {
				return resource.ErrForbidden
			}
			return nil
		},
		Read: func(_ context.Context, id string) (flint.MCPSectionRecord, error) {
			if id != "own" {
				return flint.MCPSectionRecord{}, resource.ErrNotFound
			}
			return flint.MCPSectionRecord{
				ID: id, Revision: revision, Values: map[string]any{"body": "published", "private": "secret"},
			}, nil
		},
	}
	provider := ai.Provider("test", func(_ context.Context, in ai.Input) (string, error) {
		calls++
		if in.Text != "published" {
			t.Fatal("unexpected disclosure")
		}
		if calls == 2 {
			revision = "2"
		}
		if calls == 3 {
			allowed = false
		}
		return "draft", nil
	}).Allow("writing", "body")
	mod := ai.New(ai.Config{
		Sections:  map[string]ai.Section{"writing": {Permission: flint.MCPUse, Source: section}},
		Providers: []ai.ProviderConfig{provider},
		Tools:     []ai.Tool{ai.Action("writing", "body", "summarize")},
		Authorize: func(context.Context, ai.Tool, string) error { return nil },
	})
	f := proposalPanelModules(nil, []flint.Module{mod})
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	f.bootstrapProposal(t, nil)
	const path = "/panel/ai/draft"
	const payload = `{"id":"own","tool":{"resource":"writing","field":"body","task":"summarize"}}`
	f.permissions(t, flint.MCPUse, flint.MCPPropose, "ai.use")
	f.post(t, f.cookie, path, strings.Replace(payload, "own", "other", 1)).AssertStatus(http.StatusForbidden)
	f.post(t, f.cookie, path, strings.Replace(payload, "body", "private", 1)).AssertStatus(http.StatusUnprocessableEntity)
	if calls != 0 {
		t.Fatal("unauthorized post reached provider")
	}
	f.post(t, f.cookie, path, payload).AssertOK()
	f.post(t, f.cookie, path, payload).AssertStatus(http.StatusConflict)
	f.post(t, f.cookie, path, payload).AssertStatus(http.StatusForbidden)
	f.post(t, f.cookie, path, payload).AssertStatus(http.StatusForbidden)
	if calls != 3 {
		t.Fatal("unexpected model calls", calls)
	}
}

func TestAIPanelDraftAndCorrection(t *testing.T) {
	calls := 0
	provider := ai.Provider("test", func(_ context.Context, input ai.Input) (string, error) {
		calls++
		if input.Text != "original" || input.Task != "rewrite" {
			t.Fatal("unexpected provider input")
		}
		return "reviewed", nil
	}).Allow(exportKey, "name")
	mod := ai.New(ai.Config{
		Providers: []ai.ProviderConfig{provider},
		Tools:     []ai.Tool{ai.Action(exportKey, "name", "rewrite").Review()},
		Authorize: func(context.Context, ai.Tool, string) error { return nil },
	})
	f := proposalPanelModules(nil, []flint.Module{mod})
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	opts.Migrations = f.journal.Migrations()
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	f.app = laraveltest.New(t, opts)
	f.bootstrapProposal(t, nil)
	ctx := f.app.Context()
	for i, team := range []string{"north", "south"} {
		row := db.Values{"id": i + 1, "name": "original", "price": 1, "revision": 1, "team": team, "secret": "private-note"}
		if i == 1 {
			row["name"] = "other"
		}
		if err := db.Table("history_products").Insert(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/panel/ai/draft"
	const confirm = "/panel/ai/confirm"
	key := map[string]string{"resource": exportKey, "field": "name", "task": "rewrite"}
	draftRequest := func(id string) string {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"id": id, "tool": key})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	payload := draftRequest("1")
	f.post(t, f.cookie, path, payload).AssertStatus(http.StatusForbidden)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, "ai.use")
	f.post(t, f.cookie, path, draftRequest("2")).AssertStatus(http.StatusForbidden)
	if calls != 0 {
		t.Fatal("sent data outside selected scope")
	}
	response := f.post(t, f.cookie, path, payload).AssertOK()
	var draft struct {
		Text    string `json:"text"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(response.Body), &draft); err != nil ||
		draft.Text != "reviewed" || draft.Version == "" || strings.Contains(response.Body, "private-note") {
		t.Fatalf("unexpected reply: %v", err)
	}
	check := func(name string, revision int64) {
		t.Helper()
		saved, err := model.Query[historyProduct]().Find(ctx, 1)
		if err != nil || saved.Name != name || saved.Revision != revision {
			t.Fatalf("saved %q revision %d, error %v", saved.Name, saved.Revision, err)
		}
	}
	check("original", 1)
	body, err := json.Marshal(map[string]any{
		"id": "1", "tool": key, "confirmed": true, "version": draft.Version, "text": draft.Text,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.permissions(t, flint.MCPUse, flint.MCPPropose)
	f.post(t, f.cookie, confirm, string(body)).AssertStatus(http.StatusForbidden)
	check("original", 1)
	f.permissions(t, flint.MCPUse, flint.MCPPropose, "ai.use")
	f.post(t, f.cookie, confirm, string(body)).AssertOK()
	f.post(t, f.cookie, confirm, string(body)).AssertStatus(http.StatusConflict)
	check("reviewed", 2)
	if calls != 1 {
		t.Fatalf("provider called %d times", calls)
	}
}
