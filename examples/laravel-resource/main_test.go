package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/laravel-resource/models"
)

func TestResourceExample(t *testing.T) {
	for _, ui := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(ui), func(t *testing.T) {
			checkResourceExample(t, ui)
		})
	}
}

func checkResourceExample(t *testing.T, ui flint.Client) {
	t.Helper()
	const origin = "http://127.0.0.1:8010"
	const email, password = "editor@example.test", "local-resource-example-password"
	app := laraveltest.New(t, options(t.TempDir(), "8010", crypt.GenerateKey(crypt.AES256CBC), ui))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
		laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()

	for _, row := range []models.Product{
		{Name: "Desk", Price: 150, Active: true, Revision: 1},
		{Name: "Pencil", Price: 20, Revision: 1},
	} {
		if err := model.Create(app.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}

	client := app.Client.WithoutRedirects()
	client.WithIP("127.0.0.1").Get(origin + "/").AssertOK().AssertSee("Product site")
	client.WithIP("192.0.2.2").Get(origin + "/").AssertStatus(http.StatusForbidden)
	client.WithIP("127.0.0.1").Get(origin + "/admin/products").AssertRedirect("/admin/login?return_to=%2Fadmin%2Fproducts")
	login := client.WithIP("127.0.0.1").Get(origin + "/admin/login").AssertOK()
	credentials := url.Values{"email": {email}, "password": {password}, "_token": {login.Request.Session().Token()}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		origin+"/admin/login", strings.NewReader(credentials.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signed := client.WithIP("127.0.0.1").Do(req).AssertRedirect("/admin")

	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/admin/products?sort=price", nil)
	for _, cookie := range (&http.Response{Header: signed.Header}).Cookies() {
		req.AddCookie(cookie)
	}
	client.WithIP("127.0.0.1").Do(req).AssertOK().AssertInertia("Flint/Resources/Index").
		AssertProp("rows.0.values.name", "Pencil").
		AssertProp("rows.0.deleteUrl", "/admin/products/2").
		AssertProp("rows.1.values.name", "Desk").
		AssertPropMissing("rows.1.deleteUrl")
}
