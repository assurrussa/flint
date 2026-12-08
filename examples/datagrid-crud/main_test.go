package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/model"
)

func TestStandaloneCatalog(t *testing.T) {
	c, err := newCatalog()
	if err != nil {
		t.Fatal(err)
	}
	app, err := laravel.New(c.options("8000"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := app.Context(t.Context())
	if err := seed(ctx); err != nil {
		t.Fatal(err)
	}

	var cookie []*http.Cookie
	request := func(method, path string, form url.Values, status int) string {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1:8000"+path, strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:12345"
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, v := range cookie {
			r.AddCookie(v)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if next := w.Result().Cookies(); len(next) > 0 {
			cookie = next
		}
		return w.Body.String()
	}
	get := func(path string) string { return request(http.MethodGet, path, nil, http.StatusOK) }
	page := get("/")
	contains(t, page, "Notebook", "Retired planner", "Pencil")
	absent(t, page, "/products/2/trash", "/products/1/purge")
	value := regexp.MustCompile(`name="_token" value="([^"]+)"`).FindStringSubmatch(page)
	if len(value) != 2 {
		t.Fatal("no Laravel CSRF field")
	}
	post := func(path string, form url.Values, status int) {
		if form == nil {
			form = url.Values{}
		}
		form.Set("_token", value[1])
		request(http.MethodPost, path, form, status)
	}
	filtered := get("/?status=archived")
	contains(t, filtered, "Retired planner")
	absent(t, filtered, ">Notebook<", ">Pencil<")
	defaultSort := get("/?search=&status=&sort=&direction=desc")
	contains(t, defaultSort, "3 matching products", ">Notebook<", ">Retired planner<", ">Pencil<")
	absent(t, defaultSort, `name="direction" value="desc" checked`)
	if strings.Index(defaultSort, ">Notebook<") >= strings.Index(defaultSort, ">Pencil<") {
		t.Fatal("empty sort must keep default order")
	}
	request(http.MethodGet, "/?sort=unknown&direction=desc", nil, http.StatusBadRequest)
	sorted := get("/?sort=price&direction=desc")
	if strings.Index(sorted, ">Retired planner<") >= strings.Index(sorted, ">Pencil<") {
		t.Fatal("sort was not applied")
	}
	request(http.MethodPost, "/products/1/trash", nil, http.StatusForbidden)
	post("/products/2/trash", nil, http.StatusForbidden)
	post("/products/1/purge", url.Values{"confirm": {"yes"}}, http.StatusForbidden)
	post("/products", url.Values{"name": {"Pen case"}, "status": {"active"}, "price": {"500"}}, http.StatusSeeOther)
	contains(t, get("/?search=Pen+case"), "Created: Pen case", ">Pen case<")
	contains(t, get("/"), "page=2")
	contains(t, get("/?page=2"), ">Pen case<", "page=1")
	post("/products/4/edit", url.Values{"name": {"Travel case"}, "status": {"active"}, "price": {"530"}}, http.StatusSeeOther)
	contains(t, get("/?search=Travel+case"), "Updated: Travel case")
	post("/products/4/trash", nil, http.StatusSeeOther)
	p, err := model.Query[Product]().Find(ctx, 4)
	if err != nil || p.DeletedAt == nil {
		t.Fatalf("soft delete must retain a dated row: %+v, %v", p, err)
	}
	absent(t, get("/?search=Travel+case"), ">Travel case<")
	deleted := get("/?view=trash")
	contains(t, deleted, ">Travel case<", "Moved to trash: Travel case", "/products/4/restore", "/products/4/purge")
	absent(t, deleted, "/products/4/edit")
	post("/products/4/restore", nil, http.StatusSeeOther)
	contains(t, get("/?search=Travel+case"), ">Travel case<", "Restored: Travel case")
	post("/products/4/trash", nil, http.StatusSeeOther)
	post("/products/4/purge", nil, http.StatusUnprocessableEntity)
	post("/products/4/purge", url.Values{"confirm": {"yes"}}, http.StatusSeeOther)
	deleted = get("/?view=trash")
	contains(t, deleted, "Deleted permanently: Travel case", "0 matching products")
	absent(t, deleted, ">Travel case<")
	if _, err := model.Query[Product]().Find(ctx, 4); err == nil {
		t.Fatal("permanent deletion retained the record")
	}
}

func contains(t *testing.T, body string, values ...string) {
	t.Helper()
	for _, v := range values {
		if !strings.Contains(body, v) {
			t.Errorf("response does not contain %q", v)
		}
	}
}

func absent(t *testing.T, body string, values ...string) {
	t.Helper()
	for _, v := range values {
		if strings.Contains(body, v) {
			t.Errorf("response unexpectedly contains %q", v)
		}
	}
}
