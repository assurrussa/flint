package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/examples/laravel-resource/models"
)

func checkProductUpload(t *testing.T, ctx context.Context, b exampleBrowser) {
	t.Helper()
	encoded := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg=="
	png, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	change := func(ctx context.Context, method, path, mutation, field string, content []byte) *webtest.Response {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("mutation", mutation); err != nil {
			t.Fatal(err)
		}
		part, err := writer.CreateFormFile("files["+field+"]", "original.user-controlled")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(ctx, method, b.origin+path, &body)
		for _, cookie := range b.cookies {
			req.AddCookie(cookie)
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-CSRF-TOKEN", b.token)
		return b.client.Do(req)
	}
	const products = "/admin/products"
	const mutation = `{"values":{"name":"Upload fixture","price":"10","active":false}}`
	change(ctx, http.MethodPost, products, mutation, "price", png).AssertStatus(http.StatusUnprocessableEntity)
	change(ctx, http.MethodPost, products, mutation, "photo", []byte("not an image")).AssertStatus(http.StatusUnprocessableEntity)
	change(ctx, http.MethodPost, products, `{"values":{"name":"Invalid product"}}`, "photo", png).
		AssertStatus(http.StatusUnprocessableEntity)
	change(ctx, http.MethodPost, products, mutation, "photo", png).AssertOK()
	row, err := model.Query[models.Product]().WhereEq("name", "Upload fixture").First(ctx)
	if err != nil || row.PhotoKey == nil {
		t.Fatalf("photo key not recorded: %#v, %v", row, err)
	}
	old := *row.PhotoKey
	record := fmt.Sprintf("%s/%d", products, row.ID)
	link := record + "/files/photo"
	b.get(t, ctx, record+"/edit").AssertOK().AssertProp("record.values.photo", link)
	b.request(t, ctx, http.MethodPatch, record, `{"revision":"1","values":{"photo":"other/object.png"}}`).
		AssertStatus(http.StatusUnprocessableEntity)
	change(ctx, http.MethodPatch, record, `{"revision":"999"}`, "photo", png).AssertStatus(http.StatusConflict)
	count := 0
	for _, err := range storage.From(ctx).Files(ctx, "product-photos") {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("invalid mutations should not store an object: %d keys", count)
	}

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, b.origin+link, nil)
	req.Header.Set("Range", "bytes=0-7")
	for _, cookie := range b.cookies {
		req.AddCookie(cookie)
	}
	download := b.client.Do(req).AssertStatus(http.StatusPartialContent).
		AssertHeader("Content-Type", "image/png").
		AssertHeader("Cache-Control", "private, no-store")
	if download.Body != string(png[:8]) {
		t.Fatalf("unexpected range bytes: %x", download.Body)
	}
	b.client.NewBrowser().WithoutRedirects().WithIP("127.0.0.1").Get(b.origin + link).AssertStatus(http.StatusFound)

	change(ctx, http.MethodPatch, record, `{"revision":"1"}`, "photo", png).AssertOK()
	after, err := model.Query[models.Product]().Find(ctx, row.ID)
	if err != nil || after.PhotoKey == nil || *after.PhotoKey == old || after.Revision != 2 {
		t.Fatalf("replacement did not commit: %#v, %v", after, err)
	}
	for _, key := range []string{old, *after.PhotoKey} {
		content, err := storage.Get(ctx, key)
		if err != nil || !bytes.Equal(content, png) {
			t.Fatalf("lost object %q: %x %v", key, content, err)
		}
	}
	b.request(t, ctx, http.MethodDelete, record, `{"revision":"2"}`).AssertOK()
	b.get(t, ctx, products+"?filter.deleted=true&filter.name=Upload+fixture").
		AssertOK().AssertProp("total", 1).AssertPropMissing("rows.0.values.photo")
	b.get(t, ctx, link).AssertStatus(http.StatusNotFound)
	b.request(t, ctx, http.MethodPatch, record+"/restore", `{"revision":"3"}`).AssertOK()
	b.get(t, ctx, products+"?filter.name=Upload+fixture").AssertOK().AssertProp("rows.0.values.photo", link)

	const detach = `{"revision":"4","values":{"photo":null}}`
	b.request(t, ctx, http.MethodPatch, record, `{"revision":"2","values":{"photo":null}}`).
		AssertStatus(http.StatusConflict)
	b.get(t, ctx, link).AssertOK()
	change(ctx, http.MethodPatch, record, detach, "photo", png).AssertStatus(http.StatusUnprocessableEntity)
	b.request(t, ctx, http.MethodPatch, record, detach).AssertOK()
	b.get(t, ctx, link).AssertStatus(http.StatusNotFound)
	cleared, err := model.Query[models.Product]().Find(ctx, row.ID)
	if err != nil || cleared.PhotoKey != nil || cleared.Revision != 5 {
		t.Fatalf("detach did not clear only the reference: %#v, %v", cleared, err)
	}
	content, err := storage.Get(ctx, *after.PhotoKey)
	if err != nil || !bytes.Equal(content, png) {
		t.Fatalf("detach lost stored bytes: %x, %v", content, err)
	}
}
