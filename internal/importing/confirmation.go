package importing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"time"
	"unicode/utf8"

	"go.laravel.com/crypt"
	"go.laravel.com/date"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

// The signed body contains the issue time, a fresh nonce and a keyed digest.
// No row ID, revision or unkeyed fingerprint of the plan leaves the server.
const (
	headerSize = 8 + 16
	bodySize   = headerSize + sha256.Size
	tokenSize  = bodySize + sha256.Size
)

// Confirmation binds one verified input to its original plan and receipt.
// Claim enforces the separate deadlines for a new write and a replay.
type Confirmation struct {
	issued           time.Time
	id               string
	planKey, planTag []byte
}

// MatchesPlan compares the current full plan to the one authorized by the user.
func (c Confirmation) MatchesPlan(plan [32]byte) bool {
	return hmac.Equal(c.planTag, confirmationMAC(c.planKey, "plan", plan[:]))
}

func confirmationMAC(key []byte, purpose string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("flint/import/v1/" + purpose + "\x00"))
	for _, part := range parts {
		_, _ = mac.Write(part)
	}
	return mac.Sum(nil)
}

// The callers supply the effective mapping after resolving header suggestions.
// encoding/json sorts map keys, so object order never changes the binding.
func inputDigest(ctx context.Context, resource string, req Request) ([]byte, error) {
	p, ok := panel.PrincipalFrom(ctx)
	if !ok || !p.Valid() || req.Reader == nil || req.Size <= 0 || len(req.Mapping) == 0 {
		return nil, ErrInvalid
	}
	hash := sha256.New()
	binding := []any{
		panelstore.Table(ctx, panelstore.ImportResults), panel.PreferenceKey(p), resource, req.Format, req.Mapping, req.Size,
	}
	if scope, ok := ctx.Value(scopeKey{}).(string); ok {
		binding = append(binding, []byte(scope))
	}
	if store, ok := ctx.Value(storeKey{}).(string); ok {
		partition, configured := panelstore.Partition(ctx)
		if configured && (partition == "" || !utf8.ValidString(partition)) {
			return nil, ErrStale
		}
		binding = append(binding, "business", store, partition)
	}
	if err := json.NewEncoder(hash).Encode(binding); err != nil {
		return nil, err
	}
	if _, err := io.CopyN(hash, io.NewSectionReader(req.Reader, 0, req.Size), req.Size); err != nil {
		return nil, err
	}
	return hash.Sum(nil), ctx.Err()
}

// ConfirmationExpires reads a display deadline from a server-issued proof.
// Verify and Claim remain authoritative for authentication and expiry.
func ConfirmationExpires(token string) time.Time {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenSize) {
		return time.Time{}
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != tokenSize || raw[0] >= 128 {
		return time.Time{}
	}
	return time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0).UTC().Add(confirmationLifetime)
}

// Sign issues a one-use proof for a complete and valid preview.
func Sign(ctx context.Context, resource string, req Request, plan [32]byte) (string, error) {
	digest, err := inputDigest(ctx, resource, req)
	if err != nil {
		return "", err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	key := enc.Keys()[0]
	var token [tokenSize]byte
	binary.BigEndian.PutUint64(token[:8], uint64(date.Now(ctx).Unix()))
	_, _ = rand.Read(token[8:headerSize])
	planKey := confirmationMAC(key, "key", token[:headerSize])
	copy(token[headerSize:bodySize], confirmationMAC(planKey, "plan", plan[:]))
	copy(token[bodySize:], confirmationMAC(key, "proof", token[:bodySize], digest))
	if observe, _ := ctx.Value(storeObserverKey{}).(func(string)); observe != nil {
		if store, ok := ctx.Value(storeKey{}).(string); ok {
			observe(storeTag(ctx, store))
		}
	}
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

// Verify authenticates the file and its owner before any receipt lookup.
// The signature itself is the stable receipt key across key rotations.
func Verify(ctx context.Context, resource string, req Request, token string) (Confirmation, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenSize) {
		return Confirmation{}, ErrStale
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != tokenSize {
		return Confirmation{}, ErrStale
	}
	digest, err := inputDigest(ctx, resource, req)
	if err != nil {
		return Confirmation{}, err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return Confirmation{}, err
	}
	tag := raw[bodySize:]
	for _, key := range enc.Keys() {
		if hmac.Equal(tag, confirmationMAC(key, "proof", raw[:bodySize], digest)) {
			return Confirmation{
				issued:  time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0),
				id:      hex.EncodeToString(tag),
				planKey: confirmationMAC(key, "key", raw[:headerSize]),
				planTag: raw[headerSize:bodySize],
			}, nil
		}
	}
	return Confirmation{}, ErrStale
}
