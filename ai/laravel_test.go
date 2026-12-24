//nolint:testpackage // Exercise native Laravel AI SDK providers against internal sampleOperations.
package ai

import (
	"context"
	"errors"
	"fmt"
	"testing"

	laravel "go.laravel.com"
	laravelai "go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestLaravelAgentProviderUsesNativeAISDKAndEnforcesAllowlist(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	fake := aitest.New(client)
	agent := laravelai.Agent("flint-translator").Instructions("Translate faithfully.")
	aitest.ForAgent(fake, agent, aitest.Text("Переведённый заголовок"))

	tool := Translate("posts", "title", "ru")
	cfg := Config{
		Tools: []Tool{tool},
		Authorize: func(context.Context, Tool, string) error {
			return nil
		},
		Providers: []ProviderConfig{
			LaravelAgent("laravel-agent", agent, func(in Input) string {
				return fmt.Sprintf("Translate (%s): %s", in.Locale, in.Text)
			}).Allow("posts", "title"),
		},
	}
	if err := cfg.validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	ops := &sampleOperations{}
	got, err := cfg.run(client.Context(), ops, tool, request{ID: "1", Locale: "ru"}, false)
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}
	if got.Text != "Переведённый заголовок" {
		t.Fatalf("got %q, want translated text", got.Text)
	}
	fake.AssertPromptedCount(1)

	// Disallowed fields must still be blocked fail-closed.
	blocked := Action("posts", "body", "summarize")
	cfg.Tools = append(cfg.Tools, blocked)
	if err := cfg.validate(); err == nil {
		t.Fatal("expected error when no provider allows posts.body")
	}
}

func TestLaravelPromptProviderSupportsReviewAndRevocation(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	fake := aitest.New(client)
	fake.Respond(aitest.Text("draft"))

	tool := Action("posts", "title", "rewrite").Review()
	allowed := true
	cfg := Config{
		Tools: []Tool{tool},
		Authorize: func(context.Context, Tool, string) error {
			if !allowed {
				return resource.ErrForbidden
			}
			return nil
		},
		Providers: []ProviderConfig{
			LaravelPrompt("laravel-prompt", func(in Input) laravelai.Pending[string] {
				return laravelai.Prompt("Rewrite: " + in.Text)
			}).Allow("posts", "title"),
		},
	}
	if err := cfg.validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	ops := &sampleOperations{}
	got, err := cfg.run(client.Context(), ops, tool, request{ID: "1"}, false)
	if err != nil {
		t.Fatalf("unexpected draft error: %v", err)
	}
	if got.Text != "draft" || ops.prepared != 1 || ops.applied != 0 {
		t.Fatalf("unexpected draft reply: %+v (prepared=%d applied=%d)", got, ops.prepared, ops.applied)
	}
	fake.AssertPromptedCount(1)

	allowed = false
	if _, err := cfg.run(client.Context(), ops, tool, request{ID: "1"}, false); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden after revocation, got %v", err)
	}
}

func TestLaravelProvidersValidateNilBuildersAndIsolateRequestContext(t *testing.T) {
	agent := laravelai.Agent("flint-check")
	cfgNilAgent := Config{
		Tools:     []Tool{Action("posts", "title", "rewrite")},
		Authorize: func(context.Context, Tool, string) error { return nil },
		Providers: []ProviderConfig{LaravelAgent("nil-agent", agent, nil).Allow("posts", "title")},
	}
	if err := cfgNilAgent.validate(); err == nil {
		t.Fatal("expected nil buildPrompt in LaravelAgent to fail validation")
	}

	cfgNilPrompt := Config{
		Tools:     []Tool{Action("posts", "title", "rewrite")},
		Authorize: func(context.Context, Tool, string) error { return nil },
		Providers: []ProviderConfig{LaravelPrompt("nil-prompt", nil).Allow("posts", "title")},
	}
	if err := cfgNilPrompt.validate(); err == nil {
		t.Fatal("expected nil build in LaravelPrompt to fail validation")
	}

	type secretKey struct{}
	app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{"APP_NAME": "FlintIsolated"}))
	reqCtx := context.WithValue(app.Context(), secretKey{}, "top-secret-principal")
	reqCtx = flint.WithPrincipal(reqCtx, flint.Principal{Namespace: "admin", Subject: "owner-1"})
	isolated := isolatedLaravelContext(context.Background(), reqCtx)
	if isolated.Value(secretKey{}) != nil {
		t.Fatal("expected isolatedLaravelContext to strip non-Laravel request context values")
	}
	if _, ok := flint.PrincipalFrom(isolated); ok {
		t.Fatal("expected isolatedLaravelContext to strip Flint principal")
	}
	if got := config.From(isolated).App.Name; got != "FlintIsolated" {
		t.Fatalf("expected Laravel config to survive isolation, got %q", got)
	}
}
