package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterSSRDoesNotRenderPanel(t *testing.T) {
	for _, frontend := range []string{"react", "vue"} {
		t.Run(frontend, func(t *testing.T) {
			const marker = "host-renderer-fixture"
			var calls atomic.Int32
			var unavailable atomic.Bool
			renderer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var page struct {
					Component string `json:"component"`
				}
				if err := json.NewDecoder(r.Body).Decode(&page); err != nil ||
					r.Method != http.MethodPost || r.URL.Path != "/render" || page.Component != "Host/Home" {
					t.Errorf("unexpected renderer request: %s %s, component %q, error %v", r.Method, r.URL.Path, page.Component, err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if unavailable.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"head":[],"body":"<div id=\"app\">` + marker + `</div>"}`))
			}))
			t.Cleanup(renderer.Close)

			client := laraveltest.New(t, bootstrap.Options(config.NewEnv(map[string]string{
				"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_ENV": "testing",
				"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory", "FLINT_CLIENT": frontend,
				"FLINT_INDEPENDENT_AUTH": "false", "INERTIA_SSR": "true", "INERTIA_SSR_URL": renderer.URL,
			})))
			client.Command("migrate --force").AssertSuccessful()
			client.Get("/").AssertOK().AssertSee(marker)
			client.ActingAs(&models.User{ID: 1, TeamID: 1, Admin: true}).
				Get(categoriesURL).AssertOK().AssertInertia("Flint/Resources/Index").AssertDontSee(marker)
			if got := calls.Load(); got != 1 {
				t.Fatalf("renderer calls after loading site and panel: %d, want 1 (site only)", got)
			}

			unavailable.Store(true)
			client.Get("/").AssertOK().AssertInertia("Host/Home").AssertDontSee(marker)
			if got := calls.Load(); got != 2 {
				t.Fatalf("renderer calls after fallback: %d, want 2", got)
			}
		})
	}
}
