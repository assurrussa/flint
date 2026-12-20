package office_test

import (
	"context"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/testdata/docs/office"
)

func officeConfig(client flint.Client) flint.Config {
	// Test identities only. A real host uses its authenticated employee.
	return flint.Config{
		BasePath: "/office",
		Client:   client,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "fixture", Subject: "employee"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
}

func TestReport(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			read := func(r *web.Request) error {
				if r.Header.Get("X-Test-Role") != "reader" {
					return resource.ErrForbidden
				}
				return nil
			}
			panel := flint.New(officeConfig(client), flint.Shell(office.Report(read))...)
			app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
			app.Get("/office/posts").AssertForbidden().AssertDontSee("A weekend by the coast")
			reader := app.WithHeader("X-Test-Role", "reader")
			reader.Get("/office/posts").AssertOK().AssertInertia(flint.GridPage).
				AssertProp("grid.title", "Posts").AssertProp("grid.rows.0.values.title", "A weekend by the coast").
				AssertPropMissing("grid.links.0")
			reader.Get("/office/posts/create").AssertNotFound()
			reader.PostJSON("/office/posts", struct{}{}).AssertStatus(http.StatusMethodNotAllowed)
		})
	}
}

func TestOffice(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			cfg := officeConfig(client)
			publish := func(r *web.Request) error {
				if r.Header.Get("X-Test-Role") != "writer" {
					return resource.ErrForbidden
				}
				return nil
			}
			calls := 0
			create := func(*web.Request) *web.Response {
				calls++
				return web.NoContent()
			}
			panel := flint.New(cfg, flint.Shell(office.Posts(create, publish))...)
			app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
			app.Get("/office").AssertOK().AssertPropMissing("navigation.1")
			app.Get("/office/posts").AssertStatus(http.StatusForbidden)
			app.Get("/office/posts/create").AssertStatus(http.StatusForbidden)
			app.PostJSON("/office/posts", struct{}{}).AssertStatus(http.StatusForbidden)
			app.GetJSON("/office/search/items?q=new").AssertOK().AssertJSONMissingPath("items.0")
			writer := app.WithHeader("X-Test-Role", "writer")
			writer.Get("/office").AssertOK().AssertSee(`"key":"weekly-goal"`).AssertSee("All posts")
			writer.Get("/office/posts").AssertOK().AssertInertia(flint.GridPage).
				AssertProp("grid.title", "Posts").AssertProp("grid.rows.0.id", "42").
				AssertProp("grid.links.0.url", "/office/posts/create")
			writer.Get("/office/posts/create").AssertOK().AssertInertia(flint.FormPage).
				AssertProp("form.title", "New post").AssertProp("form.url", "/office/posts").
				AssertProp("form.back.url", "/office/posts").
				AssertProp("activeUrl", "/office/posts").
				AssertProp("breadcrumbs.1.url", "/office/posts").
				AssertProp("breadcrumbs.2.title", "New post").
				AssertPropMissing("navigation.2")
			writer.GetJSON("/office/search/items?q=NeW").AssertOK().AssertJSONPath("items.0.url", "/office/posts/create")
			writer.GetJSON("/office/search/items?q=unrelated").AssertOK().AssertJSONMissingPath("items.0")
			writer.PostJSON("/office/posts", struct{}{}).AssertStatus(http.StatusNoContent)
			if calls != 1 {
				t.Fatalf("create handler called %d times", calls)
			}
		})
	}
}
