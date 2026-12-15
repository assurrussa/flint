package crud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type retryableFileResource struct {
	laravelmodel.Compiled
	laravelmodel.MediaResource
	mayUpdate bool
	mayRead   bool
}

func (r retryableFileResource) AuthorizeUploadRow(context.Context, string) error {
	if r.mayUpdate {
		return nil
	}
	return resource.ErrForbidden
}

func (r retryableFileResource) FileKey(context.Context, string, string) (string, error) {
	if r.mayRead {
		return "photos/current.png", nil
	}
	return "", resource.ErrForbidden
}

type retryableFileProcessor struct {
	resource.FileProcessor
	status string
	key    string
	target resource.UploadTarget
}

type legacyFileProcessor struct {
	resource.ResumableUpload
	result resource.ProcessingResult
}

func (p legacyFileProcessor) Processing(context.Context, resource.UploadTarget, string) (resource.ProcessingResult, error) {
	return p.result, nil
}

func (p *retryableFileProcessor) Lookup(
	context.Context, resource.UploadTarget, string, string,
) (resource.ProcessingResult, error) {
	return resource.ProcessingResult{State: p.status}, nil
}

func (p *retryableFileProcessor) RetryFile(_ context.Context, target resource.UploadTarget, key string) error {
	p.target, p.key = target, key
	return nil
}

func TestRetryFileProcessingRequiresReadableCurrentFailedFileAndRowEdit(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	for _, tc := range []struct {
		name, status                   string
		update, read, hidden, writable bool
		want                           int
	}{
		{name: "no edit permission", read: true, status: resource.ProcessingFailed, want: http.StatusForbidden},
		{name: "no read permission", update: true, status: resource.ProcessingFailed, want: http.StatusForbidden},
		{name: "hidden field", update: true, read: true, hidden: true, status: resource.ProcessingFailed, want: http.StatusNotFound},
		{name: "already pending", update: true, read: true, status: resource.ProcessingPending, want: http.StatusConflict},
		{name: "immutable failed file", update: true, read: true, status: resource.ProcessingFailed, want: http.StatusAccepted},
		{
			name: "editable failed file", update: true, read: true, writable: true,
			status: resource.ProcessingFailed, want: http.StatusAccepted,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			processor := &retryableFileProcessor{status: tc.status}
			h := resourceHandler{
				base: "/products", resource: retryableFileResource{mayUpdate: tc.update, mayRead: tc.read},
				fileFields: []resource.Field{{
					Key: "photo", Read: !tc.hidden, Update: tc.writable, Upload: &resource.Upload{Processing: processor},
				}},
			}
			kernel := &web.Kernel{Handler: func(r *web.Request) *web.Response {
				r.SetPathValue("id", "p1")
				r.SetPathValue("field", "photo")
				return h.retryFileProcessing(r)
			}}
			r := httptest.NewRequestWithContext(writer.Context(t.Context()), http.MethodPost, "/retry", nil)
			r.Header.Set("Accept", "application/json")
			response := httptest.NewRecorder()
			kernel.ServeHTTP(response, r)
			if response.Code != tc.want {
				t.Fatalf("retry returned status %d, want %d", response.Code, tc.want)
			}
			if tc.want == http.StatusAccepted {
				target := resource.UploadTarget{Resource: "products", RecordID: "p1", Field: "photo"}
				if processor.key != "photos/current.png" || processor.target != target {
					t.Fatalf("retry did not use the authorized current file: %+v", processor)
				}
			} else if processor.key != "" {
				t.Fatal("rejected request queued a retry")
			}
		})
	}
}

func TestSavedFileProcessingStatusRetainsLegacyResults(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	for _, tc := range []struct {
		name, managedState, legacyState string
		want                            fileProcessingResponse
	}{
		{name: "old file", legacyState: resource.ProcessingReady, want: fileProcessingResponse{
			Processing: resource.ProcessingReady, CopyURL: "/admin/products/p1/files/photo?variant=processed",
		}},
		{
			name: "old failed file", legacyState: resource.ProcessingFailed,
			want: fileProcessingResponse{Processing: resource.ProcessingFailed},
		},
		{
			name: "managed file", managedState: resource.ProcessingPending, legacyState: resource.ProcessingReady,
			want: fileProcessingResponse{Processing: resource.ProcessingPending},
		},
		{
			name: "managed failed file", managedState: resource.ProcessingFailed,
			want: fileProcessingResponse{Processing: resource.ProcessingFailed, Retryable: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			legacy := legacyFileProcessor{result: resource.ProcessingResult{
				State: tc.legacyState, Key: "photos/legacy-processed.png",
			}}
			h := resourceHandler{
				base: "/products", resource: retryableFileResource{mayUpdate: true, mayRead: true},
				fileFields: []resource.Field{{Key: "photo", Read: true, Update: true, Upload: &resource.Upload{
					Processing: &retryableFileProcessor{status: tc.managedState}, Resumable: legacy, Directory: "photos",
				}}},
			}
			kernel := &web.Kernel{Handler: func(r *web.Request) *web.Response {
				r.SetPathValue("id", "p1")
				r.SetPathValue("field", "photo")
				return h.fileProcessingStatus(r)
			}}
			response := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(writer.Context(t.Context()), http.MethodPost, "/processing-status", nil)
			kernel.ServeHTTP(response, request)
			var body fileProcessingResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); response.Code != http.StatusOK || err != nil || body != tc.want {
				t.Fatalf("status response = %d, %v, %v, want %v", response.Code, body, err, tc.want)
			}
		})
	}
}
