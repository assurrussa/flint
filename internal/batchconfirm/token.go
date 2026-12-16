// Package batchconfirm signs and verifies short-lived confirmation tokens for batch edits.
package batchconfirm

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

// Lifetime bounds how long a preview confirmation remains valid for apply.
const Lifetime = 15 * time.Minute

const (
	headerSize = 8 + 16
	bodySize   = headerSize + sha256.Size
	tokenSize  = bodySize + sha256.Size
	domain     = "flint/batch-edit/v1/"
)

var (
	// ErrInvalid indicates a malformed, tampered, or expired confirmation token.
	ErrInvalid = errors.New("flint: invalid or expired batch edit confirmation")
	// ErrMismatch indicates the re-evaluated batch plan no longer matches the signed confirmation.
	ErrMismatch = errors.New("flint: batch edit confirmation does not match current changes")
)

type scopeKey struct{}

// RowPlan represents one row's normalized edits bound into the confirmation digest.
// No raw business values leave the server inside the token.
type RowPlan struct {
	ID       string         `json:"id"`
	Revision string         `json:"revision"`
	Scope    string         `json:"scope,omitempty"`
	Changes  map[string]any `json:"changes"`
}

// Verified represents an authenticated confirmation token ready for plan comparison.
type Verified struct {
	issued  time.Time
	planKey []byte
	planTag []byte
}

// WithScope attaches an optional application scope or partition key to confirmation tokens.
func WithScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

// IssuedAt returns the server timestamp recorded when the token was issued.
func (v Verified) IssuedAt() time.Time { return v.issued }

// MatchesPlan reports whether plan produces the exact same canonical digest as the signed preview.
func (v Verified) MatchesPlan(rows []RowPlan) bool {
	digest, err := PlanDigest(rows)
	if err != nil {
		return false
	}
	return hmac.Equal(v.planTag, macFor(v.planKey, "plan", digest[:]))
}

// PlanDigest computes a deterministic SHA-256 digest of sorted rows and canonical JSON changes.
func PlanDigest(rows []RowPlan) ([32]byte, error) {
	if len(rows) == 0 {
		return [32]byte{}, ErrInvalid
	}
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b RowPlan) int {
		return strings.Compare(a.ID, b.ID)
	})
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode(sorted); err != nil {
		return [32]byte{}, err
	}
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out, nil
}

// Sign issues a short-lived signed confirmation binding principal, table prefix, scope, resource, and plan.
func Sign(ctx context.Context, resourceKey string, rows []RowPlan) (string, error) {
	if resourceKey == "" || len(rows) == 0 {
		return "", ErrInvalid
	}
	binding, err := contextBinding(ctx, resourceKey)
	if err != nil {
		return "", err
	}
	plan, err := PlanDigest(rows)
	if err != nil {
		return "", err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	keys := enc.Keys()
	if len(keys) == 0 {
		return "", ErrInvalid
	}
	key := keys[0]

	var token [tokenSize]byte
	binary.BigEndian.PutUint64(token[:8], uint64(date.Now(ctx).Unix()))
	_, _ = rand.Read(token[8:headerSize])

	planKey := macFor(key, "key", token[:headerSize])
	copy(token[headerSize:bodySize], macFor(planKey, "plan", plan[:]))
	copy(token[bodySize:], macFor(key, "proof", token[:bodySize], binding))
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

// Verify authenticates token against the current principal, prefix, scope, resource, and TTL.
func Verify(ctx context.Context, resourceKey, token string) (Verified, error) {
	if resourceKey == "" || len(token) != base64.RawURLEncoding.EncodedLen(tokenSize) {
		return Verified{}, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != tokenSize || raw[0] >= 128 {
		return Verified{}, ErrInvalid
	}
	issued := time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0).UTC()
	now := date.Now(ctx).UTC()
	if now.Before(issued.Add(-time.Minute)) || now.Sub(issued) > Lifetime {
		return Verified{}, ErrInvalid
	}
	binding, err := contextBinding(ctx, resourceKey)
	if err != nil {
		return Verified{}, err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return Verified{}, err
	}
	tag := raw[bodySize:]
	for _, key := range enc.Keys() {
		if hmac.Equal(tag, macFor(key, "proof", raw[:bodySize], binding)) {
			return Verified{
				issued:  issued,
				planKey: macFor(key, "key", raw[:headerSize]),
				planTag: slices.Clone(raw[headerSize:bodySize]),
			}, nil
		}
	}
	return Verified{}, ErrInvalid
}

func contextBinding(ctx context.Context, resourceKey string) ([]byte, error) {
	principal, ok := panel.PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return nil, ErrInvalid
	}
	hash := sha256.New()
	parts := []any{
		panelstore.Table(ctx, "batch_edit"),
		panel.PreferenceKey(principal),
		resourceKey,
	}
	if partition, ok := panelstore.Partition(ctx); ok && partition != "" {
		parts = append(parts, partition)
	}
	if scope, ok := ctx.Value(scopeKey{}).(string); ok && scope != "" {
		parts = append(parts, scope)
	}
	if err := json.NewEncoder(hash).Encode(parts); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

func macFor(key []byte, purpose string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(domain + purpose + "\x00"))
	for _, part := range parts {
		_, _ = mac.Write(part)
	}
	return mac.Sum(nil)
}
