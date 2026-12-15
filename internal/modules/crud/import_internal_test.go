package crud

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type failingImport struct {
	laravelmodel.Compiled
	laravelmodel.Importable
	admission error
	preview   error
}

func (f failingImport) ImportFormats() []excel.Format { return []excel.Format{excel.CSV} }

func (f failingImport) ImportMaxBytes() int64 { return 1024 }

func (f failingImport) PrepareImport(context.Context) (func(importing.Request) (importing.Preview, error), error) {
	if f.admission != nil {
		return nil, f.admission
	}
	return func(importing.Request) (importing.Preview, error) {
		return importing.Preview{}, f.preview
	}, nil
}

func TestImportUnavailablePolicyHidesUnderlyingErrors(t *testing.T) {
	const private = "private-policy-data"
	for _, tc := range []struct {
		name      string
		list      bool
		admission bool
		cause     error
	}{
		{"list admission", true, true, resource.ErrForbidden},
		{"preview admission", false, true, &resource.ValidationError{Fields: map[string]string{"name": private}}},
		{"record", false, false, &resource.ConflictError{Current: resource.Record{ID: private}}},
		{"limit", false, false, importing.ErrLimit},
		{"mapping", false, false, importing.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := errors.Join(rbac.ErrUnavailable, tc.cause)
			f := failingImport{preview: err}
			if tc.admission {
				f.admission = err
			}
			h := resourceHandler{resource: f, base: "/products"}
			kernel := &web.Kernel{Handler: func(r *web.Request) *web.Response {
				if tc.list {
					if err := h.putImport(r, inertia.Props{}); err != nil {
						return h.resourceError(r, err)
					}
					return web.Text("ok")
				}
				if err := r.ParseInput(); err != nil {
					return web.Fail(err)
				}
				return h.previewImport(r)
			}}
			req := importMultipart(t, map[string]string{"format": "csv"}, 1, "name\nLamp")
			if tc.list {
				req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/products", nil)
			}
			rec := httptest.NewRecorder()
			kernel.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), private) {
				t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestImportMultipart(t *testing.T) {
	const input = "Item\nLamp"
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	for _, tc := range []struct {
		name, mapping string
		extra         bool
		files, limit  int
		want          error
	}{
		{"automatic", "", false, 1, len(input), nil},
		{"manual", `{"name":1}`, false, 1, len(input), nil},
		{"duplicate", `{"name":1,"na\u006de":2}`, false, 1, len(input), importing.ErrInvalid},
		{"two objects", `{"name":1}{}`, false, 1, len(input), importing.ErrInvalid},
		{"null", "null", false, 1, len(input), importing.ErrInvalid},
		{"string index", `{"name":"1"}`, false, 1, len(input), importing.ErrInvalid},
		{"extra input", "", true, 1, len(input), importing.ErrInvalid},
		{"missing file", "", false, 0, len(input), importing.ErrInvalid},
		{"duplicate file", "", false, 2, len(input), importing.ErrInvalid},
		{"oversized", "", false, 1, len(input) - 1, importing.ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := map[string]string{"format": "csv"}
			if tc.mapping != "" {
				form["mapping"] = tc.mapping
			}
			if tc.extra {
				form["apply"] = "true"
			}
			req := importMultipart(t, form, tc.files, input)
			visited := false
			check := func(req importing.Request) (importing.Preview, error) {
				visited = true
				return checkImportRequest(t, req, input)
			}
			kernel := &web.Kernel{Handler: func(r *web.Request) *web.Response {
				if err := r.ParseInput(); err != nil {
					return web.Fail(err)
				}
				p, err := readImport(r, int64(tc.limit), check)
				if !errors.Is(err, tc.want) || err == nil && (p.Total != 1 || p.Ready != (tc.mapping != "")) {
					t.Errorf("got %+v, %v, want %v", p, err, tc.want)
				}
				return web.Text("done")
			}}
			response := httptest.NewRecorder()
			kernel.ServeHTTP(response, req)
			if response.Code != http.StatusOK || visited != (tc.want == nil) {
				t.Fatalf("response %d, visited %t", response.Code, visited)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatalf("temporary uploads left: %v, %v", files, err)
			}
		})
	}
}

func checkImportRequest(t *testing.T, req importing.Request, data string) (importing.Preview, error) {
	t.Helper()
	if req.Size != int64(len(data)) || req.Format != excel.CSV {
		t.Errorf("wrong input: %+v", req)
	}
	fields := []importing.Field{{Key: "name"}}
	return importing.Read(t.Context(), req, fields, 1, req.Size, func(row importing.Row) error {
		if row.Values["name"] != "Lamp" {
			t.Errorf("unexpected row: %+v", row)
		}
		return nil
	})
}

func importMultipart(t *testing.T, fields map[string]string, files int, data string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for range files {
		f, err := w.CreateFormFile("file", "test.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/products/import/preview", &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	return r
}

func (f failingImport) PrepareImportApply(context.Context) (func(importing.ApplyRequest) (importing.Report, error), error) {
	return nil, f.admission
}

func TestApplyImportNeverDisplaysPolicyRecords(t *testing.T) {
	const secret = "private-product"
	for _, tc := range []struct {
		cause error
		want  int
	}{
		{resource.ErrForbidden, http.StatusForbidden},
		{resource.ErrNotFound, http.StatusNotFound},
		{rbac.ErrUnavailable, http.StatusServiceUnavailable},
	} {
		err := errors.Join(tc.cause, &resource.ConflictError{Current: resource.Record{ID: secret}},
			&resource.ValidationError{Fields: map[string]string{"name": secret}})
		h := resourceHandler{resource: failingImport{admission: err}, base: "/products"}
		kernel := &web.Kernel{Handler: h.applyImport}
		req := importMultipart(t, map[string]string{"format": "csv", "confirmation": "example"}, 1, "name\nLamp")
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		kernel.ServeHTTP(rec, req)
		if rec.Code != tc.want || strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("unsafe error: %d %s", rec.Code, rec.Body.String())
		}
	}
}
