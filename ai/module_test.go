//nolint:testpackage // Exercise provider isolation without publishing the internal operations interface.
package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

type sampleOperations struct {
	applied, prepared int
}

func (*sampleOperations) Read(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"title": "original", "_version": "v1", "private": "confidential"}, nil
}

func (s *sampleOperations) ReadForReview(ctx context.Context, key, id string) (map[string]any, error) {
	return s.Read(ctx, key, id)
}

func (s *sampleOperations) Prepare(_ context.Context, key string, changes []mcp.Change) (mcp.AgentCommand, error) {
	s.prepared++
	if key != "posts" || len(changes) != 1 || changes[0].ID != "1" || changes[0].Version != "v1" ||
		len(changes[0].Values) != 1 || changes[0].Values["title"] != "draft" {
		return mcp.AgentCommand{}, mcp.ErrConflict
	}
	return mcp.AgentCommand{}, nil
}

func (s *sampleOperations) Apply(context.Context, mcp.AgentCommand) error { s.applied++; return nil }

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
	if _, err = cfg.run(t.Context(), ops, tool, q, true); !errors.Is(err, mcp.ErrConflict) || ops.applied != 1 {
		t.Fatal("ignored conflicting version")
	}
}

func TestReviewRejectsRevokedProviderDespiteAvailableFallback(t *testing.T) {
	ops := &sampleOperations{}
	tool := Action("posts", "title", "rewrite").Review()
	cfg := Config{
		Tools: []Tool{tool}, Authorize: func(context.Context, Tool, string) error { return nil },
		Providers: []ProviderConfig{
			Provider("first", func(context.Context, Input) (string, error) { return "draft", nil }).
				Allow("posts", "title").When(func(context.Context, Tool, string) bool { return ops.prepared == 0 }),
			Provider("fallback", func(context.Context, Input) (string, error) {
				t.Fatal("retried generation after revocation")
				return "", nil
			}).Allow("posts", "title"),
		},
	}
	got, err := cfg.run(t.Context(), ops, tool, request{ID: "1"}, false)
	if !errors.Is(err, resource.ErrForbidden) || got.Text != "" || got.Version != "" || len(got.Changes) != 0 ||
		ops.prepared != 1 || ops.applied != 0 {
		t.Fatalf("unexpected review after revocation: %+v, %v", got, err)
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

type changingPermissions struct {
	sampleOperations
	reads     int
	revokeAt  int
	permitted bool
}

func (s *changingPermissions) Read(ctx context.Context, key, id string) (map[string]any, error) {
	s.reads++
	if s.reads == s.revokeAt {
		s.permitted = false
	}
	return s.sampleOperations.Read(ctx, key, id)
}

func TestRevocationDuringSourceRead(t *testing.T) {
	for _, host := range []bool{false, true} {
		for _, at := range []int{2, 3} {
			ops := &changingPermissions{permitted: true, revokeAt: at}
			calls := 0
			model := func(context.Context, Input) (string, error) {
				calls++
				return "draft", nil
			}
			tool := Translate("posts", "title", "en")
			provider := Provider("local", model).Allow("posts", "title").
				When(func(context.Context, Tool, string) bool { return host || ops.permitted })
			cfg := Config{
				Providers: []ProviderConfig{provider}, Tools: []Tool{tool},
				Authorize: func(context.Context, Tool, string) error {
					if host && !ops.permitted {
						return resource.ErrForbidden
					}
					return nil
				},
			}
			got, err := cfg.run(t.Context(), ops, tool, request{ID: "1", Locale: "en"}, false)
			if !errors.Is(err, resource.ErrForbidden) || got.Text != "" || calls != at-2 {
				t.Fatalf("host=%t read=%d provider calls=%d draft=%q err=%v", host, at, calls, got.Text, err)
			}
		}
	}
}

type discoveryGrant struct{ permissions map[string]bool }

func (g discoveryGrant) Grants(_ context.Context, key string) ([]access.ScopeRef, error) {
	if g.permissions[key] {
		return []access.ScopeRef{{Kind: "team", ID: "north"}}, nil
	}
	return nil, nil
}

func (g discoveryGrant) Check(_ context.Context, key string, scopes ...access.ScopeRef) error {
	if !g.permissions[key] || len(scopes) != 1 || scopes[0].ID != "north" {
		return resource.ErrForbidden
	}
	return nil
}

func TestAssistantHidesUnavailableTools(t *testing.T) {
	g := discoveryGrant{permissions: map[string]bool{flint.ResourcePermission("posts", resource.List): true}}
	ctx := accesscheck.Bind(t.Context(), g)
	cfg := Config{
		Tools: []Tool{
			Translate("posts", "title", "en"), Action("posts", "body", "summarize"),
			Action("posts", "title", "rewrite").Review(), Action("private", "title", "summarize"),
		},
		Providers: []ProviderConfig{Provider("local", nil).Allow("posts", "title", "body").Allow("private", "title")},
		Authorize: func(_ context.Context, tool Tool, id string) error {
			if id != "" || tool.Field == "body" {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	got := cfg.visibleTools(ctx)
	if len(got) != 1 || got[0].ref() != cfg.Tools[0].ref() {
		t.Fatalf("unexpected tool metadata: %+v", got)
	}
	cfg.Providers[0] = cfg.Providers[0].When(func(context.Context, Tool, string) bool { return false })
	if len(cfg.visibleTools(ctx)) != 0 {
		t.Fatal("provider restriction did not hide the tool")
	}
}
