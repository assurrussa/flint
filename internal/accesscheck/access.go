// Package accesscheck carries an operation's RBAC decision without a transport dependency.
package accesscheck

import (
	"context"
	"errors"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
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

// mutationDecision is an optional request-level ceiling, independent of the
// permission and scope required by the particular mutation.
type mutationDecision interface {
	AllowsMutation() bool
}

// AllowsMutation reports whether a request has mutation capabilities.
// Admission, operation permissions and record scopes still have to pass.
func AllowsMutation(ctx context.Context) bool {
	decision, restricted := From(ctx).(mutationDecision)
	return !restricted || decision.AllowsMutation()
}

func IsPolicyDenial(err error) bool {
	return !errors.Is(err, rbac.ErrUnavailable) &&
		(errors.Is(err, resource.ErrForbidden) || errors.Is(err, rbac.ErrDenied))
}
