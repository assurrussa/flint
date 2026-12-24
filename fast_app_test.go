package flint_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/flinttest"
)

func TestInProcessApplicationsAreIsolated(t *testing.T) {
	t.Parallel()
	for range 2 {
		start := time.Now()
		app := flinttest.New(t, flint.New(panelConfig()))
		ready := time.Now()
		ctx := app.Context()
		if err := db.From(ctx).Pool().PingContext(ctx); err != nil {
			t.Fatal(err)
		}
		connected := time.Now()
		// Repeating the same DDL would fail if clients shared a database.
		execConnectionFixture(t, ctx, "CREATE TABLE products (name TEXT)", "INSERT INTO products VALUES ('Flint')")
		seeded := time.Now()
		app.AssertDatabaseHas("products", db.Values{"name": "Flint"})
		app.Get("/admin").AssertOK().AssertInertia("Flint/Root")
		app.Mail.AssertNothingSent()
		app.Notifications.AssertNothingSent()
		app.HTTP.AssertNothingSent()
		t.Logf("Laravel/Flint %v, SQLite %v, schema and seed %v, assertions and HTTP %v",
			ready.Sub(start), connected.Sub(ready), seeded.Sub(connected), time.Since(seeded))
	}
}
