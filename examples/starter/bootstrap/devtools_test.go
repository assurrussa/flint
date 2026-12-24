//go:build !flintfast

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestStarterInertiaDevToolsIsLocalOptIn(t *testing.T) {
	const discovery = "X-Inertia-Devtools-Id"
	for _, scenario := range []struct {
		name, environment, flag, remote, host string
		want                                  bool
	}{
		{"default off", "local", "", "127.0.0.1:12345", "localhost", false},
		{"explicit off", "local", "false", "127.0.0.1:12345", "localhost", false},
		{"loopback opt-in", "local", "true", "127.0.0.1:12345", "localhost", true},
		{"production", "production", "true", "127.0.0.1:12345", "localhost", false},
		{"remote", "local", "true", "192.0.2.10:12345", "localhost", false},
		{"external host", "local", "true", "127.0.0.1:12345", "starter.example.test", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			values := map[string]string{
				"APP_ENV": scenario.environment, "APP_URL": "http://localhost",
				"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": "sqlite::memory:",
				"SESSION_DRIVER": "memory", "FLINT_INDEPENDENT_AUTH": "false",
			}
			if scenario.flag != "" {
				values["INERTIA_DEVTOOLS_ENABLED"] = scenario.flag
			}
			app, err := laravel.New(bootstrap.Options(config.NewEnv(values)))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = app.Close() })
			request := func(path, remote string) *httptest.ResponseRecorder {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+scenario.host+path, nil)
				req.RemoteAddr = remote
				w := httptest.NewRecorder()
				app.ServeHTTP(w, req)
				return w
			}
			page := request("/", scenario.remote)
			if page.Code != http.StatusOK {
				t.Fatalf("starter home returned %d: %s", page.Code, page.Body.String())
			}
			id := page.Header().Get(discovery)
			tag := strings.Contains(page.Body.String(), "data-inertia-devtools-id")
			if (id != "") != scenario.want || tag != scenario.want {
				t.Fatalf("DevTools header/tag present = %t/%t, want %t", id != "", tag, scenario.want)
			}
			if !scenario.want {
				return
			}
			path := "/_inertia/devtools/entries/" + id
			entry := request(path, scenario.remote)
			if entry.Code != http.StatusOK || !strings.Contains(entry.Body.String(), "Host/Home") {
				t.Fatalf("missing local host-page record: %d", entry.Code)
			}
			if status := request(path, "192.0.2.10:12345").Code; status != http.StatusNotFound {
				t.Fatalf("remote recorder returned %d, want 404", status)
			}
		})
	}
}
