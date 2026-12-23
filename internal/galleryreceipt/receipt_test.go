//go:build !flintfast

package galleryreceipt_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

func receiptCtx(t *testing.T, subject string) context.Context {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "receipt.sqlite"),
	}))
	return panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: subject})
}

func TestGalleryReceiptSignVerifyAndTamperRejection(t *testing.T) {
	ctx := receiptCtx(t, "actor-1")
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource:  "products",
		ParentID:  "42",
		Field:     "gallery",
		Disk:      "private",
		ObjectKey: "product-photos/abc.jpg",
		Label:     "front.jpg",
		MIME:      "image/jpeg",
		Size:      1024,
	}, now)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	got, err := galleryreceipt.Verify(ctx, token, "products", "42", "gallery", now.Add(5*time.Minute))
	if err != nil || got.ObjectKey != "product-photos/abc.jpg" || got.Label != "front.jpg" {
		t.Fatalf("Verify valid: %+v, err=%v", got, err)
	}

	// Wrong parent, resource, field, actor, or expired token must fail closed.
	if _, err := galleryreceipt.Verify(ctx, token, "products", "99", "gallery", now); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("wrong parent want ErrInvalid, got %v", err)
	}
	if _, err := galleryreceipt.Verify(ctx, token, "articles", "42", "gallery", now); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("wrong resource want ErrInvalid, got %v", err)
	}
	if _, err := galleryreceipt.Verify(ctx, token, "products", "42", "other", now); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("wrong field want ErrInvalid, got %v", err)
	}
	otherActor := panel.WithPrincipal(ctx, panel.Principal{Namespace: "staff", Subject: "actor-2"})
	_, err = galleryreceipt.Verify(otherActor, token, "products", "42", "gallery", now)
	if !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("wrong actor want ErrInvalid, got %v", err)
	}
	_, err = galleryreceipt.Verify(ctx, token, "products", "42", "gallery", now.Add(galleryreceipt.DefaultTTL))
	if !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("expired token want ErrInvalid, got %v", err)
	}
	_, err = galleryreceipt.Verify(ctx, token+"x", "products", "42", "gallery", now)
	if !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("tampered signature want ErrInvalid, got %v", err)
	}
}

func TestGalleryReceiptFormats(t *testing.T) {
	ctx := receiptCtx(t, "actor-1")
	now := time.Now()
	item := galleryreceipt.Payload{
		Resource: "products", ParentID: "42", Field: "gallery", Disk: "private",
		ObjectKey: "private-key.jpg", TUSReceipt: "transport-receipt",
	}
	token, err := galleryreceipt.Sign(ctx, item, now)
	if err != nil {
		t.Fatal(err)
	}
	body, _, _ := strings.Cut(token, ".")
	ciphertext, ok := strings.CutPrefix(body, "v2:")
	got, err := crypt.Decrypt[galleryreceipt.Payload](ctx, ciphertext)
	if !ok || err != nil || got.Version != 2 || got.ObjectKey != item.ObjectKey || got.TUSReceipt != item.TUSReceipt {
		t.Fatal("expected an encrypted gallery receipt")
	}
	// Another component that uses the same encrypter cannot mint a gallery receipt.
	_, err = galleryreceipt.Verify(ctx, body+".invalid", "products", "42", "gallery", now)
	if !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatal("accepted a receipt without its gallery signature")
	}
	item.Version = 1
	actor, _ := panel.PrincipalFrom(ctx)
	item.Actor = panel.PreferenceKey(actor)
	item.Table = panelstore.Table(ctx, "gallery_receipt")
	item.ExpiresAt = now.Add(time.Minute).Unix()
	legacy := legacyGalleryReceipt(t, ctx, item)
	if _, err = galleryreceipt.Verify(ctx, legacy, "products", "42", "gallery", now); err != nil {
		t.Fatalf("unexpired v1 receipt: %v", err)
	}
	_, err = galleryreceipt.Verify(ctx, legacy, "products", "42", "gallery", now.Add(time.Minute))
	if !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatal("accepted expired legacy receipt")
	}
}

func legacyGalleryReceipt(t *testing.T, ctx context.Context, item galleryreceipt.Payload) string {
	t.Helper()
	enc, err := crypt.From(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	body := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, enc.Keys()[0])
	_, _ = mac.Write([]byte("flint.gallery.staged.v1\x00" + body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
