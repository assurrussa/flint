// Package accesscheck carries an operation's RBAC decision without a transport dependency.
package accesscheck

import (
	"context"

	"github.com/assurrussa/flint/internal/rbac"
)

type key struct{}

// Decision checks permissions against one published generation.
type Decision interface {
	Grants(ctx context.Context, key string) ([]rbac.ScopeRef, error)
	Check(ctx context.Context, key string, scopes ...rbac.ScopeRef) error
}

// Bind installs the decision for the current operation.
func Bind(ctx context.Context, decision Decision) context.Context {
	return context.WithValue(ctx, key{}, decision)
}

// From returns the current operation's decision, if RBAC is enabled.
func From(ctx context.Context) Decision {
	decision, _ := ctx.Value(key{}).(Decision)
	return decision
}
