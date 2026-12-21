package main

import (
	"context"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestStaffPolicy(t *testing.T) {
	for _, id := range []string{"", "0", "-1", "01", "+1", "x", "9223372036854775808"} {
		if err := authorizeStaff(context.Background(), flint.Principal{Namespace: "laravel", Subject: id}); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("invalid subject %q returned %v", id, err)
		}
	}
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))
	p := flint.Principal{Namespace: "laravel", Subject: "1"}
	if err := authorizeStaff(app.Context(), p); err == nil || errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected a database error before migration, got %v", err)
	}
	if _, err := db.Exec(app.Context(), "CREATE TABLE users (id integer, email_verified_at datetime, is_staff boolean)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(app.Context(), "INSERT INTO users VALUES (1, NULL, true)"); err != nil {
		t.Fatal(err)
	}
	if err := authorizeStaff(app.Context(), p); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unverified staff returned %v", err)
	}
}
