package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	// ErrPanelNotRegistered means this panel is unavailable in the caller's Laravel application.
	ErrPanelNotRegistered = errors.New("flint: panel is not registered")
	// ErrOperationUnavailable means the module for this operation was not installed.
	ErrOperationUnavailable = errors.New("flint: operation is unavailable")
)

// OperationScope recovers trusted host context, never a browser-specified tenant.
type OperationScope interface {
	// Current returns the stable partition for the verified principal in ctx.
	Current(ctx context.Context, principal Principal) (string, error)
	// Restore rebuilds the trusted context of partition for principal.
	Restore(ctx context.Context, principal Principal, partition string) (context.Context, error)
}

// OperationHash derives a length-prefixed SHA-256 digest of parts. The format is
// persisted by background operations, inbox idempotency and MCP stores.
func OperationHash(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part)
	}

	return hex.EncodeToString(h.Sum(nil))
}
