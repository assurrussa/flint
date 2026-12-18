package main

import (
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
)

func TestOptionalAbout(t *testing.T) {
	const origin = "http://127.0.0.1:8000"
	const about = "/office/about"
	t.Setenv("FLINT_MINIMAL_PORT", "8000")
	t.Setenv("FLINT_MINIMAL_BASE_PATH", "/office")
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) {
			t.Setenv("FLINT_MINIMAL_CLIENT", client)
			t.Setenv("FLINT_MINIMAL_EXTRA", "1")
			browser := laraveltest.New(t, options(t.Name())).WithIP("127.0.0.1").WithoutRedirects()
			browser.Get(origin + "/").AssertOK().AssertSee(about)
			browser.Get(origin + about).AssertRedirect("/login")
			browser.WithSession(map[string]any{previewSessionKey: true})
			browser.Get(origin+"/office").AssertOK().AssertInertia("Flint/Dashboard").
				AssertProp("navigation.1.url", about).AssertProp("navigation.1.icon", "document").
				AssertProp("searchItems.1.url", about).AssertSee("Quick links").AssertSee("About this panel")
			visit := browser.WithHeader("X-Inertia", "true")
			version := visit.Get(origin + about).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
			visit.WithHeader("X-Inertia-Version", version).Get(origin+about).
				AssertOK().AssertInertia("Flint/Info").AssertProp("info.title", "About this panel").
				AssertProp("info.back.url", "/office").AssertProp("activeUrl", about).
				AssertProp("breadcrumbs.0.url", "/office").AssertProp("breadcrumbs.1.title", "About")

			t.Setenv("FLINT_MINIMAL_EXTRA", "0")
			bare := laraveltest.New(t, options(t.Name())).WithIP("127.0.0.1")
			bare.WithSession(map[string]any{previewSessionKey: true})
			bare.Get(origin + "/").AssertOK().AssertDontSee(about)
			bare.Get(origin + "/office").AssertOK().AssertPropMissing("navigation.1")
			bare.Get(origin + about).AssertStatus(http.StatusNotFound)
		})
	}
}
