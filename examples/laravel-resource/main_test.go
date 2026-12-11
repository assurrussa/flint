package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/examples/laravel-resource/models"
)

func TestResourceExample(t *testing.T) {
	for _, ui := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(ui), func(t *testing.T) {
			checkResourceExample(t, ui, "")
		})
	}
}

func TestResourceNameSearchDatabases(t *testing.T) {
	for _, engine := range []string{"POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := os.Getenv("FLINT_TEST_RESOURCE_EXAMPLE_" + engine + "_URL")
			if dsn == "" {
				t.Skip("requires a disposable database")
			}
			checkResourceExample(t, flint.React, dsn)
		})
	}
}

func checkResourceExample(t *testing.T, ui flint.Client, dsn string) {
	t.Helper()
	const origin = "http://127.0.0.1:8010"
	const email, password = "editor@example.test", "local-resource-example-password"
	paging := datagrid.Pagination{Style: datagrid.Links, Sizes: []int{2, 5, 25}, DefaultSize: 25}
	opts := options(t.TempDir(), "8010", crypt.GenerateKey(crypt.AES256CBC), ui, paging)
	var categoryReads atomic.Int64
	opts.QueryListener = func(_ context.Context, query db.ExecutedQuery) {
		sql := strings.Map(func(r rune) rune {
			if r == '"' || r == '`' {
				return -1
			}
			return r
		}, strings.ToLower(query.SQL))
		if strings.HasPrefix(sql, "select") && strings.Contains(sql, "from categories") {
			categoryReads.Add(1)
		}
	}
	var fixtures []laraveltest.Option
	if dsn != "" {
		opts.Drivers = append(opts.Drivers, mysql.Driver, postgres.Driver)
		fixtures = append(fixtures, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	}
	app := laraveltest.New(t, opts, fixtures...)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
		laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()

	imageURL := "/demo-product.svg"
	for _, row := range []models.Product{
		{Name: "Desk", Price: 150, Active: true, Revision: 1, ImageURL: &imageURL},
		{Name: "Pencil", Price: 20, Revision: 1},
		{Name: "Desk 10%_!", Price: 300, Active: true, Revision: 1},
	} {
		if err := model.Create(app.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}

	client := app.Client.WithoutRedirects()
	client.WithIP("127.0.0.1").Get(origin + "/").AssertOK().AssertSee("Product site")
	client.WithIP("192.0.2.2").Get(origin + "/").AssertStatus(http.StatusForbidden)
	client.WithIP("127.0.0.1").Get(origin + "/admin/products").AssertRedirect("/admin/login?return_to=%2Fadmin%2Fproducts")
	client.WithIP("127.0.0.1").Get(origin + "/admin/products/create/choices?choice=category&q=Office").
		AssertStatus(http.StatusFound)
	login := client.WithIP("127.0.0.1").Get(origin + "/admin/login").AssertOK()
	credentials := url.Values{"email": {email}, "password": {password}, "_token": {login.Request.Session().Token()}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		origin+"/admin/login", strings.NewReader(credentials.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signed := client.WithIP("127.0.0.1").Do(req).AssertRedirect("/admin")

	browser := exampleBrowser{
		client: client.WithIP("127.0.0.1"), origin: origin,
		cookies: (&http.Response{Header: signed.Header}).Cookies(),
	}
	list := browser.get(t, t.Context(), "/admin/products?sort=price").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertProp("rows.0.values.name", "Pencil").
		AssertProp("rows.0.deleteUrl", "/admin/products/2").
		AssertProp("rows.1.values.name", "Desk").
		AssertProp("rows.1.values.image_url", imageURL).
		AssertProp("rows.1.values.thumbnail", imageURL).
		AssertProp("resource.fields.2.display", "image").
		AssertProp("resource.fields.3.display", "avatar").
		AssertProp("resource.fields.0.key", "id").
		AssertProp("resource.overflowActions.0", "delete").
		AssertProp("rows.0.values.id", "2").
		AssertPropMissing("rows.1.deleteUrl")
	for _, query := range []url.Values{
		{"filter.name": {"SK 10"}, "filter.active": {"true"}, "sort": {"-price"}},
		{"filter.name": {"%_!"}},
	} {
		browser.get(t, t.Context(), "/admin/products?"+query.Encode()).AssertOK().AssertProp("total", 1).
			AssertProp("rows.0.values.name", "Desk 10%_!")
	}
	browser.get(t, t.Context(), "/admin/products?filter.active=false&filter.name=Pen&sort=price").AssertOK().
		AssertProp("total", 1).AssertProp("rows.0.values.name", "Pencil")
	browser.get(t, t.Context(), "/admin/products?sort=price&perPage=2&page=2").AssertOK().
		AssertProp("formQuery", "page=2&perPage=2&sort=price").
		AssertProp("page", 2).AssertProp("pageSize", 2).
		AssertProp("gridPager.previous", "/admin/products?perPage=2&sort=price&page=1").
		AssertProp("gridPager.links.1.active", true).
		AssertProp("total", 3).AssertProp("rows.0.values.name", "Desk 10%_!").AssertPropMissing("rows.1")
	browser.get(t, t.Context(), "/admin/products/create?sort=price&perPage=2&page=2&ignored=1").
		AssertOK().AssertProp("backUrl", "/admin/products?page=2&perPage=2&sort=price").
		AssertProp("submitUrl", "/admin/products")
	browser.get(t, t.Context(), "/admin/products?perPage=2&page=3&sort=price&unrelated=not-a-filter").
		AssertOK().AssertProp("gridPager.refresh", "/admin/products?perPage=2&sort=price&page=2")

	for _, invalid := range []string{"perPage=3", "perPage=2&perPage=5", "page=0", "cursor=invalid", "page=1&cursor=invalid"} {
		browser.get(t, t.Context(), "/admin/products?"+invalid).AssertStatus(http.StatusBadRequest)
	}
	browser.token = list.Request.Session().Token()
	checkTrashLifecycle(t, app.Context(), browser)
	checkBulkRestore(t, app.Context(), browser)
	checkBulkActivation(t, app.Context(), browser)
	checkProductCategory(t, app.Context(), browser, &categoryReads)
	checkProductSizes(t, app.Context(), browser)
	checkCategoryChoicesSearch(t, app.Context(), browser)
	checkProductUpload(t, app.Context(), browser)
}

func TestNativeScrollResponse(t *testing.T) {
	t.Run("manual", func(t *testing.T) { checkNativeScrollResponse(t, false) })
	t.Run("auto", func(t *testing.T) { checkNativeScrollResponse(t, true) })
}

func checkNativeScrollResponse(t *testing.T, autoLoad bool) {
	t.Helper()
	const origin = "http://127.0.0.1:8010"
	const email, password = "editor@example.test", "local-resource-example-password"
	paging := datagrid.Pagination{Style: datagrid.LoadMore, Strategy: datagrid.Cursor, DefaultSize: 1, AutoLoad: autoLoad}
	app := laraveltest.New(t, options(t.TempDir(), "8010", crypt.GenerateKey(crypt.AES256CBC), flint.React, paging))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
		laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()
	for _, name := range []string{"First", "Second"} {
		row := models.Product{Name: name, Price: 10, Revision: 1}
		if err := model.Create(app.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}
	client := app.Client.WithoutRedirects().WithIP("127.0.0.1")
	login := client.Get(origin + "/admin/login").AssertOK()
	credentials := url.Values{"email": {email}, "password": {password}, "_token": {login.Request.Session().Token()}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, origin+"/admin/login",
		strings.NewReader(credentials.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signed := client.Do(req).AssertRedirect("/admin")
	cookies := (&http.Response{Header: signed.Header}).Cookies()
	version := ""
	get := func(path string) *http.Request {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+path, nil)
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		request.Header.Set("X-Inertia", "true")
		request.Header.Set("X-Inertia-Version", version)
		return request
	}
	version = client.Do(get("/admin/products?sort=name")).AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	page := client.Do(get("/admin/products?sort=name")).AssertOK().
		AssertProp("gridScroll.data.0.values.name", "First").AssertPropMissing("rows").
		AssertJSONPath("scrollProps.gridScroll.pageName", "cursor")
	if autoLoad {
		page.AssertProp("gridAutoLoad", true)
	} else {
		page.AssertPropMissing("gridAutoLoad")
	}
	var envelope struct {
		ScrollProps map[string]struct {
			NextPage string `json:"nextPage"`
		} `json:"scrollProps"`
	}
	if err := json.Unmarshal([]byte(page.Body), &envelope); err != nil {
		t.Fatal(err)
	}
	next := envelope.ScrollProps["gridScroll"].NextPage
	if next == "" {
		t.Fatal("Laravel scroll did not provide the next cursor")
	}
	selection := "?cursor=" + url.QueryEscape(next) + "&sort=name"
	client.Do(get("/admin/products/create"+selection)).AssertOK().
		AssertProp("backUrl", "/admin/products"+selection)
	client.Do(get("/admin/products/create?cursor=invalid")).AssertOK().AssertPropMissing("backUrl")
	appendPage := get("/admin/products?sort=name&cursor=" + url.QueryEscape(next))
	appendPage.Header.Set("X-Inertia-Partial-Component", "Flint/Resources/Index")
	appendPage.Header.Set("X-Inertia-Partial-Data", "gridScroll")
	appendPage.Header.Set("X-Inertia-Infinite-Scroll-Merge-Intent", "append")
	client.Do(appendPage).AssertOK().AssertProp("gridScroll.data.0.values.name", "Second").
		AssertPropMissing("rows").AssertJSONPath("mergeProps.0", "gridScroll.data").
		AssertJSONPath("matchPropsOn.0", "gridScroll.data.id")
}

type exampleBrowser struct {
	client  *webtest.Client
	origin  string
	cookies []*http.Cookie
	token   string
}

func (b exampleBrowser) request(t *testing.T, ctx context.Context, method, path, body string) *webtest.Response {
	t.Helper()
	req := httptest.NewRequestWithContext(ctx, method, b.origin+path, strings.NewReader(body))
	for _, cookie := range b.cookies {
		req.AddCookie(cookie)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-CSRF-TOKEN", b.token)
	}
	return b.client.Do(req)
}

func (b exampleBrowser) get(t *testing.T, ctx context.Context, path string) *webtest.Response {
	t.Helper()
	return b.request(t, ctx, http.MethodGet, path, "")
}

func checkTrashLifecycle(t *testing.T, ctx context.Context, b exampleBrowser) {
	t.Helper()
	const product = "/admin/products/2"
	const restore = product + "/restore"
	const list = "/admin/products?filter.name=Pencil"
	const trash = list + "&filter.deleted=true&sort=-price"

	b.request(t, ctx, http.MethodPatch, restore, `{"revision":"1"}`).AssertStatus(http.StatusNotFound)
	b.request(t, ctx, http.MethodDelete, "/admin/products/1", `{"revision":"1"}`).AssertStatus(http.StatusForbidden)
	b.request(t, ctx, http.MethodDelete, product, `{"revision":"1"}`).AssertOK().
		AssertJSONPath("notification.message", "Record moved to trash.")
	row, err := model.Query[models.Product]().Find(ctx, 2)
	if err != nil || row.DeletedAt == nil || row.Revision != 2 {
		t.Fatalf("soft delete did not keep a versioned row: %+v, %v", row, err)
	}
	b.get(t, ctx, list).AssertOK().AssertProp("total", 0)
	b.get(t, ctx, product+"/edit").AssertStatus(http.StatusNotFound)
	b.get(t, ctx, trash).AssertOK().AssertProp("total", 1).
		AssertProp("resource.canCreate", false).
		AssertProp("rows.0.restoreUrl", restore).AssertProp("rows.0.revision", "2").
		AssertPropMissing("rows.0.editUrl").AssertPropMissing("rows.0.deleteUrl")
	b.request(t, ctx, http.MethodPatch, restore, `{"revision":"2","values":{"name":"altered"}}`).AssertStatus(http.StatusBadRequest)
	b.request(t, ctx, http.MethodPatch, restore, `{"revision":"1"}`).AssertStatus(http.StatusConflict)
	b.request(t, ctx, http.MethodPatch, restore, `{"revision":"2"}`).AssertOK().
		AssertJSONPath("notification.message", "Record restored.")
	row, err = model.Query[models.Product]().Find(ctx, 2)
	if err != nil || row.DeletedAt != nil || row.Revision != 3 {
		t.Fatalf("restore did not recover a versioned row: %+v, %v", row, err)
	}
	b.get(t, ctx, list).AssertOK().AssertProp("total", 1).AssertProp("rows.0.values.name", "Pencil")
	b.get(t, ctx, trash).AssertOK().AssertProp("total", 0)
}

func checkBulkRestore(t *testing.T, ctx context.Context, b exampleBrowser) {
	t.Helper()
	const path = "/admin/products/bulk-restore"
	const trash = "/admin/products?filter.deleted=true&perPage=2"
	b.get(t, ctx, trash).AssertOK().AssertPropMissing("bulkRestoreUrl")
	ids := make([]string, 0, 2)
	for _, name := range []string{"Notebook", "Ruler"} {
		row := models.Product{Name: name, Price: 1, Revision: 1}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
		id := strconv.FormatInt(row.ID, 10)
		ids = append(ids, id)
		b.request(t, ctx, http.MethodDelete, "/admin/products/"+id, `{"revision":"1"}`).AssertOK()
	}
	b.get(t, ctx, trash).AssertOK().AssertProp("bulkRestoreUrl", path).AssertProp("total", 2)
	b.request(t, ctx, http.MethodPost, path, `{"records":[]}`).AssertStatus(http.StatusBadRequest)
	body := func(revision string) string {
		return fmt.Sprintf(`{"records":[{"id":%q,"revision":"2"},{"id":%q,"revision":%q}]}`, ids[0], ids[1], revision)
	}
	b.request(t, ctx, http.MethodPost, path, body("1")).AssertStatus(http.StatusConflict).
		AssertJSONPath("code", "records_changed")
	b.get(t, ctx, trash).AssertOK().AssertProp("total", 2)
	b.request(t, ctx, http.MethodPost, path, body("2")).AssertOK().
		AssertJSONPath("notification.message", "Restored records: 2.")
	b.get(t, ctx, trash).AssertOK().AssertProp("total", 0).AssertPropMissing("bulkRestoreUrl")
}

func checkBulkActivation(t *testing.T, ctx context.Context, b exampleBrowser) {
	t.Helper()
	const endpoint = "/admin/products/bulk-update/activate"
	const pencil = "/admin/products?filter.name=Pencil"
	list := b.get(t, ctx, pencil).AssertOK().AssertProp("bulkUpdates.0.url", endpoint).
		AssertPropMissing("bulkUpdates.0.values").AssertProp("rows.0.values.active", false)
	list.AssertProp("rows.0.revision", "3")
	const batch = `{"records":[{"id":"2","revision":"3"},{"id":"5","revision":"3"}]}`
	b.request(t, ctx, http.MethodPost, endpoint, `{"records":[{"id":"2","revision":"3"},{"id":"5","revision":"2"}]}`).
		AssertStatus(http.StatusConflict).AssertJSONPath("code", "records_changed")
	b.get(t, ctx, pencil).AssertOK().AssertProp("rows.0.values.active", false).AssertProp("rows.0.revision", "3")
	b.request(t, ctx, http.MethodPost, endpoint, `{"records":[{"id":"2","revision":"3"}],"values":{"active":false}}`).
		AssertStatus(http.StatusBadRequest)
	b.request(t, ctx, http.MethodPost, "/admin/products/bulk-update/unknown", batch).AssertStatus(http.StatusForbidden)
	b.request(t, ctx, http.MethodPost, endpoint, batch).AssertOK().
		AssertJSONPath("notification.message", "Selected records updated.")
	b.get(t, ctx, pencil).AssertOK().AssertProp("rows.0.values.active", true).AssertProp("rows.0.revision", "4")
	b.get(t, ctx, "/admin/products?filter.name=Ruler").AssertOK().
		AssertProp("rows.0.values.active", true).AssertProp("rows.0.revision", "4")
}

func checkProductCategory(t *testing.T, ctx context.Context, browser exampleBrowser, reads *atomic.Int64) {
	t.Helper()
	const products = "/admin/products"
	office := models.Category{Name: "Office"}
	moved := models.Category{Name: "Accessories"}
	for _, category := range []*models.Category{&office, &moved} {
		if err := model.Create(ctx, category); err != nil {
			t.Fatal(err)
		}
	}
	first, second := strconv.FormatInt(office.ID, 10), strconv.FormatInt(moved.ID, 10)
	create := browser.get(t, ctx, products+"/create").AssertOK()
	create.AssertProp("choices.category.0.label", "Office").AssertProp("choices.category.0.value", first).
		AssertProp("choices.category.1.label", "Accessories").AssertPropMissing("choices.category.2")
	browser.request(t, ctx, http.MethodPost, products,
		fmt.Sprintf(`{"values":{"name":"Linked one","price":"300","category":%q}}`, first)).AssertOK()
	browser.request(t, ctx, http.MethodPost, products,
		fmt.Sprintf(`{"values":{"name":"Linked two","price":"500","category":%q}}`, second)).AssertOK()
	list := products + "?filter.name=Linked&sort=price"
	reads.Store(0)
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.0.values.category", "Office").
		AssertProp("rows.1.values.category", "Accessories").
		AssertProp("rows.0.values.name", "Linked one · Office").
		AssertProp("rows.1.values.name", "Linked two · Accessories").AssertPropMissing("choices")
	if calls := reads.Load(); calls != 1 {
		t.Fatalf("read %d category queries for two products, want one", calls)
	}
	reads.Store(0)
	browser.get(t, ctx, products+"?filter.name=not-found").AssertOK().AssertProp("total", 0)
	if calls := reads.Load(); calls != 0 {
		t.Fatalf("read %d category queries for an empty page", calls)
	}

	product, err := model.Query[models.Product]().WhereEq("name", "Linked one").First(ctx)
	if err != nil || product.CategoryID == nil || *product.CategoryID != office.ID {
		t.Fatalf("created relation = %+v, %v", product, err)
	}
	edit := fmt.Sprintf("%s/%d", products, product.ID)
	browser.get(t, ctx, edit+"/edit").AssertOK().AssertProp("record.values.category", first).
		AssertProp("choices.category.1.value", second).AssertProp("record.values.name", "Linked one")
	if err := model.Update(ctx, &moved, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}

	// A choice that was available when the form opened can be revoked before
	// submit. A missing ID and a hidden ID are both ordinary validation errors.
	for _, id := range []string{second, "999999"} {
		browser.request(t, ctx, http.MethodPatch, edit,
			fmt.Sprintf(`{"revision":"1","values":{"price":"999","category":%q}}`, id)).
			AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.category", "invalid_choice")
		browser.request(t, ctx, http.MethodPost, products,
			fmt.Sprintf(`{"values":{"name":"Denied","price":"5","category":%q}}`, id)).
			AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.category", "invalid_choice")
	}
	stored, err := model.Query[models.Product]().Find(ctx, product.ID)
	if err != nil || stored.Price != 300 || stored.Revision != 1 || stored.CategoryID == nil || *stored.CategoryID != office.ID {
		t.Fatalf("rejected update changed the product: %+v, %v", stored, err)
	}
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.1.values.category", nil).
		AssertProp("rows.1.values.name", "Linked two")
	hidden, err := model.Query[models.Product]().WhereEq("name", "Linked two").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	browser.get(t, ctx, fmt.Sprintf("%s/%d/edit", products, hidden.ID)).AssertOK().
		AssertPropMissing("record.values.category").AssertPropMissing("choices.category.1")
	browser.request(t, ctx, http.MethodPatch, edit, `{"revision":"1","values":{"category":null}}`).AssertOK()
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.0.values.category", nil).
		AssertProp("rows.0.values.name", "Linked one")
}

func checkCategoryChoicesSearch(t *testing.T, ctx context.Context, browser exampleBrowser) {
	t.Helper()
	const create = "/admin/products/create"
	const endpoint = create + "/choices?choice=category"
	for i := range 52 {
		row := models.Category{Name: fmt.Sprintf("Choice fixture %02d", i)}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	match := models.Category{Name: "Choice target %_!"}
	hidden := models.Category{Name: "Choice target %_! hidden", DeletedAt: &now}
	for _, row := range []*models.Category{&match, &hidden} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	browser.get(t, ctx, create).AssertOK().AssertProp("choiceSearchUrls.category", endpoint).
		AssertPropMissing("choiceSearchUrls.size").AssertPropMissing("choices.category.50").AssertDontSee(match.Name)
	term := "&q=" + url.QueryEscape("%_!")
	browser.get(t, ctx, endpoint+term).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("choices.0.label", match.Name).
		AssertJSONPath("choices.0.value", strconv.FormatInt(match.ID, 10)).AssertDontSee(hidden.Name)
	browser.get(t, ctx, "/admin/products/1/edit/choices?choice=category"+term).AssertOK().
		AssertJSONPath("choices.0.label", match.Name)
	browser.get(t, ctx, "/admin/products/999999/edit/choices?choice=category"+term).AssertStatus(http.StatusNotFound)
	browser.get(t, ctx, create+"/choices?choice=size"+term).AssertStatus(http.StatusNotFound)
	browser.get(t, ctx, endpoint+"&q=one&q=two").AssertStatus(http.StatusBadRequest)
	browser.get(t, ctx, endpoint+"&q="+strings.Repeat("a", 101)).AssertStatus(http.StatusBadRequest)
	browser.request(t, ctx, http.MethodPost, "/admin/products",
		fmt.Sprintf(`{"values":{"name":"Selected from search","price":"5","category":%q}}`, strconv.FormatInt(match.ID, 10))).AssertOK()
	created, err := model.Query[models.Product]().WhereEq("name", "Selected from search").First(ctx)
	if err != nil || created.CategoryID == nil || *created.CategoryID != match.ID {
		t.Fatalf("search selection did not persist: %+v, %v", created, err)
	}
}

func checkProductSizes(t *testing.T, ctx context.Context, browser exampleBrowser) {
	t.Helper()
	const products = "/admin/products"
	const list = products + "?filter.name=Choice%20fixture"
	browser.get(t, ctx, products+"/create").AssertOK().
		AssertProp("choices.size.0.label", "Small").AssertProp("choices.sizes.2.value", "L")
	browser.request(t, ctx, http.MethodPost, products,
		`{"values":{"name":"Choice fixture","price":"5","size":"M","sizes":["S","L"]}}`).AssertOK()
	row, err := model.Query[models.Product]().WhereEq("name", "Choice fixture").First(ctx)
	if err != nil || row.Size == nil || *row.Size != "M" || row.Sizes == nil || !slices.Equal(row.Sizes.V, []string{"S", "L"}) {
		t.Fatalf("choice keys were not stored: %+v, %v", row, err)
	}
	path := fmt.Sprintf("%s/%d", products, row.ID)
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.0.values.size", "Medium").
		AssertProp("rows.0.values.sizes", "Small, Large")
	browser.get(t, ctx, path+"/edit").AssertOK().AssertProp("record.values.size", "M").
		AssertProp("record.values.sizes.0", "S").AssertProp("record.values.sizes.1", "L")
	browser.request(t, ctx, http.MethodPatch, path, `{"revision":"1","values":{"size":"XL","sizes":["S","S"]}}`).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.size", "invalid_choice").
		AssertJSONPath("errorCodes.sizes", "invalid_choice")
	browser.request(t, ctx, http.MethodPatch, path, `{"revision":"1","values":{"sizes":["XL"]}}`).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.sizes", "invalid_choice")
	if err := model.Update(ctx, &row, db.Values{"sizes": db.NewJSON([]string{"L", "RETIRED"})}); err != nil {
		t.Fatal(err)
	}
	browser.get(t, ctx, path+"/edit").AssertOK().AssertProp("record.values.sizes.1", "RETIRED")
	browser.request(t, ctx, http.MethodPatch, path, `{"revision":"1","values":{"price":"6"}}`).AssertOK()
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.0.values.sizes", "Large, RETIRED")
	browser.request(t, ctx, http.MethodPatch, path, `{"revision":"2","values":{"size":null,"sizes":[]}}`).AssertOK()
	browser.get(t, ctx, list).AssertOK().AssertProp("rows.0.values.size", nil).AssertProp("rows.0.values.sizes", "")
	stored, err := model.Query[models.Product]().Find(ctx, row.ID)
	if err != nil || stored.Size != nil || stored.Sizes == nil || len(stored.Sizes.V) != 0 {
		t.Fatalf("cleared choice keys were not stored: %+v, %v", stored, err)
	}
}
