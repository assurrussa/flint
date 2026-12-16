package galleryreceipt_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/panel"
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
	if _, err := galleryreceipt.Verify(otherActor, token, "products", "42", "gallery", now); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("wrong actor want ErrInvalid, got %v", err)
	}
	if _, err := galleryreceipt.Verify(ctx, token, "products", "42", "gallery", now.Add(31*time.Minute)); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("expired token want ErrInvalid, got %v", err)
	}
	if _, err := galleryreceipt.Verify(ctx, token+"x", "products", "42", "gallery", now); !errors.Is(err, galleryreceipt.ErrInvalid) {
		t.Fatalf("tampered signature want ErrInvalid, got %v", err)
	}
}
