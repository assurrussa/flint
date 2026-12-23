//go:build !flintfast

package batchconfirm_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/batchconfirm"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

func testConfirmApp(t *testing.T, key, previous, subject string) (*laraveltest.Client, context.Context) {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite:" + filepath.Join(t.TempDir(), "confirm.sqlite"),
		"APP_KEY":           key,
		"APP_PREVIOUS_KEYS": previous,
	})).FreezeSecond()
	ctx := panelstore.WithPrefix(app.Context(), "flint_")
	ctx = panel.WithPrincipal(ctx, panel.Principal{Namespace: "staff", Subject: subject})
	return app, ctx
}

func TestSignVerifyAndTamperRejection(t *testing.T) {
	t.Parallel()
	key1 := crypt.GenerateKey(crypt.AES256CBC)
	key2 := crypt.GenerateKey(crypt.AES256CBC)
	app, ctx := testConfirmApp(t, key1, "", "42")

	plan := []batchconfirm.RowPlan{
		{ID: "9", Revision: "5", Changes: map[string]any{"price": "14300", "active": false}},
		{ID: "7", Revision: "3", Changes: map[string]any{"price": "12500"}},
	}
	token, err := batchconfirm.Sign(ctx, "store-prices", plan)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	// Token must never embed business values.
	if strings.Contains(token, "14300") || strings.Contains(token, "12500") {
		t.Fatalf("token leaked business values: %s", token)
	}

	verified, err := batchconfirm.Verify(ctx, "store-prices", token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	// Order of rows does not alter digest.
	reordered := []batchconfirm.RowPlan{plan[1], plan[0]}
	if !verified.MatchesPlan(reordered) {
		t.Fatal("expected reordered identical plan to match")
	}

	// Price swap between preview and apply fails MatchesPlan.
	tamperedPlan := []batchconfirm.RowPlan{
		{ID: "7", Revision: "3", Changes: map[string]any{"price": "12501"}},
		plan[0],
	}
	if verified.MatchesPlan(tamperedPlan) {
		t.Fatal("expected tampered price plan to fail match")
	}

	// Different resource, actor, scope, or prefix fails Verify.
	if _, err := batchconfirm.Verify(ctx, "other-resource", token); err == nil {
		t.Fatal("expected error for wrong resource")
	}
	otherActor := panel.WithPrincipal(ctx, panel.Principal{Namespace: "staff", Subject: "99"})
	if _, err := batchconfirm.Verify(otherActor, "store-prices", token); err == nil {
		t.Fatal("expected error for different actor")
	}
	scoped := batchconfirm.WithScope(ctx, "store:1")
	if _, err := batchconfirm.Verify(scoped, "store-prices", token); err == nil {
		t.Fatal("expected error for different scope")
	}
	otherPrefix := panelstore.WithPrefix(ctx, "other_")
	if _, err := batchconfirm.Verify(otherPrefix, "store-prices", token); err == nil {
		t.Fatal("expected error for different prefix")
	}

	// Key rotation keeps valid token verifiable under previous key.
	_, rotatedCtx := testConfirmApp(t, key2, key1, "42")
	if _, err := batchconfirm.Verify(rotatedCtx, "store-prices", token); err != nil {
		t.Fatalf("expected rotated key verification to succeed: %v", err)
	}

	// Expired token fails Verify.
	app.Travel(batchconfirm.Lifetime + time.Second)
	if _, err := batchconfirm.Verify(ctx, "store-prices", token); err == nil {
		t.Fatal("expected error for expired confirmation token")
	}
}
