//nolint:testpackage // Exercise provider isolation without publishing the internal operations interface.
package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type sampleOperations struct {
	applied, prepared int
}

func (*sampleOperations) Read(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"title": "original", "_version": "v1", "private": "confidential"}, nil
}

func (s *sampleOperations) Prepare(_ context.Context, key string, changes []flint.MCPChange) (flint.AgentCommand, error) {
	s.prepared++
	if key != "posts" || len(changes) != 1 || changes[0].ID != "1" || changes[0].Version != "v1" ||
		len(changes[0].Values) != 1 || changes[0].Values["title"] != "draft" {
		return flint.AgentCommand{}, flint.ErrMCPConflict
	}
	return flint.AgentCommand{}, nil
}

func (s *sampleOperations) Apply(context.Context, flint.AgentCommand) error { s.applied++; return nil }

func TestModelBoundaries(t *testing.T) {
	type secret struct{}
	ctx := context.WithValue(t.Context(), secret{}, "authenticated")
	ops := &sampleOperations{}
	allowed := true
	check := func(context.Context, Tool, string) error {
		if !allowed {
			return resource.ErrForbidden
		}
		return nil
	}
	calls := 0
	generate := func(ctx context.Context, in Input) (string, error) {
		calls++
		if ctx.Value(secret{}) != nil || in.Text != "original" || in.Locale != "en" || in.Task != "translate" {
			t.Fatal("unexpected model context")
		}
		return "draft", nil
	}
	tool := Translate("posts", "title", "en")
	cfg := Config{Tools: []Tool{tool}, Authorize: check, Providers: []ProviderConfig{
		Provider("local", func(context.Context, Input) (string, error) { return "", errors.New("unavailable") }).
			Allow("posts", "title"),
		Provider("cloud", generate).Allow("posts", "body"),
	}}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	q := request{ID: "1", Locale: "en"}
	if _, err := cfg.run(ctx, ops, tool, q, false); !errors.Is(err, errUnavailable) || calls != 0 {
		t.Fatal("fallback widened access")
	}
	cfg.Providers[1] = cfg.Providers[1].Allow("posts", "title")
	got, err := cfg.run(ctx, ops, tool, q, false)
	if err != nil || got.Text != "draft" || calls != 1 || ops.applied != 0 || ops.prepared != 0 {
		t.Fatalf("unexpected draft: %#v, %v", got, err)
	}
	cfg.Providers[0].generate = func(context.Context, Input) (string, error) { allowed = false; return "hidden", nil }
	if result, err := cfg.run(ctx, ops, tool, q, false); !errors.Is(err, resource.ErrForbidden) || result.Text != "" {
		t.Fatal("result disclosed after revocation")
	}
	if validRequest(tool, request{Locale: "fr"}, false) ||
		validRequest(tool, request{Confirmed: true, Locale: "en", Text: "draft", Version: "v1"}, true) {
		t.Fatal("undeclared task accepted")
	}
}

func TestDraftRequiresSeparateHumanConfirmation(t *testing.T) {
	ops := &sampleOperations{}
	tool := Action("posts", "title", "rewrite").Review()
	cfg := Config{
		Tools: []Tool{tool}, Authorize: func(context.Context, Tool, string) error { return nil },
		Providers: []ProviderConfig{Provider("local", func(context.Context, Input) (string, error) { return "draft", nil }).
			Allow("posts", "title")},
	}
	q := request{ID: "1"}
	got, err := cfg.run(t.Context(), ops, tool, q, false)
	if err != nil || ops.applied != 0 || ops.prepared != 1 {
		t.Fatalf("unexpected prepare: %v", err)
	}
	q.Version, q.Text = got.Version, got.Text
	if validRequest(tool, q, true) {
		t.Fatal("missing confirmation accepted")
	}
	q.Confirmed = true
	if !validRequest(tool, q, true) || validRequest(tool, q, false) {
		t.Fatal("routes overlapped")
	}
	if _, err = cfg.run(t.Context(), ops, tool, q, true); err != nil || ops.applied != 1 || ops.prepared != 2 {
		t.Fatalf("confirmation was not rechecked: %v", err)
	}
	q.Version = "stale"
	if _, err = cfg.run(t.Context(), ops, tool, q, true); !errors.Is(err, flint.ErrMCPConflict) || ops.applied != 1 {
		t.Fatal("ignored conflicting version")
	}
}

func TestStableToolIdentity(t *testing.T) {
	rewrite := Action("posts", "title", "rewrite").Review()
	other := Action("posts", "body", "rewrite").Review()
	cfg := Config{
		Tools: []Tool{other, rewrite},
		Providers: []ProviderConfig{Provider("local", func(context.Context, Input) (string, error) {
			return "example", nil
		}).Allow("posts", "title", "body")},
		Authorize: func(context.Context, Tool, string) error { return nil },
	}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	if got, found := cfg.lookup(rewrite.ref()); !found || got.Field != "title" {
		t.Fatal("reordering redirected an earlier confirmation")
	}
	cfg.Tools = cfg.Tools[:1]
	if _, found := cfg.lookup(rewrite.ref()); found {
		t.Fatal("removed tool still resolved")
	}
	cfg.Tools = append(cfg.Tools, other)
	if cfg.validate() == nil {
		t.Fatal("ambiguous tool configuration was accepted")
	}
}

func TestProviderSettingsCanOnlyNarrowAccess(t *testing.T) {
	tool := Translate("posts", "title", "en")
	enabled, called := false, false
	model := func(context.Context, Input) (string, error) {
		called = true
		enabled = false // simulate revocation while waiting for this provider
		return "sample", nil
	}
	policy := func(context.Context, Tool, string) bool { return enabled }
	cfg := Config{
		Tools: []Tool{tool}, Authorize: func(context.Context, Tool, string) error { return nil },
		Providers: []ProviderConfig{Provider("private", model).Allow("posts", "title").When(policy)},
	}
	q := request{ID: "1", Locale: "en"}
	if _, err := cfg.run(t.Context(), &sampleOperations{}, tool, q, false); !errors.Is(err, errUnavailable) || called {
		t.Fatal("disabled provider received a request")
	}
	enabled = true
	got, err := cfg.run(t.Context(), &sampleOperations{}, tool, q, false)
	if !errors.Is(err, resource.ErrForbidden) || got.Text != "" || !called {
		t.Fatal("returned output after revocation")
	}
	cfg.Providers[0] = Provider("private", model).Allow("posts", "body").When(policy)
	if cfg.validate() == nil {
		t.Fatal("administrator widened the source allowlist")
	}
}
