// Package galleryreceipt encrypts and verifies short-lived receipts for staged
// gallery uploads before a versioned save attaches them to a parent record.
package galleryreceipt

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/crypt"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	tokenVersion    = 2
	encryptedPrefix = "v2:"
	tokenPurpose    = "flint.gallery.staged.v1"
	DefaultTTL      = 30 * time.Minute
)

// ErrInvalid signals a malformed, tampered, expired, or mismatched staged gallery receipt.
var ErrInvalid = errors.New("invalid or expired gallery upload receipt")

// Payload holds the server-verified metadata bound into a staged upload receipt.
type Payload struct {
	Version   int    `json:"v"`
	Actor     string `json:"a"`
	Table     string `json:"t"`
	Partition string `json:"pt,omitempty"`
	Resource  string `json:"r"`
	ParentID  string `json:"p"`
	Field     string `json:"f"`
	Disk      string `json:"d"`
	ObjectKey string `json:"k"`
	Label     string `json:"l"`
	MIME      string `json:"m"`
	Size      int64  `json:"s"`
	// TUSReceipt binds the provider's original to this signed object.
	TUSReceipt string `json:"u,omitempty"`
	Process    bool   `json:"pr,omitempty"`
	ExpiresAt  int64  `json:"exp"`
}

// Sign encrypts and signs a staged gallery upload payload using the application's encryption key.
func Sign(ctx context.Context, payload Payload, now time.Time) (string, error) {
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	principal, ok := panel.PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return "", ErrInvalid
	}
	partition, _ := panelstore.Partition(ctx)
	payload.Version = tokenVersion
	payload.Actor = panel.PreferenceKey(principal)
	payload.Table = panelstore.Table(ctx, "gallery_receipt")
	payload.Partition = partition
	if payload.ExpiresAt == 0 {
		payload.ExpiresAt = now.Add(DefaultTTL).Unix()
	}
	ciphertext, err := enc.Encrypt(payload)
	if err != nil {
		return "", err
	}
	encoded := encryptedPrefix + ciphertext
	sig := computeMAC(enc.Keys()[0], encoded)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify checks signature, expiry, actor, panel partition, resource, parentID, and field bindings.
func Verify(ctx context.Context, token, resourceKey, parentID, fieldKey string, now time.Time) (Payload, error) {
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return Payload{}, ErrInvalid
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return Payload{}, ErrInvalid
	}
	principal, ok := panel.PrincipalFrom(ctx)
	if !ok || !principal.Valid() {
		return Payload{}, ErrInvalid
	}
	actor := panel.PreferenceKey(principal)
	partition, _ := panelstore.Partition(ctx)
	encoded, sigRaw, hasDot := strings.Cut(token, ".")
	if !hasDot || encoded == "" || sigRaw == "" || strings.Contains(sigRaw, ".") {
		return Payload{}, ErrInvalid
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(sigRaw)
	if err != nil {
		return Payload{}, ErrInvalid
	}
	valid := false
	for _, key := range enc.Keys() {
		if hmac.Equal(sig, computeMAC(key, encoded)) {
			valid = true
			break
		}
	}
	if !valid {
		return Payload{}, ErrInvalid
	}
	payload, err := decode(enc, encoded)
	if err != nil || payload.ExpiresAt <= now.Unix() ||
		payload.Actor != actor ||
		payload.Table != panelstore.Table(ctx, "gallery_receipt") ||
		payload.Partition != partition ||
		payload.Resource != resourceKey ||
		payload.ParentID != parentID ||
		payload.Field != fieldKey ||
		payload.ObjectKey == "" ||
		payload.Disk == "" {
		return Payload{}, ErrInvalid
	}
	return payload, nil
}

func computeMAC(key []byte, encoded string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(tokenPurpose))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(encoded))
	return mac.Sum(nil)
}

// decode runs only after the purpose-specific MAC has been verified. Keep
// previous signed receipts readable until their original expiration time.
func decode(enc *crypt.Encrypter, encoded string) (Payload, error) {
	if ciphertext, ok := strings.CutPrefix(encoded, encryptedPrefix); ok {
		payload, err := enc.Decrypt[Payload](ciphertext)
		if err != nil || payload.Version != tokenVersion {
			return Payload{}, ErrInvalid
		}
		return payload, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Payload{}, ErrInvalid
	}
	var payload Payload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Version != 1 {
		return Payload{}, ErrInvalid
	}
	return payload, nil
}
