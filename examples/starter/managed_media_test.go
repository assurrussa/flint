package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laraveloutbox "github.com/assurrussa/laravel-go-uploads/drivers/outbox"
	"github.com/assurrussa/outbox/outbox"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

type managedTestRequest struct {
	ID       string `json:"idempotency_key"`    //nolint:tagliatelle // Media Resizer wire field.
	Callback string `json:"notify_webhook_url"` //nolint:tagliatelle // Media Resizer wire field.
	Kind     string `json:"type"`
	Source   struct {
		URL string `json:"url"`
	} `json:"source"`
	Presets []struct {
		Name   string `json:"name"`
		Format string `json:"format"`
		Fit    string `json:"fit"`
	} `json:"presets"`
}

type managedTestJob struct {
	id     string
	input  managedTestRequest
	status string
}

type managedTestProcessor struct {
	t           *testing.T
	mu          sync.Mutex
	token       string
	jobs        map[string]managedTestJob
	submitted   chan managedTestJob
	artifacts   map[string][]byte
	displayOpen chan struct{}
	previewDone chan struct{}
	openOnce    sync.Once
	waitFor     string
}

func newManagedTestProcessor(t *testing.T) *managedTestProcessor {
	t.Helper()
	p := &managedTestProcessor{
		t: t, token: outbox.NewJobID().String(), jobs: make(map[string]managedTestJob),
		submitted: make(chan managedTestJob, 8), displayOpen: make(chan struct{}), previewDone: make(chan struct{}),
		artifacts: map[string][]byte{"preview": managedPNG(t, 3, 31), "display": managedPNG(t, 6, 61)},
	}
	t.Cleanup(p.releaseDisplay)
	return p
}

func (p *managedTestProcessor) releaseDisplay() {
	p.openOnce.Do(func() { close(p.displayOpen) })
}

func (p *managedTestProcessor) handler(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/jobs":
		if r.Header.Get("Authorization") != "Bearer "+p.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p.admit(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/jobs/"):
		if r.Header.Get("Authorization") != "Bearer "+p.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p.status(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/files/"):
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-API-Token") != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		p.artifact(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *managedTestProcessor) admit(w http.ResponseWriter, r *http.Request) {
	var input managedTestRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if id, err := outbox.ParseJobID(input.ID); err != nil || id.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	job, exists := p.jobs[input.ID]
	if !exists {
		job = managedTestJob{id: outbox.NewJobID().String(), input: input, status: "queued"}
		p.jobs[input.ID] = job
	}
	p.mu.Unlock()
	if !exists {
		p.submitted <- job
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	if err := json.NewEncoder(w).Encode(map[string]string{"job_id": job.id, "status": "queued"}); err != nil {
		p.t.Error(err)
	}
}

func (p *managedTestProcessor) status(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	var found managedTestJob
	for _, job := range p.jobs {
		if job.id == strings.TrimPrefix(r.URL.Path, "/jobs/") {
			found = job
			break
		}
	}
	p.mu.Unlock()
	if found.id == "" {
		http.NotFound(w, r)
		return
	}
	result := map[string]any{"job_id": found.id, "idempotency_key": found.input.ID, "status": found.status}
	if found.status == "done" {
		results := make([]map[string]any, 0, len(found.input.Presets))
		for _, preset := range found.input.Presets {
			results = append(results, map[string]any{
				"preset": preset.Name, "url": "http://" + r.Host + "/files/" + found.id + "/" + preset.Name,
				"size": len(p.artifacts[preset.Name]),
			})
		}
		result["artifacts"] = results
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		p.t.Error(err)
	}
}

func (p *managedTestProcessor) artifact(w http.ResponseWriter, r *http.Request) {
	job, preset, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/files/"), "/")
	if !ok || p.artifacts[preset] == nil {
		http.NotFound(w, r)
		return
	}
	p.mu.Lock()
	gated := job == p.waitFor && preset == "display"
	p.mu.Unlock()
	if gated {
		select {
		case p.previewDone <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		select {
		case <-p.displayOpen:
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(p.artifacts[preset])
}

func (p *managedTestProcessor) nextJob(t *testing.T, origin string) managedTestJob {
	t.Helper()
	select {
	case job := <-p.submitted:
		input := job.input
		paths := map[string]string{
			input.Source.URL: "/_flint/media-processing/source/",
			input.Callback:   "/_flint/media-processing/webhook/",
		}
		for address, prefix := range paths {
			u, err := url.Parse(address)
			if err != nil || u.Scheme+"://"+u.Host != origin || !strings.HasPrefix(u.Path, prefix) || u.Query().Get("proof") == "" {
				t.Fatalf("unexpected processor URL for %s: %v", prefix, err)
			}
		}
		if input.Kind != "image" || len(input.Presets) != 2 || input.Presets[0].Name != "preview" ||
			input.Presets[1].Name != "display" || input.Presets[0].Format != "png" || input.Presets[0].Fit != "inside" {
			t.Fatalf("unexpected image profile: %+v", input.Presets)
		}
		return job
	case <-time.After(12 * time.Second):
		t.Fatal("worker did not admit the saved image")
		return managedTestJob{}
	}
}

func (p *managedTestProcessor) finish(ctx context.Context, t *testing.T, job managedTestJob, status string, gateDisplay bool) {
	t.Helper()
	p.mu.Lock()
	job.status = status
	p.jobs[job.input.ID] = job
	if gateDisplay {
		p.waitFor = job.id
	}
	p.mu.Unlock()
	b := managedTestBrowser{http: &http.Client{Timeout: 5 * time.Second}}
	b.request(ctx, t, http.MethodPost, job.input.Callback, strings.NewReader("{}"), "application/json", "", http.StatusNoContent)
}

type managedTestBrowser struct {
	http   *http.Client
	origin string
}

func (b managedTestBrowser) request(
	ctx context.Context, t *testing.T, method, path string, body io.Reader, mime, csrf string, want int,
) []byte {
	t.Helper()
	if strings.HasPrefix(path, "/") {
		path = b.origin + path
	}
	r, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if mime != "" {
		r.Header.Set("Content-Type", mime)
	}
	if csrf != "" {
		r.Header.Set("Accept", "application/json")
		r.Header.Set("X-CSRF-TOKEN", csrf)
	}
	response, err := b.http.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != want {
		t.Fatalf("%s %s returned %d, want %d", method, r.URL.Path, response.StatusCode, want)
	}
	return data
}

func (b managedTestBrowser) csrf(ctx context.Context, t *testing.T, path string) string {
	t.Helper()
	page := b.request(ctx, t, http.MethodGet, path, nil, "", "", http.StatusOK)
	match := regexp.MustCompile(`name="csrf-token" content="([^"]+)"`).FindSubmatch(page)
	if len(match) != 2 {
		t.Fatalf("page %s did not expose a CSRF token", path)
	}
	return string(match[1])
}

func (b managedTestBrowser) upload(
	ctx context.Context, t *testing.T, path, csrf, mutation, field string, image []byte,
) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("mutation", mutation); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("files["+field+"]", "fixture.png")
	if err == nil {
		_, err = file.Write(image)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	b.request(ctx, t, http.MethodPost, path, &body, writer.FormDataContentType(), csrf, http.StatusOK)
}

func managedPNG(t *testing.T, side int, red uint8) []byte {
	t.Helper()
	frame := image.NewRGBA(image.Rect(0, 0, side, side))
	frame.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, frame); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func startManagedMedia(t *testing.T, processorURL, token string) (*laravel.App, managedTestBrowser) {
	t.Helper()
	return startManagedMediaForClient(t, processorURL, token, "")
}

func startManagedMediaForClient(t *testing.T, processorURL, token, client string) (*laravel.App, managedTestBrowser) {
	t.Helper()
	return startManagedUploads(t, processorURL, token, client, true)
}

func startManagedUploads(t *testing.T, processorURL, token, client string, video bool) (*laravel.App, managedTestBrowser) {
	t.Helper()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	env := videoBrowserEnv(t.TempDir(), origin, client).With(map[string]string{
		"FLINT_MEDIA_RESIZER_URL": processorURL, "FLINT_MEDIA_RESIZER_TOKEN": token,
		"FLINT_STARTER_VIDEO": strconv.FormatBool(video),
	})
	seedVideoBrowser(t, env, "all")
	runtime, err := optionalVideo(env)
	if err != nil || runtime == nil {
		t.Fatalf("starter did not enable managed media: %v", err)
	}
	app, err = laravel.New(runtime.starterOptions(env))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, runtime.panel)
	return app, signInManagedBrowser(t, ctx, server, origin)
}

func startManagedPanelRuntime(ctx context.Context, t *testing.T, panel *flint.Panel) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- panel.RunServerRuntime(ctx, func(ctx context.Context) error {
			close(ready)
			<-ctx.Done()
			return nil
		})
	}()
	select {
	case <-ready:
		t.Cleanup(func() { cancel(); waitVideoRuntime(t, done) })
		// The server callback can run before the first access snapshot is loaded.
		deadline, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		if err := panel.Access().WaitReady(deadline); err != nil {
			t.Fatalf("no access snapshot at startup: %v", err)
		}
	case err := <-done:
		cancel()
		t.Fatalf("runtime did not start: %v", err)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("runtime did not become ready")
	}
}

func signInManagedBrowser(t *testing.T, ctx context.Context, server *httptest.Server, origin string) managedTestBrowser {
	t.Helper()
	server.Start()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar = jar
	client.Timeout = 5 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	browser := managedTestBrowser{client, origin}
	login := url.Values{
		"email": {"video-owner@example.test"}, "password": {browserPassword},
		"_token": {browser.csrf(ctx, t, "/admin/login")},
	}
	browser.request(ctx, t, http.MethodPost, "/admin/login", strings.NewReader(login.Encode()),
		"application/x-www-form-urlencoded", "", http.StatusSeeOther)
	return browser
}

func waitManagedMedia(t *testing.T, reason string, done func() bool) {
	t.Helper()
	ticker := time.NewTicker(30 * time.Millisecond)
	timer := time.NewTimer(12 * time.Second)
	defer ticker.Stop()
	defer timer.Stop()
	for !done() {
		select {
		case <-ticker.C:
		case <-timer.C:
			t.Fatal(reason)
		}
	}
}

func TestStarterManagedImagesWithTokenOnly(t *testing.T) {
	t.Parallel()
	processor := newManagedTestProcessor(t)
	defer processor.releaseDisplay()
	engine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(engine.Close)
	app, browser := startManagedMedia(t, engine.URL+"/jobs", processor.token)
	ctx := app.Context(t.Context())

	checkManagedProductPhoto(t, ctx, browser, processor)
	checkManagedEditorPhoto(t, ctx, browser, processor)
	checkManagedFailedPhoto(t, ctx, browser, processor)
}

func TestStarterManagedImagesWithoutTUS(t *testing.T) {
	t.Parallel()
	processor := newManagedTestProcessor(t)
	defer processor.releaseDisplay()
	engine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(engine.Close)
	app, browser := startManagedUploads(t, engine.URL+"/jobs", processor.token, "", false)
	ctx := app.Context(t.Context())
	browser.request(ctx, t, http.MethodOptions, "/admin/media/tus", nil, "", "", http.StatusNotFound)
	if _, err := os.Stat(filepath.Join(config.From(ctx).App.BasePath, "storage", "app", "video-spool")); !os.IsNotExist(err) {
		t.Fatalf("photo worker must leave the TUS spool untouched: %v", err)
	}
	if exists, err := schema.HasTable(ctx, videoFiles); err != nil || exists {
		t.Fatalf("photo worker installed TUS file persistence: %t, %v", exists, err)
	}
	// A previous deployment may have accepted the last chunk of a video.
	// A photo-only worker must leave its finalization ticket for TUS.
	producer, err := laraveloutbox.NewProducer(db.From(ctx).Writer(), videoJobs)
	if err != nil {
		t.Fatal(err)
	}
	const finish = "flint.gouploads.finish"
	if err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := producer.Put(ctx, finish, "{}", time.Now().UTC())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	checkManagedProductPhoto(t, ctx, browser, processor)
	checkManagedEditorPhoto(t, ctx, browser, processor)
	if pending, err := db.Table(videoJobs).WhereEq("name", finish).Exists(ctx); err != nil || !pending {
		t.Fatalf("photo worker consumed a video finalization ticket: %v", err)
	}
}

const managedProductsPath = "/admin/demo-products"

func submitManagedProduct(
	t *testing.T, ctx context.Context, browser managedTestBrowser, title string, source []byte,
) models.DemoProduct {
	t.Helper()
	seller, err := model.Query[models.DemoSeller]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	browser.upload(ctx, t, managedProductsPath, browser.csrf(ctx, t, managedProductsPath+"/create"),
		fmt.Sprintf(`{"values":{"name":%q,"seller":%q}}`, title, strconv.FormatInt(seller.ID, 10)), "photo", source)
	product, err := model.Query[models.DemoProduct]().WhereEq("name", title).First(ctx)
	if err != nil || product.PhotoKey == "" || product.Revision != 1 {
		t.Fatalf("product original was not saved: %+v, %v", product, err)
	}
	return product
}

func checkManagedProductPhoto(t *testing.T, ctx context.Context, browser managedTestBrowser, processor *managedTestProcessor) {
	t.Helper()
	source := managedPNG(t, 12, 120)
	product := submitManagedProduct(t, ctx, browser, "Managed product", source)
	link := fmt.Sprintf("%s/%d/files/photo", managedProductsPath, product.ID)
	job := processor.nextJob(t, browser.origin)
	processor.finish(ctx, t, job, "done", true)
	select {
	case <-processor.previewDone:
	case <-time.After(10 * time.Second):
		t.Fatal("processor did not try to store both outputs")
	}
	assertManagedProductFile(t, ctx, product, browser, link, source)
	processor.releaseDisplay()
	disk := storage.From(ctx)
	waitManagedMedia(t, "primary variant never replaced the source or post-commit cleanup did not run", func() bool {
		current, err := model.Find[models.DemoProduct](ctx, product.ID)
		if err != nil || current.PhotoKey == "" || current.PhotoKey == product.PhotoKey || current.Revision != product.Revision+1 {
			return false
		}
		exists, err := disk.Exists(ctx, product.PhotoKey)
		return err == nil && !exists
	})
	managedImageBytes(ctx, t, browser, link, processor.artifacts["display"])
	current, err := model.Find[models.DemoProduct](ctx, product.ID)
	if err != nil {
		t.Fatal(err)
	}
	target := resource.UploadTarget{Resource: "demo-products", RecordID: strconv.FormatInt(product.ID, 10), Field: "photo"}
	preview, err := mediaresizer.SavedRenditions(ctx, target, current.PhotoKey, "preview")
	if err != nil || preview.State != resource.ProcessingReady || preview.Key == current.PhotoKey {
		t.Fatalf("saved preview without the active worker = %+v, %v", preview, err)
	}
}

func checkManagedEditorPhoto(t *testing.T, ctx context.Context, browser managedTestBrowser, processor *managedTestProcessor) {
	t.Helper()
	post, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	source := managedPNG(t, 10, 100)
	parent := fmt.Sprintf("/admin/demo-messages/%d", post.ID)
	browser.upload(ctx, t, "/admin/demo-message-attachments", browser.csrf(ctx, t, parent+"/edit"),
		fmt.Sprintf(`{"values":{"label":"Managed inline photo","post":%q}}`, strconv.FormatInt(post.ID, 10)), "file", source)
	row, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Managed inline photo").First(ctx)
	if err != nil || row.FileKey == "" || row.PostID != post.ID {
		t.Fatalf("attachment original was not saved: %+v, %v", row, err)
	}
	job := processor.nextJob(t, browser.origin)
	public := managedTestBrowser{http: &http.Client{Timeout: 5 * time.Second}}
	unscoped := strings.SplitN(job.input.Source.URL, "?", 2)[0]
	public.request(ctx, t, http.MethodGet, unscoped, nil, "", "", http.StatusNotFound)
	managedImageBytes(ctx, t, public, job.input.Source.URL, source)
	mediaID := fmt.Sprintf("attachment-%d", row.ID)
	primaryURL := parent + "/richtext-images/body/" + mediaID
	managedImageBytes(ctx, t, browser, primaryURL, source)
	document := fmt.Sprintf(`{"type":"doc","content":[{"type":"flintImage","attrs":{"id":%q}}]}`, mediaID)
	mutation := fmt.Sprintf(`{"revision":%q,"values":{"body":%q}}`, strconv.FormatInt(post.Revision, 10), document)
	browser.request(ctx, t, http.MethodPatch, parent, strings.NewReader(mutation), "application/json",
		browser.csrf(ctx, t, parent+"/edit"), http.StatusOK)
	savedPost, err := model.Find[models.DemoMessage](ctx, post.ID)
	if err != nil || !strings.Contains(savedPost.Body, mediaID) {
		t.Fatalf("editor did not save a stable attachment reference: %v", err)
	}
	processor.finish(ctx, t, job, "done", false)
	disk := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk)
	waitManagedMedia(t, "attachment original was not replaced and cleaned up", func() bool {
		current, err := model.Find[models.DemoMessageAttachment](ctx, row.ID)
		if err != nil || current.FileKey == "" || current.FileKey == row.FileKey {
			return false
		}
		exists, err := disk.Exists(ctx, row.FileKey)
		return err == nil && !exists
	})
	managedImageBytes(ctx, t, browser, primaryURL, processor.artifacts["display"])
	thumbnail := fmt.Sprintf("/admin/demo-message-attachments/%d/files/file?variant=preview", row.ID)
	managedImageBytes(ctx, t, browser, thumbnail, processor.artifacts["preview"])
	fullSize := fmt.Sprintf("/admin/demo-message-attachments/%d/files/file?variant=primary", row.ID)
	managedImageBytes(ctx, t, browser, fullSize, processor.artifacts["display"])
	public.request(ctx, t, http.MethodGet, job.input.Source.URL, nil, "", "", http.StatusNotFound)
	other := models.DemoMessage{Subject: "Unrelated managed image scope", Body: savedPost.Body, Revision: 1}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	browser.request(ctx, t, http.MethodGet, fmt.Sprintf("/admin/demo-messages/%d/richtext-images/body/%s", other.ID, mediaID),
		nil, "", "", http.StatusNotFound)
	reopened, err := model.Find[models.DemoMessage](ctx, post.ID)
	if err != nil || reopened.Body != savedPost.Body || reopened.Revision != savedPost.Revision {
		t.Fatal("processing an attachment changed the saved message body")
	}
}

func checkManagedFailedPhoto(t *testing.T, ctx context.Context, browser managedTestBrowser, processor *managedTestProcessor) {
	t.Helper()
	source := managedPNG(t, 8, 81)
	product := submitManagedProduct(t, ctx, browser, "Failed managed product", source)
	job := processor.nextJob(t, browser.origin)
	processor.finish(ctx, t, job, "failed", false)
	waitManagedMedia(t, "worker did not reconcile the failed image", func() bool {
		state, err := db.Table("gouploads_media_operations").WhereEq("attempt_id", job.input.ID).Select("state").First[struct {
			State string `db:"state"`
		}](ctx)
		return err == nil && state.State == "failed"
	})
	link := fmt.Sprintf("%s/%d/files/photo", managedProductsPath, product.ID)
	assertManagedProductFile(t, ctx, product, browser, link, source)
	csrf := browser.csrf(ctx, t, fmt.Sprintf("%s/%d/edit", managedProductsPath, product.ID))
	status := browser.request(ctx, t, http.MethodPost, link+"/processing-status", strings.NewReader("{}"),
		"application/json", csrf, http.StatusOK)
	if !bytes.Contains(status, []byte(`"processing":"failed"`)) {
		t.Fatalf("saved processing status did not report the failure: %s", status)
	}
	browser.request(ctx, t, http.MethodPost, link+"/processing-retry", strings.NewReader("{}"),
		"application/json", csrf, http.StatusAccepted)
	status = browser.request(ctx, t, http.MethodPost, link+"/processing-status", strings.NewReader("{}"),
		"application/json", csrf, http.StatusOK)
	if !bytes.Contains(status, []byte(`"processing":"pending"`)) {
		t.Fatalf("accepted retry did not expose its durable pending state: %s", status)
	}
	retried := processor.nextJob(t, browser.origin)
	if retried.input.ID == job.input.ID {
		t.Fatal("retry must create a fresh Media Resizer attempt")
	}
	processor.finish(ctx, t, retried, "done", false)
	waitManagedMedia(t, "retry did not promote the uploaded photo", func() bool {
		current, err := model.Find[models.DemoProduct](ctx, product.ID)
		return err == nil && current.PhotoKey != product.PhotoKey && current.Revision == product.Revision+1
	})
	managedImageBytes(ctx, t, browser, link, processor.artifacts["display"])
}

func assertManagedProductFile(
	t *testing.T, ctx context.Context, original models.DemoProduct, browser managedTestBrowser, link string, source []byte,
) {
	t.Helper()
	product, err := model.Find[models.DemoProduct](ctx, original.ID)
	if err != nil || product.PhotoKey != original.PhotoKey || product.Revision != original.Revision {
		t.Fatalf("product file changed without a complete generation: %+v, %v", product, err)
	}
	data, err := storage.From(ctx).Get(ctx, original.PhotoKey)
	if err != nil || !bytes.Equal(data, source) {
		t.Fatalf("original bytes were removed or changed before promotion: %v", err)
	}
	managedImageBytes(ctx, t, browser, link, source)
}

func managedImageBytes(ctx context.Context, t *testing.T, browser managedTestBrowser, link string, expected []byte) {
	t.Helper()
	data := browser.request(ctx, t, http.MethodGet, link, nil, "", "", http.StatusOK)
	if !bytes.Equal(data, expected) {
		t.Fatalf("wrong file bytes returned at %s (%d bytes)", link, len(data))
	}
}
