package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gologger "github.com/assurrussa/gologger"
	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	sendresizefile "github.com/assurrussa/gouploads/domain/files/usecases/command/send_resize_file"
	"github.com/assurrussa/gouploads/host"
	outboxtypes "github.com/assurrussa/outbox/shared/types"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestTUSSelectsMediaProcessing(t *testing.T) {
	verifyTUSSelectsMediaProcessing(t, "", "", "")
}

func TestStalledArtifactLetsNextUploadFinish(t *testing.T) {
	verifyTUSSelectsMediaProcessing(t, "", "", "stalled")
}

func TestBrowserSelectsMediaProcessing(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the local Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { verifyTUSSelectsMediaProcessing(t, client, playwright, "") })
	}
}

func TestBrowserMediaProcessingSocket(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the local Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		for _, mode := range []string{"delivered", "dropped"} {
			t.Run(client+"/"+mode, func(t *testing.T) { verifyTUSSelectsMediaProcessing(t, client, playwright, mode) })
		}
	}
}

func TestBrowserMediaProcessingFailure(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the local Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { verifyTUSSelectsMediaProcessing(t, client, playwright, "failed") })
	}
}

func TestBrowserRealMediaProcessing(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	endpoint := os.Getenv("FLINT_TEST_MEDIA_RESIZER_URL")
	if playwright == "" || endpoint == "" {
		t.Skip("requires Playwright and a disposable local Media Resizer")
	}
	requireLoopbackOrigin(t, endpoint)
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { verifyTUSSelectsMediaProcessing(t, client, playwright, "real") })
	}
}

func verifyTUSSelectsMediaProcessing(t *testing.T, clientName, playwright, liveMode string) {
	t.Helper()
	b64, err := os.ReadFile("testdata/clip.mp4.b64")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b64)))
	if err != nil {
		t.Fatal(err)
	}
	// The protocol fixture returns a distinct valid MP4 (with one free box).
	output := append(bytes.Clone(sample), 0, 0, 0, 8, 'f', 'r', 'e', 'e')
	product := resource.UploadTarget{Resource: "demo-products", Field: "video", RecordID: "1"}
	seller := resource.UploadTarget{Resource: "demo-sellers", Field: "clip", RecordID: "1"}
	root := t.TempDir()
	var app *laravel.App
	real := liveMode == "real"
	stalled := liveMode == "stalled"
	artifactStarted := make(chan struct{}, 1)
	presetName := "output"
	if stalled {
		presetName = "compressed"
	}
	live := liveMode == "delivered" || liveMode == "dropped"
	gate := &uploadFixtureGate{token: crypt.GenerateKey(crypt.AES256CBC), released: make(chan struct{})}
	starter := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if playwright != "" && gate.handle(w, r) {
			return
		}
		app.ServeHTTP(w, r)
	}))
	t.Cleanup(starter.Close)
	origin := "http://" + starter.Listener.Addr().String()
	signedOrigin := origin
	if os.Getenv("FLINT_TEST_STARTER_VIDEO_FILESYSTEM_DISK") == "s3" {
		signedOrigin = os.Getenv("FLINT_TEST_STARTER_VIDEO_AWS_ENDPOINT")
		requireLoopbackOrigin(t, signedOrigin)
	}
	env := videoBrowserEnv(root, origin, clientName)
	if live {
		linkUploadLiveAssets(t, root)
		env = env.With(map[string]string{"REVERB_APP_SECRET": crypt.GenerateKey(crypt.AES256CBC)})
	}
	seedVideoBrowser(t, env, "products")
	var requested atomic.Int64
	var release, fail atomic.Bool
	var identity atomic.Pointer[string]
	remoteID := outboxtypes.NewJobID()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/jobs":
			var body struct {
				IdempotencyKey string               `json:"idempotency_key"`
				Source         struct{ URL string } `json:"source"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.IdempotencyKey == "" ||
				!strings.HasPrefix(body.Source.URL, signedOrigin+"/") {
				t.Error("resizer admission did not use a committed private Laravel source")
				w.WriteHeader(400)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, body.Source.URL, nil)
			if err != nil {
				t.Error("failed to read the signed source")
				w.WriteHeader(400)
				return
			}
			res, err := starter.Client().Do(req)
			if err != nil {
				t.Error("could not read original before processing")
				w.WriteHeader(400)
				return
			}
			defer func() { _ = res.Body.Close() }()
			content, err := io.ReadAll(io.LimitReader(res.Body, int64(len(sample))+1))
			if err != nil || res.StatusCode != 200 || !bytes.Equal(sample, content) {
				t.Error("private source bytes did not match the finalized upload")
				w.WriteHeader(400)
				return
			}
			identity.Store(&body.IdempotencyKey)
			requested.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(clientresizer.JobResponse{JobID: remoteID, IdempotencyKey: body.IdempotencyKey, Status: "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/jobs/"+remoteID.String():
			status := "running"
			select {
			case <-gate.released:
				status = "done"
				if liveMode == "failed" {
					status = "failed"
				}
			default:
				if release.Load() {
					status = "done"
				}
			}
			if fail.Load() {
				status = "failed"
			}
			_ = json.NewEncoder(w).Encode(clientresizer.JobResponse{
				JobID: remoteID, IdempotencyKey: *identity.Load(), Status: status,
				Artifacts: []clientresizer.JobArtifact{{Preset: presetName, URL: "http://" + r.Host + "/artifact", Size: int64(len(output))}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/artifact":
			w.Header().Set("Content-Type", "video/mp4")
			if stalled {
				w.Header().Set("Content-Length", strconv.Itoa(len(output)))
				_, _ = w.Write(output[:16])
				_ = http.NewResponseController(w).Flush()
				select {
				case artifactStarted <- struct{}{}:
				default:
				}
				<-r.Context().Done()
				return
			}
			_, _ = w.Write(output)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(remote.Close)
	client, err := clientresizer.New(clientresizer.NewOptions(remote.Client(), remote.URL+"/jobs", remote.URL+"/jobs", gologger.Discard()))
	if err != nil {
		t.Fatal(err)
	}
	processing := &videoProcessing{
		namespace: "flint-transport-fixture", slots: map[host.ObjectType]struct{}{slotType(product): {}},
		profile: sendresizefile.Preset{Name: presetName, Format: "mp4", Width: 32, Height: 24},
		client:  client, maximumBytes: 1 << 20, window: time.Minute,
	}
	if stalled {
		configured, err := configuredVideoProcessing(config.NewEnv(map[string]string{
			"FLINT_VIDEO_PROCESSING": "true", "FLINT_VIDEO_RESIZER_URL": remote.URL + "/jobs",
			"FLINT_VIDEO_RESIZER_TOKEN": "fixture", "FLINT_VIDEO_PROCESSING_NAMESPACE": "flint-transport-fixture",
			"FLINT_VIDEO_PROCESSING_FIELDS": "demo-products.video",
		}))
		if err != nil {
			t.Fatal(err)
		}
		processing = configured
	}
	version, err := processing.strategy()
	if err != nil {
		t.Fatal(err)
	}
	var video *videoRuntime
	if real {
		env = env.With(map[string]string{
			"FLINT_VIDEO_PROCESSING": "true", "FLINT_VIDEO_PROCESSING_FIELDS": "demo-products.video",
			"FLINT_VIDEO_PROCESSING_NAMESPACE": "flint-real-browser-fixture",
			"FLINT_VIDEO_RESIZER_URL":          os.Getenv("FLINT_TEST_MEDIA_RESIZER_URL") + "/jobs",
			"FLINT_VIDEO_RESIZER_TOKEN":        os.Getenv("FLINT_TEST_MEDIA_RESIZER_TOKEN"),
			"FLINT_VIDEO_PROCESSING_WIDTH":     "32", "FLINT_VIDEO_PROCESSING_HEIGHT": "24",
		})
		video, err = optionalVideo(env)
	} else {
		video, err = newVideoWithProcessing(env, processing)
	}
	if err != nil {
		t.Fatal(err)
	}
	if live {
		video.live = new(uploadRealtime)
		t.Cleanup(func() { _ = video.live.close() })
	}
	opts := video.starterOptions(env)
	video.panel = videoPanel(t, opts)
	app, err = laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx, stop := context.WithCancel(app.Context(t.Context()))
	defer stop()
	if err := video.panel.StartAccess(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(video.panel.StopAccess)
	worker, closeRuntime, err := video.start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	starter.Start()
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	defer func() {
		stop()
		<-done
		_ = closeRuntime()
	}()
	if playwright != "" {
		runVideoBrowserScript(t, "testdata/video-processing.mjs", clientName, playwright, origin, "products", root,
			"FLINT_TEST_UPLOAD_RELEASE_TOKEN="+gate.token, "FLINT_TEST_PROCESSING_SOCKET="+liveMode)
		if real {
			return
		}
		deadline := time.Now().Add(5 * time.Second)
		for requested.Load() == 0 && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
		if requested.Load() != 1 {
			t.Fatalf("the browser must send one opted-in job, got %d", requested.Load())
		}
		return
	}
	ctx = flint.WithPrincipal(ctx, flint.Principal{Namespace: "flint-admin", Subject: "1"})
	do := func(method, path string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
		r.Header.Set("Tus-Resumable", "1.0.0")
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		video.handler.ServeHTTP(w, r)
		return w
	}
	create := func(target resource.UploadTarget, strategy string) *httptest.ResponseRecorder {
		t.Helper()
		witness, err := video.Prepare(ctx, target)
		if err != nil {
			t.Fatal(err)
		}
		witness.Metadata["filename"] = "fixture.mp4"
		witness.Metadata["filetype"] = videoMIME
		witness.Metadata["context"] = strategy
		var metadata []string
		for k, v := range witness.Metadata {
			metadata = append(metadata, k+" "+base64.StdEncoding.EncodeToString([]byte(v)))
		}
		return do(http.MethodPost, video.endpoint, nil, map[string]string{
			"Upload-Length": strconv.Itoa(len(sample)), "Upload-Metadata": strings.Join(metadata, ","),
		})
	}
	if w := create(product, "unknown-strategy"); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown strategy: %d %s", w.Code, w.Body)
	}
	if w := create(seller, version); w.Code != http.StatusForbidden {
		t.Fatalf("unconfigured field: %d %s", w.Code, w.Body)
	}
	upload := func(strategy string) string {
		t.Helper()
		w := create(product, strategy)
		if w.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
		location := w.Header().Get("Location")
		w = do(http.MethodPatch, location, sample, map[string]string{"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream"})
		if w.Code != http.StatusNoContent {
			t.Fatalf("patch: %d %s", w.Code, w.Body)
		}
		var receipt string
		for range 2 {
			w = do(http.MethodPost, location+"/complete", nil, nil)
			var body struct{ File struct{ ID string } }
			if w.Code != http.StatusAccepted || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.File.ID == "" ||
				receipt != "" && receipt != body.File.ID {
				t.Fatalf("complete/replay: %d %s", w.Code, w.Body)
			}
			receipt = body.File.ID
		}
		return receipt
	}
	originalOnly := upload(videoStrategy)
	resizing := upload(version)
	await := func(fn func() bool) {
		t.Helper()
		timeout := 10 * time.Second
		if stalled {
			timeout += 10 * time.Second
		}
		deadline := time.Now().Add(timeout)
		for !fn() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for upload worker")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	await(func() bool {
		a, e := video.Resolve(ctx, product, originalOnly)
		b, f := video.Resolve(ctx, product, resizing)
		return e == nil && f == nil && a.Size == int64(len(sample)) && b.Size == a.Size && requested.Load() == 1
	})
	state := func(receipt string) resource.ProcessingResult {
		t.Helper()
		original, err := video.Resolve(ctx, product, receipt)
		if err != nil {
			t.Fatal(err)
		}
		state, err := video.Processing(ctx, product, original.Key)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	if got := state(originalOnly); got.State != "" || got.Key != "" {
		t.Fatalf("the original-only path should not report an optional processing job: %+v", got)
	}
	if got := state(resizing); got.State != "pending" || got.Key != "" {
		t.Fatalf("expected a pending job without a copy URL: %+v", got)
	}
	release.Store(true)
	if stalled {
		select {
		case <-artifactStarted:
		case <-time.After(5 * time.Second):
			t.Fatal("worker never opened the stalled derivative")
		}
		next := upload(videoStrategy)
		await(func() bool {
			original, err := video.Resolve(ctx, product, next)
			return err == nil && original.Size == int64(len(sample))
		})
		if got := state(resizing); got.State == "ready" || got.Key != "" {
			t.Fatalf("partial copy was exposed: %+v", got)
		}
		return
	}
	lookup := func(receipt string) *host.File {
		t.Helper()
		id, _ := strconv.ParseInt(receipt, 10, 64)
		record, err := video.files.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return &record
	}
	await(func() bool {
		for name, preset := range lookup(resizing).GetData().Presets {
			if name != "main" && readyResizeArtifact(preset) {
				return true
			}
		}
		return false
	})
	if requested.Load() != 1 || len(lookup(originalOnly).GetData().Presets) != 1 {
		t.Fatal("original-only or replay triggered unintended processing")
	}
	if got := state(resizing); got.State != "ready" || got.Key == "" {
		t.Fatalf("ready copy missing from status: %+v", got)
	}
	fail.Store(true)
	failed := upload(version)
	await(func() bool {
		original, err := video.Resolve(ctx, product, failed)
		return err == nil && original.Size == int64(len(sample)) && state(failed).State == "failed"
	})
	if got := state(failed); got.Key != "" || len(lookup(failed).GetData().Presets) != 1 {
		t.Fatal("a remote failure exposed a copy or changed the original")
	}
}
