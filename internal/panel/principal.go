// Package panel defines the transport-independent identity of a panel account.
package panel

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"regexp"
	"strings"

	"go.laravel.com/auth"
)

// LaravelNamespace identifies accounts obtained by the built-in host adapter.
const (
	LaravelNamespace = "laravel"
	AdminNamespace   = "flint-admin"
)

const (
	maxNamespaceBytes = 128
	maxSubjectBytes   = 4096
)

// Principal identifies a stable panel account within its identity namespace.
type Principal struct {
	// Namespace identifies the account source and is stable across transports.
	Namespace string
	// Subject is the exact account ID supplied by that source.
	Subject string
}

var (
	namespacePattern = regexp.MustCompile(`^[a-z0-9._-]+$`)
	keyEncoding      = base32.StdEncoding.WithPadding(base32.NoPadding)
)

// Valid reports whether p is a structurally valid identity, including identities
// from the built-in adapters. The caller still has to authenticate the actor.
func (p Principal) Valid() bool {
	return len(p.Namespace) <= maxNamespaceBytes && len(p.Subject) <= maxSubjectBytes &&
		namespacePattern.MatchString(p.Namespace) && strings.TrimSpace(p.Subject) != ""
}

// ValidExternal reports whether p can be returned by an external identity adapter.
func (p Principal) ValidExternal() bool {
	return p.Valid() && p.Namespace != LaravelNamespace && p.Namespace != AdminNamespace
}

type principalKey struct{}

// WithPrincipal associates a principal with ctx. Pass a zero principal to clear it.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

// PrincipalFrom returns the principal associated with ctx, when present.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok && principal != (Principal{})
}

// PreferenceKey returns a preference store key for a validated principal. A zero
// principal has no preferences. The legacy Laravel namespace keeps its existing
// keys. Other namespaces use a versioned encoding distinct from legacy hex.
func PreferenceKey(principal Principal) string {
	if principal == (Principal{}) {
		return ""
	}
	if principal.Namespace == LaravelNamespace {
		sum := sha256.Sum256([]byte(principal.Subject))
		return hex.EncodeToString(sum[:])
	}

	payload := make([]byte, 0, 8+len(principal.Namespace)+len(principal.Subject))
	payload = appendKeyPart(payload, principal.Namespace)
	payload = appendKeyPart(payload, principal.Subject)
	sum := sha256.Sum256(payload)

	return "p1" + strings.ToLower(keyEncoding.EncodeToString(sum[:]))
}

func appendKeyPart(dst []byte, value string) []byte {
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(value)))
	return append(dst, value...)
}

// VerifiedPrincipal requires a valid identity bound by the caller.
func VerifiedPrincipal(ctx context.Context) (Principal, error) {
	principal, ok := PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return Principal{}, auth.ErrUnauthenticated
	}

	return principal, nil
}
