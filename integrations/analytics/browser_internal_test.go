//go:build !flintfast

package analytics

import (
	"net/http/httptest"
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/crypt"

	"github.com/assurrussa/flint"
)

func TestConnectionsBrowser(t *testing.T) {
	if os.Getenv("FLINT_TEST_ANALYTICS_BROWSER") != "1" {
		// Invoked by make test-analytics with the Starter browser dependencies.
		return
	}
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			p := fakeGoogle(t)
			host := httptest.NewUnstartedServer(nil)
			t.Cleanup(host.Close)
			cfg := twoSites(t)
			cfg.Google.AppURL = "http://" + host.Listener.Addr().String()
			app, err := laravel.New(options(t.TempDir(), crypt.GenerateKey(crypt.AES256CBC), client, cfg))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := app.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := app.Call(t.Context(), console.New(os.Stdin, os.Stdout, os.Stderr), "migrate", "--force"); err != nil {
				t.Fatal(err)
			}
			ctx := app.Context(t.Context())
			s := laravel.ServicesOf[*service](ctx)
			runRefresh(t, ctx, s.sites[0])
			runRefresh(t, ctx, activate(t, ctx, s.sites[1], "12345", false))
			runRefresh(t, ctx, activate(t, ctx, s.sites[2], searchID, false))
			host.Config.Handler = app
			host.Start()
			browserCheck(t, host.URL, client, "connections.mjs")
			if p.gaCalls.Load() != 4 || p.searchCalls.Load() != 4 || p.exchanges.Load() != 2 || p.revokes.Load() != 1 {
				t.Fatal("unexpected provider operations", p.gaCalls.Load(), p.searchCalls.Load(), p.exchanges.Load(), p.revokes.Load())
			}
		})
	}
}
