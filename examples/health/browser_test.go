package healthpanel_test

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/assurrussa/flint"
)

func testWorkspace() flint.Module {
	return flint.Workspace(flint.WorkspaceOptions{DashboardWidths: true})
}

func checkPages(t *testing.T, dir, state string) {
	t.Helper()
	if os.Getenv("FLINT_TEST_HEALTH_BROWSER") != "1" {
		return
	}
	t.Run(state, func(t *testing.T) {
		server := func(client flint.Client) string {
			opts := options(dir)
			if state == "off" {
				opts.Packages, opts.Schedule = nil, nil
			}
			maxAge := time.Minute
			if state == "stale" {
				maxAge = signalLifetime
			}
			opts.Packages = append(opts.Packages, panel(client, state != "off", maxAge, testWorkspace()))
			host := httptest.NewServer(openApp(t, opts))
			t.Cleanup(host.Close)
			return host.URL
		}
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "node", "browser.mjs", state, server(flint.React), server(flint.Vue))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser check: %v\n%s", err, out)
		}
	})
}
