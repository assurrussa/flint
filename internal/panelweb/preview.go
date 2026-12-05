package panelweb

import "context"

type readOnlyKey struct{}

// WithReadOnly marks a panel request whose routes cannot perform writes.
func WithReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyKey{}, true)
}

// ReadOnly reports when handlers should omit mutation controls and capabilities.
func ReadOnly(ctx context.Context) bool {
	readonly, _ := ctx.Value(readOnlyKey{}).(bool)
	return readonly
}
