package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/examples/laravel-resource/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestResumableReceiptUsesRecordAndRevision(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) { checkResumableReceipt(t, client) })
	}
}

func checkResumableReceipt(t *testing.T, ui flint.Client) {
	t.Helper()
	const origin = "http://127.0.0.1:8010"
	const email, password = "editor@example.test", "local-resource-example-password"
	provider := &testResumable{allowNew: true}
	var pages int
	config := options(t.TempDir(), "8010", crypt.GenerateKey(crypt.AES256CBC), ui, datagrid.Pagination{})
	config.Packages = []laravel.Package{flint.NewWithModules(
		flint.Config{
			IndependentAuth: true, Client: ui,
			UploadProfiles: map[string]resource.Upload{
				"resumable-image": {
					Mode: resource.TUS, Resumable: provider, Preview: resource.Image,
					MaxBytes: 1024, MediaTypes: []string{"image/png"},
				},
			},
		}, flint.Dashboard(), flint.Sidebar(),
		flint.Module{ID: "test.shell", Share: func(r *web.Request, _ *flint.PanelState) error {
			if strings.Contains(r.URL.Path, "/files/photo") && r.Method == http.MethodGet {
				return errors.New("file downloads cannot depend on a shell service")
			}
			pages++
			return nil
		}},
		flint.CRUD(flint.Model(flint.Resource[models.Product]{
			Key: "products", Title: "Products", UploadDirectory: "photos", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
			Fields: []flint.Field{
				fields.Text("name", "Name", fields.Editable()),
				fields.FileFromProfile("photo", "Photo", "resumable-image", fields.Column("photo_key")),
			},
		}, flint.ModelOptions[models.Product]{
			Scope: func(_ context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] { return q },
			Authorize: func(ctx context.Context, _ resource.Operation, _ *models.Product) error {
				if _, ok := flint.PrincipalFrom(ctx); !ok {
					return resource.ErrForbidden
				}
				return nil
			},
		})),
	)}
	app := laraveltest.New(t, config)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
		laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()
	for _, name := range []string{"First", "Second"} {
		row := models.Product{Name: name, Revision: 1}
		if err := model.Create(app.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}
	for key, content := range map[string]string{"photos/test.png": "test", "photos/processed.png": "copy"} {
		if err := storage.Put(app.Context(), key, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	client := app.Client.WithoutRedirects().WithIP("127.0.0.1")
	login := client.Get(origin + "/admin/login").AssertOK()
	credentials := url.Values{"email": {email}, "password": {password}, "_token": {login.Request.Session().Token()}}
	body := strings.NewReader(credentials.Encode())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, origin+"/admin/login", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signed := client.Do(req).AssertRedirect("/admin")
	browser := exampleBrowser{client: client, origin: origin, cookies: (&http.Response{Header: signed.Header}).Cookies()}
	const edit = "/admin/products/1/edit"
	const item = "/admin/products/1"
	const other = "/admin/products/2"
	const status = item + "/files/photo/tus-status"
	const receipt = `{"receipt":"receipt-1"}`
	const mutation = `{"revision":"1","uploads":{"photo":"receipt-1"}}`
	page := browser.get(t, t.Context(), edit).AssertOK().
		AssertProp("tusUploads.photo.endpoint", "/uploads/tus").AssertProp("tusUploads.photo.statusUrl", status).
		AssertProp("tusUploads.photo.processingMetadata.context", "compress")
	browser.token = page.Request.Session().Token()
	browser.get(t, t.Context(), "/admin/products/create").AssertOK().AssertPropMissing("tusUploads")

	browser.request(t, t.Context(), http.MethodPost, status, receipt).AssertStatus(http.StatusAccepted)
	browser.request(t, t.Context(), http.MethodPatch, item, mutation).AssertStatus(http.StatusUnprocessableEntity)
	provider.ready = true
	browser.request(t, t.Context(), http.MethodPost, status, receipt).AssertOK().AssertJSONPath("ready", true)
	browser.request(t, t.Context(), http.MethodPatch, other, mutation).AssertStatus(http.StatusUnprocessableEntity)
	browser.request(t, t.Context(), http.MethodPatch, item, `{"revision":"999","uploads":{"photo":"receipt-1"}}`).
		AssertStatus(http.StatusConflict)
	browser.request(t, t.Context(), http.MethodPatch, item,
		`{"revision":"1","values":{"photo":null},"uploads":{"photo":"receipt-1"}}`).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.photo", "Send one value for this field.")
	browser.request(t, t.Context(), http.MethodPatch, item, mutation).AssertOK()
	record, err := model.Query[models.Product]().Find(app.Context(), 1)
	if err != nil || record.PhotoKey == nil || *record.PhotoKey != "photos/test.png" || record.Revision != 2 {
		t.Fatalf("expected only finalized attachment: %#v, %v", record, err)
	}
	provider.allowNew = false
	browser.get(t, t.Context(), edit).AssertOK().
		AssertPropMissing("tusUploads.photo.processingMetadata").AssertProp("tusUploads.photo.processingStatus", true)
	const copyURL = item + "/files/photo?variant=processed"
	browser.request(t, t.Context(), http.MethodPost, status, "{}").AssertOK().
		AssertJSONPath("processing", "ready").AssertJSONPath("copyUrl", copyURL)
	before := pages
	browser.get(t, t.Context(), copyURL).AssertOK()
	partial := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+copyURL, nil)
	for _, cookie := range browser.cookies {
		partial.AddCookie(cookie)
	}
	partial.Header.Set("Range", "bytes=0-1")
	client.Do(partial).AssertStatus(http.StatusPartialContent)
	if before == 0 || pages != before {
		t.Fatalf("share calls before/after file reads = %d/%d", before, pages)
	}
	browser.request(t, t.Context(), http.MethodPatch, item, `{"revision":"2","values":{"photo":null}}`).AssertOK()
	record, err = model.Query[models.Product]().Find(app.Context(), 1)
	if err != nil || record.PhotoKey != nil || record.Revision != 3 {
		t.Fatalf("detach did not clear only the reference: %#v, %v", record, err)
	}
	content, err := storage.Get(app.Context(), "photos/test.png")
	if err != nil || string(content) != "test" {
		t.Fatalf("detach lost finalized bytes: %q, %v", content, err)
	}
}

type testResumable struct{ ready, allowNew bool }

func (p *testResumable) Prepare(context.Context, resource.UploadTarget) (resource.TusClient, error) {
	client := resource.TusClient{Endpoint: "/uploads/tus", ChunkSize: 32}
	if p.allowNew {
		client.ProcessingMetadata = map[string]string{"context": "compress"}
	}
	return client, nil
}

func (p *testResumable) Processing(
	_ context.Context, target resource.UploadTarget, original string,
) (resource.ProcessingResult, error) {
	if target.Resource != "products" || target.Field != "photo" {
		return resource.ProcessingResult{}, resource.ErrNotFound
	}
	if p.ready && original == "photos/test.png" {
		return resource.ProcessingResult{State: resource.ProcessingReady, Key: "photos/processed.png"}, nil
	}
	return resource.ProcessingResult{}, nil
}

func (p *testResumable) Resolve(
	_ context.Context, target resource.UploadTarget, receipt string,
) (resource.CompletedUpload, error) {
	if target.Resource != "products" || target.Field != "photo" {
		return resource.CompletedUpload{}, errors.New("invalid fixture target")
	}
	if target.RecordID != "1" || receipt != "receipt-1" {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	if !p.ready {
		return resource.CompletedUpload{}, resource.ErrUploadPending
	}

	return resource.CompletedUpload{Key: "photos/test.png", Size: 4, MediaType: "image/png"}, nil
}
