// Package featuregate evaluates Laravel Go feature flags fail-closed across
// Flint routes, navigation, dashboard widgets and record actions.
package featuregate

import (
	"context"
	"reflect"

	"go.laravel.com/feature"
)

// ScopeResolver resolves the caller's feature scope and evaluates a non-global flag.
type ScopeResolver func(ctx context.Context, flag feature.Definition) (any, error)

type scopeKey struct{}

// WithScope attaches a non-global feature scope resolver to ctx.
func WithScope(ctx context.Context, resolve ScopeResolver) context.Context {
	if resolve == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeKey{}, resolve)
}

// Active reports whether the named Laravel feature flag is active for ctx.
// An empty name is always active. Unregistered flags, missing app scopes,
// missing non-global scope resolvers, and evaluation errors fail closed (false).
func Active(ctx context.Context, name string) bool {
	if name == "" {
		return true
	}
	def, ok := findSafe(ctx, name)
	if !ok || def == nil {
		return false
	}
	if def.IsGlobal() {
		val, err := feature.For(feature.Global{}).ValueOf(ctx, def)
		return err == nil && isTruthy(val)
	}
	resolve, _ := ctx.Value(scopeKey{}).(ScopeResolver)
	if resolve == nil {
		return false
	}
	val, err := resolveSafe(ctx, resolve, def)
	return err == nil && isTruthy(val)
}

func findSafe(ctx context.Context, name string) (def feature.Definition, ok bool) {
	defer func() {
		if recover() != nil {
			def, ok = nil, false
		}
	}()
	return feature.Find(ctx, name)
}

func resolveSafe(ctx context.Context, resolve ScopeResolver, def feature.Definition) (val any, err error) {
	defer func() {
		if recover() != nil {
			val, err = nil, context.Canceled
		}
	}()
	return resolve(ctx, def)
}

func isTruthy(value any) bool {
	if value == nil {
		return false
	}
	v := reflect.ValueOf(value)
	return !v.IsZero()
}
