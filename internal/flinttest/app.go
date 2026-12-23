// Package flinttest provides a single-connection application for in-process tests.
package flinttest

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/notificationtest"
)

// App exposes the application's own HTTP client and service fakes.
type App struct {
	*laraveltest.Client
	Mail          *mailtest.Fake
	Notifications *notificationtest.Fake
	HTTP          *httpclienttest.Fake
}

// New boots only the requested packages. The caller owns the schema and seed
// data. Tests needing a second connection or restart use a file-backed fixture.
func New(tb testing.TB, packages ...laravel.Package) *App {
	tb.Helper()
	const memory = "memory"
	client := laraveltest.New(tb, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite::memory:", "DB_MAX_CONNECTIONS": "1",
			"SESSION_DRIVER": memory, "CACHE_STORE": memory, "QUEUE_CONNECTION": "sync",
			"WORKFLOW_STORE": memory, "FEATURE_STORE": memory, "BROADCAST_CONNECTION": "discard",
			"MAIL_MAILER": "log", "SMS_SENDER": "log", "BCRYPT_ROUNDS": "4", "OTEL_SDK_DISABLED": "true",
		}),
		Drivers: []db.Driver{sqlite.Driver}, Packages: packages,
	})
	return &App{
		Client:        client,
		Mail:          mailtest.New(client),
		Notifications: notificationtest.New(client),
		HTTP:          httpclienttest.New(client).PreventStrayRequests(),
	}
}
