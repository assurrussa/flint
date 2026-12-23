package ai //nolint:testpackage // Tests internal isolatedLaravelContext helper.

import (
	"context"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

type hostSecretKey struct{}

type isolatedTestUser struct{ ID string }

func (u isolatedTestUser) AuthIdentifier() string  { return u.ID }
func (isolatedTestUser) AuthPassword() string      { return "" }
func (isolatedTestUser) AuthRememberToken() string { return "" }

func TestIsolatedLaravelContextStripsIdentityAndKeepsConfig(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{})
	reqCtx := app.Context()
	reqCtx = auth.WithUser(reqCtx, &isolatedTestUser{ID: "admin-1"})
	reqCtx = flint.WithPrincipal(reqCtx, flint.Principal{Namespace: "flint", Subject: "admin-1"})
	reqCtx = context.WithValue(reqCtx, hostSecretKey{}, "top-secret-token")

	modelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	isolated := isolatedLaravelContext(modelCtx, reqCtx)

	if !auth.Check(reqCtx) {
		t.Fatal("expected request context to carry authenticated user before isolation")
	}
	if cfg := config.From(isolated); cfg == nil {
		t.Fatal("expected Laravel config to remain accessible in isolated context")
	}
	hasAuth := func() (authenticated bool) {
		defer func() {
			if recover() != nil {
				authenticated = false
			}
		}()
		return auth.Check(isolated)
	}()
	if hasAuth {
		t.Fatal("expected authenticated user to be stripped from isolated AI context")
	}
	if _, ok := flint.PrincipalFrom(isolated); ok {
		t.Fatal("expected flint.PrincipalFrom to be stripped from isolated AI context")
	}
	if v := isolated.Value(hostSecretKey{}); v != nil {
		t.Fatalf("expected host context values to be stripped, got %v", v)
	}
	if _, hasDeadline := isolated.Deadline(); !hasDeadline {
		t.Fatal("expected modelCtx deadline to be preserved")
	}
	cancel()
	if isolated.Err() == nil {
		t.Fatal("expected cancelling modelCtx to cancel isolated context")
	}
}
