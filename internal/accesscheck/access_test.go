package accesscheck

import (
	"context"
	"testing"

	"github.com/assurrussa/flint/internal/rbac"
)

type allowDecision struct{}

func (allowDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) { return nil, nil }
func (allowDecision) Check(context.Context, string, ...rbac.ScopeRef) error   { return nil }

type readDecision struct{ allowDecision }

func (readDecision) AllowsMutation() bool { return false }

func TestMutationCeilingDoesNotRemoveReadPermissions(t *testing.T) {
	ctx := context.Background()
	if !AllowsMutation(ctx) || !AllowsMutation(Bind(ctx, allowDecision{})) {
		t.Fatal("ordinary requests changed their mutation policy")
	}

	restricted := Bind(ctx, readDecision{})
	if AllowsMutation(restricted) {
		t.Fatal("restricted request was allowed to mutate")
	}
	if err := From(restricted).Check(restricted, "catalog.update"); err != nil {
		t.Fatal("read-only presentation still needs to inspect the selected grant:", err)
	}
}
