package e2etest_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

var errStorage = errors.New("private storage error with hidden connection information")

const (
	failurePath   = "/admin/fail/hidden-record-value"
	failureReason = "Category storage timed out."
)

func TestServerFailureDiagnostics(t *testing.T) {
	for _, debug := range []string{"false", "true"} {
		t.Run("APP_DEBUG="+debug, func(t *testing.T) {
			client, logs := diagnosticClient(t, debug, diagnosticPolicy(t))
			version := client.WithHeader("X-Inertia", "true").Get("/admin").
				AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")

			// Both clients share a session. A request after rights were revoked
			// must not receive the previous response's diagnostic.
			for _, entitled := range []bool{true, false} {
				operator := client
				if entitled {
					operator = client.WithHeader("X-Test-Operator", "diagnostics")
				}
				request := operator.WithHeader(web.RequestIDHeader, "test-operator-request")
				assertDiagnosticPage(t, request.Get(failurePath), entitled)
				visit := request.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
					WithHeader("X-Inertia-Partial-Component", "Flint/Resources/Index").
					WithHeader("X-Inertia-Partial-Data", "rows,total")
				assertDiagnosticPage(t, visit.Get(failurePath).AssertHeader("X-Inertia", "true"), entitled)
				mutation := request.DeleteJSON(failurePath, nil).AssertJSONPath("message", "Server Error").
					AssertJSONPath("requestId", "test-operator-request")
				if entitled {
					mutation.AssertJSONPath("diagnostic.operation", "DELETE /admin/fail/{id}").
						AssertJSONPath("diagnostic.code", "category_storage_timeout").AssertJSONPath("diagnostic.reason", failureReason)
				} else {
					mutation.AssertJSONMissingPath("diagnostic")
				}
				assertOrdinaryFailure(t, mutation, errStorage)
			}
			requireCorrelatedLogs(t, logs.String())
		})
	}
}

func TestDiagnosticPolicyFailsClosed(t *testing.T) {
	cases := []string{
		"disabled", "lookup error", "panic", "missing reason", "route auth error", "panel auth error", "forbidden route",
	}
	for _, failure := range cases {
		t.Run(failure, func(t *testing.T) {
			var policy func(*web.Request, flint.Failure) (flint.Diagnostic, error)
			if failure != "disabled" {
				policy = func(*web.Request, flint.Failure) (flint.Diagnostic, error) {
					switch failure {
					case "lookup error":
						return flint.Diagnostic{Code: "private", Reason: failureReason}, errStorage
					case "panic":
						panic("private policy error")
					case "missing reason":
						return flint.Diagnostic{Code: "private"}, nil
					default:
						t.Error("diagnostic policy checked without route access")
						return flint.Diagnostic{}, nil
					}
				}
			}
			base, _ := diagnosticClient(t, "true", policy)
			client := base.WithHeader("X-Test-Denied", failure).
				WithHeader(web.RequestIDHeader, "test-operator-request")
			response := client.DeleteJSON(failurePath, nil).AssertJSONMissingPath("diagnostic")
			if failure == "forbidden route" {
				response.AssertStatus(http.StatusForbidden)
				return
			}
			assertOrdinaryFailure(t, response, errStorage)
		})
	}
}

func diagnosticPolicy(t *testing.T) func(*web.Request, flint.Failure) (flint.Diagnostic, error) {
	t.Helper()

	return func(r *web.Request, failure flint.Failure) (flint.Diagnostic, error) {
		if r.Header.Get("X-Test-Operator") != "diagnostics" {
			return flint.Diagnostic{}, resource.ErrForbidden
		}
		if !errors.Is(failure.Err, errStorage) || strings.Contains(failure.Operation, "hidden-record-value") {
			t.Errorf("unexpected original failure offered to the host: %+v", failure)
		}

		return flint.Diagnostic{Code: "category_storage_timeout", Reason: failureReason}, nil
	}
}

func diagnosticClient(
	t *testing.T, debug string, policy func(*web.Request, flint.Failure) (flint.Diagnostic, error),
) (*laraveltest.Client, *bytes.Buffer) {
	t.Helper()
	cfg := panelConfig()
	cfg.DiagnoseError = policy
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := "operator"
		if r.Header.Get("X-Test-Denied") == "panel auth error" {
			subject = "auth-error"
		}
		return flint.Principal{Namespace: "test", Subject: subject}, true, nil
	}
	cfg.Authorize = func(_ context.Context, p flint.Principal) error {
		if p.Subject == "auth-error" {
			return errStorage
		}
		return nil
	}
	routeAuth := func(r *web.Request) error {
		switch r.Header.Get("X-Test-Denied") {
		case "route auth error":
			return errStorage
		case "forbidden route":
			return resource.ErrForbidden
		default:
			return nil
		}
	}
	fail := func(*web.Request) *web.Response { return web.Fail(errStorage) }
	panel := flint.New(cfg, flint.Module{ID: "host.failures", Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/fail/{id}", Handler: fail, Authorize: routeAuth},
		{Method: http.MethodDelete, Path: "/fail/{id}", Handler: fail, Authorize: routeAuth},
	}})

	var logs bytes.Buffer
	logger := slog.New(web.LogHandler(slog.NewJSONHandler(&logs, nil)))
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}, Logger: logger},
		laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_DEBUG": debug, "APP_URL": "http://example.com"}))

	return client, &logs
}

func requireCorrelatedLogs(t *testing.T, logs string) {
	t.Helper()
	count := 0
	for line := range strings.SplitSeq(logs, "\n") {
		if strings.Contains(line, errStorage.Error()) {
			count++
			if !strings.Contains(line, `"request_id":"test-operator-request"`) {
				t.Error("failure log lacks the request ID from the response")
			}
		}
	}
	if count != 6 {
		t.Errorf("found %d error log entries for six failures", count)
	}
}

func assertDiagnosticPage(t *testing.T, response *webtest.Response, entitled bool) {
	t.Helper()
	response.AssertInertia("Flint/Error").AssertProp("error.status", http.StatusInternalServerError).
		AssertProp("error.message", "Server Error").AssertProp("error.requestId", "test-operator-request").
		AssertPropMissing("error.diagnostic")
	if entitled {
		response.AssertFlash("flintDiagnostic.operation", "GET /admin/fail/{id}").
			AssertFlash("flintDiagnostic.code", "category_storage_timeout").AssertFlash("flintDiagnostic.reason", failureReason)
	} else {
		response.AssertFlashMissing("flintDiagnostic").AssertDontSee(failureReason)
	}
	assertOrdinaryFailure(t, response, errStorage)
}

func assertOrdinaryFailure(t *testing.T, response *webtest.Response, cause error) {
	t.Helper()
	response.AssertStatus(http.StatusInternalServerError).AssertHeader("Cache-Control", "private, no-store").
		AssertHeader(web.RequestIDHeader, "test-operator-request").AssertDontSee(cause.Error())
	if len(response.Reported) != 1 || !errors.Is(response.Reported[0], cause) ||
		web.RequestID(response.Request) != response.Header.Get(web.RequestIDHeader) {
		t.Errorf("expected original error to be reported once under the response request ID: %v", response.Reported)
	}
}
