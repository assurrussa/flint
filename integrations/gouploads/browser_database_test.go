package gouploads //nolint:testpackage // Database fixture shared by the internal browser tests.

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
)

// Use only a disposable test server; every browser flow gets an independent
// database so versions and queued jobs never leak between configurations.
func isolateBrowserDB(t *testing.T, engine, master string) string {
	t.Helper()
	parsed, err := url.Parse(master)
	if err != nil || parsed.Hostname() != "127.0.0.1" {
		t.Fatal("require a disposable loopback database fixture")
	}
	driver, path := postgres.Driver, "/postgres"
	if engine == "mysql" {
		driver, path = mysql.Driver, "/mysql"
	}
	if parsed.Scheme != engine || parsed.Path != path {
		t.Fatalf("expected a %s admin DSN pointing to %s", engine, path)
	}
	pool, _, err := driver.Open(db.Config{URL: master})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	name := fmt.Sprintf("flint_upload_browser_%d", time.Now().UnixNano())
	if _, err := pool.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
		defer cancel()
		if _, err := pool.ExecContext(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	parsed.Path = "/" + name
	if engine == "postgres" {
		q := parsed.Query()
		q.Set("search_path", "public")
		parsed.RawQuery = q.Encode()
	}
	return parsed.String()
}
