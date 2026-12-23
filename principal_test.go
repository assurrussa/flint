package flint_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintprofile "github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/resource"
)

func TestPanelPrincipalReachesPoliciesAndProfile(t *testing.T) {
	cfg := panelConfig()
	expected := flint.Principal{Namespace: "staff", Subject: "employee-42"}
	resolves := 0
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) {
		resolves++
		return expected, true, nil
	}
	cfg.Authorize = func(ctx context.Context, principal flint.Principal) error {
		if got, present := flint.PrincipalFrom(ctx); !present || got != expected || principal != expected {
			t.Errorf("Authorize received %+v (ctx %+v, %v), want %+v", principal, got, present, expected)
		}
		return nil
	}
	profile := flintprofile.Module(flintprofile.Options{
		Identity: func(r *web.Request) (flintprofile.Identity, error) {
			assertRequestPrincipal(t, r, expected)
			return flintprofile.Identity{Name: expected.Subject}, nil
		},
	})
	checkRoute := func(r *web.Request) error {
		assertRequestPrincipal(t, r, expected)
		return nil
	}
	handle := func(r *web.Request) *web.Response {
		assertRequestPrincipal(t, r, expected)
		return web.JSON(map[string]bool{"ok": true})
	}
	module := flint.Module{ID: "host.identity", Routes: []flint.Route{
		{Method: http.MethodGet, Path: "/identity", Authorize: checkRoute, Handler: handle},
	}}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{flint.New(cfg, profile, module)}})
	client.Get("/admin").AssertOK().AssertInertia("Flint/Root").AssertProp("profile.name", expected.Subject)
	client.GetJSON("/admin/identity").AssertOK().AssertJSONPath("ok", true)
	if resolves != 2 {
		t.Fatalf("resolved principal %d times across two requests", resolves)
	}
}

func assertRequestPrincipal(t *testing.T, r *web.Request, want flint.Principal) {
	t.Helper()
	if got, present := flint.PrincipalFrom(r); !present || got != want {
		t.Errorf("PrincipalFrom(request) = %+v, %v, want %+v", got, present, want)
	}
}

func TestPanelPrincipalGuestVersusForbidden(t *testing.T) {
	cfg := panelConfig()
	cfg.LoginURL = "/host/sign-in"
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		if r.Header.Get("X-Test-Signed-In") == "" {
			return flint.Principal{}, false, nil
		}
		return flint.Principal{Namespace: "staff", Subject: "42"}, true, nil
	}
	cfg.Authorize = func(ctx context.Context, principal flint.Principal) error {
		want := flint.Principal{Namespace: "staff", Subject: "42"}
		if got, present := flint.PrincipalFrom(ctx); !present || got != want || principal != want {
			t.Errorf("Authorize received %+v (ctx %+v, %v), want %+v", principal, got, present, want)
		}
		return resource.ErrForbidden
	}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{flint.New(cfg)}})
	client.WithoutRedirects().Get("/admin").AssertStatus(http.StatusFound).AssertRedirect(cfg.LoginURL)
	client.WithHeader("X-Inertia", "true").WithHeader("Accept", "application/json").Get("/admin").
		AssertStatus(http.StatusConflict).AssertHeader("X-Inertia-Location", cfg.LoginURL)
	client.GetJSON("/admin").AssertStatus(http.StatusUnauthorized)
	client.WithHeader("X-Test-Signed-In", "yes").GetJSON("/admin").AssertStatus(http.StatusForbidden)
}

func TestPanelUnauthenticatedRedirectsWithoutPrincipal(t *testing.T) {
	cfg := flint.Config{
		ClientFS:  testClient(9),
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	panel := flint.New(cfg, flint.Locale(), flint.PersonalTheme())
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})

	client.WithoutRedirects().Get("/admin").AssertStatus(http.StatusFound).AssertRedirect("/login")
	client.PostJSON("/admin/locale", map[string]string{"locale": "ru"}).AssertStatus(http.StatusUnauthorized)
	client.PostJSON("/admin/settings/appearance/mode", map[string]string{"mode": "dark"}).AssertStatus(http.StatusUnauthorized)
}

func TestPanelPrincipalFailure(t *testing.T) {
	private := errors.New("private provider detail")
	for _, test := range []struct {
		name      string
		principal flint.Principal
		err       error
		panics    bool
	}{
		{name: "resolver error", err: private},
		{name: "resolver panic", err: private, panics: true},
		{name: "resolver returned authentication error", err: auth.ErrUnauthenticated},
		{name: "reserved namespace", principal: flint.Principal{Namespace: "laravel", Subject: "42"}},
		{name: "whitespace subject", principal: flint.Principal{Namespace: "staff", Subject: " "}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := panelConfig()
			cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) {
				if test.panics {
					panic(test.err)
				}
				return test.principal, true, test.err
			}
			cfg.Authorize = func(context.Context, flint.Principal) error {
				t.Error("authorization ran after the identity adapter failed")
				return nil
			}
			cfg.DiagnoseError = func(*web.Request, flint.Failure) (flint.Diagnostic, error) {
				t.Error("diagnostic policy ran after the identity adapter failed")
				return flint.Diagnostic{}, nil
			}
			options := laravel.Options{
				Errors: web.Errors{
					Render: func(_ *web.Request, err error) *web.Response {
						return web.Redirect("/login").WithHeader("X-Host-Error", err.Error())
					},
				},
				Packages: []laravel.Package{flint.New(cfg)},
				Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
					router.Get("/login", func(*web.Request) *web.Response { return web.HTML("Host login") }).Name("login")
				}},
			}
			client := laraveltest.New(t, options,
				laraveltest.Env(map[string]string{"APP_DEBUG": "true"})).
				WithHeader(web.RequestIDHeader, "test-operator-request")
			response := client.WithoutRedirects().GetJSON("/admin").AssertStatus(http.StatusInternalServerError).
				AssertJSONPath("requestId", "test-operator-request").AssertJSONMissingPath("diagnostic").
				AssertHeaderMissing("X-Host-Error").
				AssertDontSee(private.Error())
			if test.err != nil && (len(response.Reported) != 1 || !strings.Contains(response.Reported[0].Error(), test.err.Error())) {
				t.Errorf("expected the resolver error in the server log, got %v", response.Reported)
			}
			client.WithoutRedirects().Get("/admin").AssertStatus(http.StatusInternalServerError).
				AssertHeaderMissing("Location").AssertDontSee(private.Error())
			client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "stale").Get("/admin").
				AssertStatus(http.StatusInternalServerError).AssertInertia("Flint/Error").
				AssertProp("error.requestId", "test-operator-request").AssertHeaderMissing("X-Inertia-Location").
				AssertDontSee(private.Error())
		})
	}
}
