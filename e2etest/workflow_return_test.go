package e2etest_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/monitor"
)

func TestReturnToWorkflowViewsAfterLocalLogin(t *testing.T) {
	const otherPage = "Flint/Resources/Index"
	panel := flint.New(flint.Config{}, adminauth.Module(), access.Module(access.Config{Headless: true}),
		monitor.Workflows(monitor.WorkflowConfig{
			Scenarios:             map[string]monitor.WorkflowScenario{monitorScenario: {Title: "Test invitation"}},
			DefaultJournalSummary: true,
		}),
		flint.Module{ID: "test.other", Pages: []string{otherPage}, Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/other", Page: otherPage, Handler: func(_ *web.Request) *web.Response {
				return web.Text("other")
			}},
		}},
	)
	options := appearanceAppOptions(t, panel, policyPrefix)
	options.Configure = func(settings *config.Config, _ *config.Env) { settings.Workflow.Store = "database" }
	options.Migrations = []db.Migration{{Name: "2026_12_09_010001_workflow_return", Run: workflow.CreateTables}}
	app := startPolicyBrowser(t, options, false)
	app.Command("flint:admin:owner " + recoveryEmail).AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	client := app.Client.WithoutRedirects()

	for _, target := range []string{
		"/admin/workflows?view=summary&window=7d",
		"/admin/workflows?scenario=" + monitorScenario,
	} {
		t.Run(target, func(t *testing.T) {
			entry := recoveryLogin + "?return_to=" + url.QueryEscape(target)
			sendAdminCookieRequest(t, client, http.MethodGet, target, nil).AssertRedirect(entry)
			login := policyLogin(t, client, entry, false).AssertRedirect(target)
			sendAdminCookieRequest(t, client, http.MethodGet, target, nil, flintWireCookie(t, login)).AssertOK()
		})
	}

	for _, target := range []string{
		"/admin/workflows?view=summary&window=1y",
		"/admin/workflows?view=other",
		"/admin/workflows?scenario=%2Fadmin",
		"/admin/workflows?view=summary&view=summary",
		"/admin/workflows?view=summary&code=secret",
		"/admin/workflows/example?view=summary",
		"/admin/other?view=summary",
	} {
		sendAdminCookieRequest(t, client, http.MethodGet, target, nil).AssertRedirect(recoveryLogin)
	}
}
