package resourcefiles_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/internal/resourcefiles"
	"github.com/assurrussa/flint/resource"
)

type inlineVideoProcessor struct{ resource.RichTextVideoUpload }

func (inlineVideoProcessor) RequiresVideoProcessing() bool { return true }

func TestMultipartAutomaticVideoProcessing(t *testing.T) {
	mp4 := []byte("\x00\x00\x00\x20ftypisom\x00\x00\x02\x00isomiso2avc1mp41\x00\x00\x00\x08free")
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	for _, tc := range []struct {
		label     string
		content   []byte
		allowlist []string
		provider  resource.RichTextVideoUpload
		allowed   []string
		rejected  bool
	}{
		{"preserve optional choice", mp4, []string{"video/mp4"}, nil, []string{"video/mp4"}, false},
		{"require editor for MP4-only attachment", mp4, []string{"video/mp4"}, inlineVideoProcessor{}, nil, true},
		{"keep multipart photos", png, []string{"image/png", "video/mp4"}, inlineVideoProcessor{}, []string{"image/png"}, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			settings := &resource.Upload{Mode: resource.Multipart, MaxBytes: 1024, MediaTypes: tc.allowlist, InlineVideo: tc.provider}
			if got := resourcefiles.MultipartMediaTypes(settings); !slices.Equal(got, tc.allowed) {
				t.Fatalf("multipart types %v, want %v", got, tc.allowed)
			}
			client := webtest.New(t, &web.Kernel{Handler: func(r *web.Request) *web.Response {
				var form struct {
					File *web.Upload `json:"file"`
				}
				if err := r.BindInto(&form); err != nil {
					return web.Fail(err)
				}
				if err := resourcefiles.Validate(form.File, settings); err != nil {
					if errors.Is(err, resourcefiles.ErrUseVideoEditor) {
						return web.Text(err.Error()).WithStatus(http.StatusUnprocessableEntity)
					}
					return web.Fail(err)
				}
				return web.Text("accepted")
			}})
			reply := client.Upload("/", nil, webtest.File{Field: "file", Name: "trusted-name.png", Content: tc.content})
			if tc.rejected {
				reply.AssertStatus(http.StatusUnprocessableEntity)
			} else {
				reply.AssertStatus(http.StatusOK)
			}
		})
	}
}

func TestStoreOnLaravelDisk(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	s3, writes, ranged := startS3(t, png)

	disks, err := storage.New(config.Filesystems{
		Default: "local",
		Disks: map[string]config.Disk{
			"local": config.LocalDisk{Root: t.TempDir()},
			"s3": config.S3Disk{
				Bucket: "media", Endpoint: s3.URL, PathStyle: true, Region: "us-east-1",
				Credentials: config.AWSCredentials{AccessKeyID: "test-key", SecretAccessKey: "test-secret"},
			},
		},
	}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		disk   *storage.Disk
		data   []byte
		limit  int64
		reject error
	}{
		{"local", disks, png, 1024, nil},
		{"s3", disks.Disk("s3"), png, 1024, nil},
		{"wrong bytes", disks, []byte("<html>not an image</html>"), 1024, resourcefiles.ErrType},
		{"too large", disks, png, 10, resourcefiles.ErrSize},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var key string
			client := webtest.New(t, &web.Kernel{Handler: func(r *web.Request) *web.Response {
				var form struct {
					Photo *web.Upload `json:"photo"`
				}
				if err := r.BindInto(&form); err != nil {
					return web.Fail(err)
				}
				var err error
				key, err = storeTestPhoto(r, tc.disk, form.Photo, tc.limit)
				if tc.reject != nil && errors.Is(err, tc.reject) {
					return web.Text("rejected").WithStatus(http.StatusUnprocessableEntity)
				}
				if err != nil {
					return web.Fail(err)
				}
				return web.Text("stored")
			}})
			reply := client.Upload("/", nil, webtest.File{Field: "photo", Name: "client-controlled.exe", Content: tc.data})
			if tc.reject != nil {
				reply.AssertStatus(http.StatusUnprocessableEntity)
				return
			}
			reply.AssertStatus(http.StatusOK)
			if !strings.HasPrefix(key, "products/") || !strings.HasSuffix(key, ".png") || strings.Contains(key, "client-controlled") {
				t.Fatalf("unexpected object key %q", key)
			}
			ctx := context.Background()
			if tc.name == "local" {
				got, err := disks.Get(ctx, key)
				if err != nil || !bytes.Equal(got, png) {
					t.Fatalf("read local file: %x, %v", got, err)
				}
				return
			}
			assertS3(t, tc.disk, key, png, writes, ranged)
		})
	}
}

func storeTestPhoto(r *web.Request, disk *storage.Disk, photo *web.Upload, limit int64) (string, error) {
	if err := resourcefiles.Validate(photo, &resource.Upload{MaxBytes: limit, MediaTypes: []string{"image/png"}}); err != nil {
		return "", err
	}
	return photo.Store(r, disk, "products")
}

func startS3(t *testing.T, png []byte) (server *httptest.Server, written, read <-chan string) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	writes := make(chan string, 1)
	ranged := make(chan string, 1)
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "signed request required", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(body, png) {
				http.Error(w, "unexpected file", http.StatusBadRequest)
				return
			}
			writes <- r.URL.Path
			w.WriteHeader(http.StatusOK)
		case http.MethodHead:
			w.Header().Set("Content-Length", strconv.Itoa(len(png)))
			w.Header().Set("Content-Type", "image/png")
		case http.MethodGet:
			got := r.Header.Get("Range")
			if got == "" {
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(png)
				return
			}
			if got != fmt.Sprintf("bytes=8-%d", len(png)-1) {
				http.Error(w, "unexpected storage range: "+got, http.StatusBadRequest)
				return
			}
			ranged <- r.URL.Path
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 8-%d/%d", len(png)-1, len(png)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(png[8:])
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(s3.Close)
	return s3, writes, ranged
}

func assertS3(t *testing.T, disk *storage.Disk, key string, png []byte, writes, ranged <-chan string) {
	t.Helper()
	ctx := context.Background()
	select {
	case written := <-writes:
		if written != "/media/"+key {
			t.Fatalf("wrote to %q, got key %q", written, key)
		}
	default:
		t.Fatal("no request reached the S3 endpoint")
	}
	object, err := disk.ReadStream(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer object.Close()
	if _, err := object.Seek(8, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(object)
	if err != nil || !bytes.Equal(got, png[8:]) {
		t.Fatalf("read S3 object range: %x, %v", got, err)
	}
	select {
	case read := <-ranged:
		if read != "/media/"+key {
			t.Fatalf("read from %q, got key %q", read, key)
		}
	default:
		t.Fatal("no range request reached the S3 endpoint")
	}
	signed, err := disk.TemporaryURL(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil || parsed.Path != "/media/"+key || parsed.Query().Get("X-Amz-Signature") == "" {
		t.Fatalf("unexpected signed URL: %v, %v", parsed, err)
	}
}
