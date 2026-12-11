package gouploads //nolint:testpackage // Shares its private validation strategy with the browser fixture.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/assurrussa/gouploads/host"

	"github.com/assurrussa/flint/resource"
)

func TestTransportAcceptsOnlyConfiguredStrategies(t *testing.T) {
	cases := []struct {
		name     string
		allowed  []string
		strategy string
		status   int
	}{
		{name: "default without alternatives", strategy: "original", status: http.StatusNoContent},
		{name: "not enabled", strategy: "thumb", status: http.StatusBadRequest},
		{name: "default with alternatives", allowed: []string{"thumb", "poster"}, strategy: "original", status: http.StatusNoContent},
		{name: "first alternative", allowed: []string{"thumb", "poster"}, strategy: "thumb", status: http.StatusNoContent},
		{name: "second alternative", allowed: []string{"thumb", "poster"}, strategy: "poster", status: http.StatusNoContent},
		{name: "not an exact match", allowed: []string{"thumb", "poster"}, strategy: "poster-other", status: http.StatusBadRequest},
		{name: "empty", allowed: []string{""}, status: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const endpoint = "/uploads/tus"
			bridge, err := New(Config{
				Endpoint: endpoint, ChunkSize: 32, Strategy: "original",
				FileType: host.FileTypeImage, AllowedStrategies: tc.allowed,
				ResolveSlot:  func(context.Context, resource.UploadTarget) (Binding, error) { return Binding{}, nil },
				LookupFile:   func(context.Context, int64) (host.File, error) { return host.File{}, nil },
				MatchStorage: func(host.File) bool { return true },
			})
			if err != nil {
				t.Fatal(err)
			}
			transport := bridge.Transport(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			meta := encodeMetadata(map[string]string{"context": tc.strategy, "file_type": "image", "skip_resize": "true"})
			headers := map[string]string{"Upload-Metadata": meta, "Upload-Length": "1"}
			got := tusRequest(t, transport, 1)(http.MethodPost, endpoint, nil, headers)
			assertStatus(t, got, tc.status)
		})
	}
}

func TestRealGoUploadsTUSResumesAndAttachesOnlyReadyFile(t *testing.T) {
	// Real GoUploads transport and durable local protocol store. The worker
	// handoff is controlled so the test can inspect the pre-finalization window.
	local := host.StorageConfig{Local: host.StorageLocalConfig{Root: t.TempDir()}}
	store, err := host.NewTusStore(local, nil)
	if err != nil {
		t.Fatal(err)
	}
	const actor = int64(42)
	const object = int64(7)
	target := resource.UploadTarget{Resource: "products", RecordID: "7", Field: "photo"}
	worker := &pendingUploader{}
	bridge, err := New(Config{
		Endpoint: "/uploads/tus", ChunkSize: 32, Strategy: "flint", FileType: host.FileTypeImage,
		ResolveSlot: func(_ context.Context, got resource.UploadTarget) (Binding, error) {
			return Binding{ObjectType: host.ObjectType("products_" + got.Field), ObjectID: object, UserID: actor}, nil
		},
		LookupFile:   func(_ context.Context, _ int64) (host.File, error) { return worker.file, nil },
		MatchStorage: func(host.File) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	bridge.legacyPrefix = func(ctx context.Context, id string, offset int64) (string, error) {
		return legacyUploadPrefix(ctx, store, local.Local.Root, id, offset)
	}

	uploads := host.NewUploadHandlerWithPolicy(worker, nil, store, host.NewSlogLogger(nil), func(
		ctx context.Context, _ map[string]string,
	) (host.UploadContext, error) {
		if requestActor, ok := ctx.Value(actorKey{}).(int64); ok && requestActor > 0 {
			return host.UploadContext{UserID: requestActor, UserUUID: worker.uuid}, nil
		}
		return host.UploadContext{}, errors.New("sign in required")
	}, func(path string) string { return path }, host.UploadHandlerPolicy{
		Authorize: func(_ context.Context, user host.UploadContext, _ string, file host.File) error {
			if user.UserID != actor || file.ObjectType != "products_photo" || file.ObjectID.Int64() != object {
				return errors.New("denied")
			}
			return nil
		},
		ResolveActor: func(_ context.Context, user host.UploadContext) (int64, int64, error) {
			return 0, user.UserID, nil
		},
	})
	worker.uuid = host.NewUserID()
	uploads.RegisterStrategy("flint", imageStrategy{})
	transport, err := host.NewStandardUploadHandler(uploads, "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	server := bridge.Transport(transport)
	conf, err := bridge.Prepare(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}

	png, err := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg==",
	)
	if err != nil {
		t.Fatal(err)
	}
	metadata := maps.Clone(conf.Metadata)
	metadata["filename"] = "file.png"
	send := tusRequest(t, server, actor)
	headers := map[string]string{"Upload-Length": strconv.Itoa(len(png))}
	metadata["replace_file_id"] = "55"
	headers["Upload-Metadata"] = encodeMetadata(metadata)
	assertStatus(t, send(http.MethodPost, conf.Endpoint, nil, headers), http.StatusBadRequest)
	delete(metadata, "replace_file_id")
	headers["Upload-Metadata"] = encodeMetadata(metadata)
	headers["Upload-Defer-Length"] = "1"
	assertStatus(t, send(http.MethodPost, conf.Endpoint, nil, headers), http.StatusBadRequest)
	delete(headers, "Upload-Defer-Length")

	start := send(http.MethodPost, conf.Endpoint, nil, headers)
	assertStatus(t, start, http.StatusCreated)
	location := start.Header().Get("Location")

	const firstChunk = 32
	patchHeaders := map[string]string{"Content-Type": "application/offset+octet-stream", "Upload-Offset": "0"}
	first := send(http.MethodPatch, location, png[:firstChunk], patchHeaders)
	assertStatus(t, first, http.StatusNoContent)
	prefixRequest := map[string]string{legacyPrefixHeader: "1"}
	unauthorized := tusRequest(t, server, 0)(http.MethodHead, location, nil, prefixRequest)
	assertStatus(t, unauthorized, http.StatusUnauthorized)
	if unauthorized.Header().Get(legacyPrefixHeader) != "" {
		t.Fatal("unauthorized request received a stored prefix digest")
	}
	resume := send(http.MethodHead, location, nil, prefixRequest)
	assertStatus(t, resume, http.StatusOK)
	if resume.Header().Get("Upload-Offset") != strconv.Itoa(firstChunk) {
		t.Fatalf("expected saved offset after interrupted upload: %v", resume.Header())
	}
	blockHash := sha256.Sum256(png[:firstChunk])
	if got, want := resume.Header().Get(legacyPrefixHeader), fmt.Sprintf("%x", sha256.Sum256(blockHash[:])); got != want {
		t.Fatalf("legacy prefix digest = %q, want %q", got, want)
	}
	patchHeaders["Upload-Offset"] = resume.Header().Get("Upload-Offset")
	assertStatus(t, send(http.MethodPatch, location, png[firstChunk:], patchHeaders), http.StatusRequestEntityTooLarge)
	unknownLength := httptest.NewRequestWithContext(context.WithValue(t.Context(), actorKey{}, actor), http.MethodPatch,
		location, bytes.NewReader(png[firstChunk:]))
	unknownLength.ContentLength = -1
	unknownLength.Header.Set("Tus-Resumable", "1.0.0")
	for key, value := range patchHeaders {
		unknownLength.Header.Set(key, value)
	}
	unbounded := httptest.NewRecorder()
	server.ServeHTTP(unbounded, unknownLength)
	if unbounded.Code < 400 {
		t.Fatalf("oversized chunk without Content-Length was accepted: %d", unbounded.Code)
	}
	for offset := firstChunk; offset < len(png); offset += firstChunk {
		patchHeaders["Upload-Offset"] = strconv.Itoa(offset)
		chunk := png[offset:min(offset+firstChunk, len(png))]
		if len(chunk) < firstChunk {
			pastEnd := append(bytes.Clone(chunk), 0)
			assertStatus(t, send(http.MethodPatch, location, pastEnd, patchHeaders), http.StatusRequestEntityTooLarge)
		}
		assertStatus(t, send(http.MethodPatch, location, chunk, patchHeaders), http.StatusNoContent)
	}
	done := send(http.MethodPost, location+"/complete", nil, nil)
	assertStatus(t, done, http.StatusAccepted)
	var handoff struct {
		File struct {
			ID string `json:"id"`
		} `json:"file"`
	}
	if err := json.Unmarshal(done.Body.Bytes(), &handoff); err != nil || handoff.File.ID == "" {
		t.Fatalf("invalid JSON handoff: %s", done.Body)
	}
	if !bytes.Equal(worker.bytes, png) || worker.req.DeletedID != 0 {
		t.Fatal("resumed upload altered bytes or attempted replacement")
	}
	if _, err := bridge.Resolve(t.Context(), target, handoff.File.ID); !errors.Is(err, resource.ErrUploadPending) {
		t.Fatalf("queued receipt must not attach: %v", err)
	}
	worker.file.Data.Uploader.Status = host.FileUploadTaskStatusCompleted
	worker.file.Data.Presets = map[host.PresetName]host.FilePreset{
		"main": {RelativePath: "product-photos/object.png", Size: int64(len(png))},
	}
	otherField := target
	otherField.Field = "other"
	if _, err := bridge.Resolve(t.Context(), otherField, handoff.File.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("cross-field attachment: %v", err)
	}
	result, err := bridge.Resolve(t.Context(), target, handoff.File.ID)
	if err != nil || result.Key != "product-photos/object.png" || result.MediaType != "image/png" {
		t.Fatalf("unexpected ready file: %+v (%v)", result, err)
	}
}

type actorKey struct{}

func tusRequest(
	t *testing.T, server http.Handler, actor int64,
) func(string, string, []byte, map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return func(method, path string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.WithValue(t.Context(), actorKey{}, actor), method, path, bytes.NewReader(body))
		req.Header.Set("Tus-Resumable", "1.0.0")
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		return w
	}
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status %d, want %d: %s", response.Code, status, response.Body.String())
	}
}

func encodeMetadata(meta map[string]string) string {
	values := make([]string, 0, len(meta))
	for _, key := range slices.Sorted(maps.Keys(meta)) {
		values = append(values, fmt.Sprintf("%s %s", key, base64.StdEncoding.EncodeToString([]byte(meta[key]))))
	}
	return strings.Join(values, ",")
}

type imageStrategy struct{ limit int64 }

func (imageStrategy) CanUpload(context.Context, host.UploadContext) error { return nil }
func (s imageStrategy) GetConfig(context.Context, host.UploadContext) *host.FileUploadConfig {
	limit := s.limit
	if limit == 0 {
		limit = 1024
	}
	return &host.FileUploadConfig{
		AllowedExtensions: []string{".png"}, AllowedMimeTypes: map[string][]string{".png": {"image/png"}}, MaxFileSize: limit,
	}
}

func (imageStrategy) GetAfterJobs(context.Context, host.UploadContext) ([]host.FileEventAfterJob, error) {
	return nil, nil
}

type pendingUploader struct {
	host.TaskUploader
	mu    sync.Mutex
	file  host.File
	req   host.ReaderRequest
	bytes []byte
	uuid  host.UserID
}

func (u *pendingUploader) UploadReader(
	_ context.Context, req host.ReaderRequest, input host.ReaderUploadInput,
) (host.File, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.req = req
	var err error
	u.bytes, err = io.ReadAll(input.Reader)
	if err != nil {
		return host.File{}, err
	}
	u.file = host.File{
		ID: 9007199254740999, UserID: &req.UserID, ObjectID: host.ObjectIDPtr(req.ObjectID.Int64()), ObjectType: req.ObjectType,
		MimeType: "image/png",
		Data:     &host.FileData{},
	}
	u.file.Data.Uploader.Status = host.FileUploadTaskStatusQueued
	return u.file, nil
}
