package accesscheck_test

import (
	"context"
	"testing"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
)

type allowDecision struct{}

func (allowDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) { return nil, nil }
func (allowDecision) Check(context.Context, string, ...rbac.ScopeRef) error   { return nil }

type readDecision struct{ allowDecision }

func (readDecision) AllowsMutation() bool { return false }

func TestMutationCeilingDoesNotRemoveReadPermissions(t *testing.T) {
	ctx := context.Background()
	if !accesscheck.AllowsMutation(ctx) || !accesscheck.AllowsMutation(accesscheck.Bind(ctx, allowDecision{})) {
		t.Fatal("ordinary requests changed their mutation policy")
	}

	restricted := accesscheck.Bind(ctx, readDecision{})
	if accesscheck.AllowsMutation(restricted) {
		t.Fatal("restricted request was allowed to mutate")
	}
	if err := accesscheck.From(restricted).Check(restricted, "catalog.update"); err != nil {
		t.Fatal("read-only presentation still needs to inspect the selected grant:", err)
	}
}
