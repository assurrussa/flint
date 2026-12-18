package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

// Run in the installed Starter copy, alongside TestStarterRemoteMCP.
func TestReleaseMCPDisabled(t *testing.T) {
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) {
			var app *laravel.App
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
			t.Cleanup(server.Close)
			origin := "http://" + server.Listener.Addr().String()
			env := videoBrowserEnv(t.TempDir(), origin, client).With(map[string]string{
				"FLINT_MCP": "false", "FLINT_MCP_REMOTE": "false", "FLINT_STARTER_VIDEO": "false",
			})
			extras, err := optionalMCP(env, nil)
			if err != nil || len(extras) != 0 {
				t.Fatalf("unexpected MCP module count %d, error %v", len(extras), err)
			}
			options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, extras)
			setup := laraveltest.New(t, options)
			setup.Command("migrate --force").AssertSuccessful()
			setup.Command("flint:admin:create video-owner@example.test",
				laraveltest.Answer("Administrator password", browserPassword),
				laraveltest.Answer("Repeat the administrator password", browserPassword)).AssertSuccessful()
			app, err = laravel.New(options)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = app.Close() })
			ctx := app.Context(t.Context())
			startManagedPanelRuntime(ctx, t, panel)
			browser := signInManagedBrowser(t, ctx, server, origin)
			browser.request(ctx, t, http.MethodGet, "/admin", nil, "", "", http.StatusOK)
			browser.request(ctx, t, http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil, "", "", http.StatusNotFound)
			browser.request(ctx, t, http.MethodPost, "/mcp", nil, "", "", http.StatusNotFound)
			browser.request(ctx, t, http.MethodGet, clientSettings, nil, "", "", http.StatusNotFound)
		})
	}
}
