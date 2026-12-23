package e2etest_test

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
)

func TestPanelBasePathHostRoutesStaySeparate(t *testing.T) {
	for _, base := range []string{"/panel", "/internal/staff", "/"} {
		for _, bundle := range []flint.Client{flint.React, flint.Vue} {
			t.Run(base+"/"+string(bundle), func(t *testing.T) {
				cfg := panelConfig()
				cfg.BasePath, cfg.Client, cfg.LoginURL, cfg.ClientFS = base, bundle, "/host-sign-in", nil
				cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
					return flint.Principal{Namespace: "host", Subject: "1"}, r.Header.Get("X-Test-Signed-In") == "yes", nil
				}
				module := flint.Module{
					ID:         "host.about",
					Navigation: []flint.Navigation{{ID: "host.about", Title: "About", Path: "/about"}},
					Routes: []flint.Route{{
						Method: http.MethodGet, Path: "/about", Destination: "host.about",
						Handler: func(r *web.Request) *web.Response {
							return web.Text(flint.PanelURL(r, "/about"))
						},
					}},
				}
				panel := flint.New(cfg, flint.Sidebar(), module)
				client := laraveltest.New(t, laravel.Options{
					Packages: []laravel.Package{panel},
					Routes: laravel.Routes{
						Web: func(r *routing.Router, _ *config.Config) {
							r.Get("/host-sign-in", func(*web.Request) *web.Response { return web.Text("host login") })
						},
						API: func(r *routing.Router, _ *config.Config) {
							r.Get("/status", func(*web.Request) *web.Response { return web.Text("API outside the panel") })
						},
					},
				})
				client.WithoutRedirects().Get(base).AssertRedirect("/host-sign-in")
				client.Get("/api/status").AssertOK().AssertSee("API outside the panel")
				client.Get("/admin").AssertStatus(http.StatusNotFound)
				authed := client.WithHeader("X-Test-Signed-In", "yes")
				authed.Get(base).AssertOK().AssertProp("panelBasePath", base).
					AssertSeeHTML(`name="flint-base-path" content="` + base + `"`)
				authed.Get(panel.URL("/about")).AssertOK().AssertSee(panel.URL("/about"))
			})
		}
	}
}

func TestIndependentSessionFollowsConfiguredPanel(t *testing.T) {
	t.Parallel()
	const base = "/panel"
	panel := flint.New(flint.Config{BasePath: base}, adminauth.Module())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "panel_path_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	browser := client.Client.WithoutRedirects()
	loginURL := panel.URL("/login")
	sendAdminCookieRequest(t, browser, http.MethodGet, base, nil).AssertRedirect(loginURL)
	page := sendAdminCookieRequest(t, browser, http.MethodGet, loginURL, nil).AssertOK().
		AssertSeeHTML(`src="/panel/csrf-native.js"`)
	guest := flintWireCookie(t, page)
	if guest.Path != base || !guest.Secure || !guest.HttpOnly || guest.Domain != "" {
		t.Fatalf("unexpected cookie attributes: Path=%q Secure=%t HttpOnly=%t Domain=%q",
			guest.Path, guest.Secure, guest.HttpOnly, guest.Domain)
	}
	form := adminCredentials(page.Request.Session().Token())
	login := sendAdminCookieRequest(t, browser, http.MethodPost, loginURL, form, guest).AssertRedirect(base)
	current := flintWireCookie(t, login)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(page.Request.URL, []*http.Cookie{current})
	apiURL, _ := url.Parse(recoveryOrigin + "/api/status")
	if len(jar.Cookies(apiURL)) != 0 {
		t.Fatal("panel cookie leaked to the host API path")
	}
	page = sendAdminCookieRequest(t, browser, http.MethodGet, base, nil, current).AssertOK()
	sendAdminCookieRequest(t, browser, http.MethodGet, panel.URL("/auth/reset"), nil).
		AssertRedirect(loginURL)
	sendAdminCookieRequest(t, browser, http.MethodPost, panel.URL("/logout"),
		url.Values{"_token": {page.Request.Session().Token()}}, current).AssertRedirect(loginURL)
	sendAdminCookieRequest(t, browser, http.MethodGet, base, nil, current).AssertRedirect(loginURL)
	for _, path := range []string{"/admin/login", "/panel-other"} {
		sendAdminCookieRequest(t, browser, http.MethodGet, path, nil).AssertStatus(http.StatusNotFound)
	}
}

func TestPanelBasePathRejectsAmbiguousSegments(t *testing.T) {
	invalid := []string{"panel", "//outside.test", "/panel/", "/panel/../admin", "/panel%2fadmin", "/panel/{name}", "/panel?x=y"}
	for _, base := range invalid {
		t.Run(base, func(t *testing.T) {
			cfg := panelConfig()
			cfg.BasePath = base
			if err := flint.New(cfg).Register(nil); err == nil || !strings.Contains(err.Error(), "invalid panel base path") {
				t.Fatalf("Register = %v", err)
			}
		})
	}
}
