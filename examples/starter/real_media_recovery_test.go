package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

// Only the local supervisor can stop and restart the disposable processor.
// A separate database, private disk and application key belong to each case.
func TestRealMediaRecovery(t *testing.T) {
	folder := os.Getenv("FLINT_TEST_MEDIA_RECOVERY_DIR")
	if folder == "" {
		t.Skip("requires the disposable Media Resizer supervisor")
	}
	endpoint := videoFixtureLoopbackURL(t, os.Getenv("FLINT_TEST_MEDIA_RESIZER_URL"))
	token := os.Getenv("FLINT_TEST_MEDIA_RESIZER_TOKEN")
	if endpoint.Scheme != "http" || endpoint.User != nil || endpoint.Path != "" || token == "" {
		t.Fatal("expected the supervised loopback server and disposable token")
	}
	control, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	port, err := strconv.ParseUint(endpoint.Port(), 10, 16)
	if err != nil || port < 1024 || endpoint.Hostname() != "127.0.0.1" {
		t.Fatal("supervisor requires a loopback port")
	}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) {
			for _, policy := range []string{"replace", "keep"} {
				t.Run(policy, func(t *testing.T) {
					checkRealRecovery(t, port, token, control, client, policy == "keep")
				})
			}
		})
	}
}

// Record only the job identities and the callback URLs (in memory). Status
// and artifacts always come from the real API, including after restart.
type recoveryFixture struct {
	app         atomic.Pointer[laravel.App]
	admitted    chan managedTestRequest
	transfer    chan struct{}
	interrupted chan struct{}
	reads       atomic.Int32
	dropped     atomic.Int32
	hold        atomic.Bool
	outage      atomic.Bool
	damage      atomic.Bool
	damaged     atomic.Int32
	calls       atomic.Int32
}

func (f *recoveryFixture) relay(t *testing.T, port uint64) string {
	t.Helper()
	endpoint := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	proxy := httputil.NewSingleHostReverseProxy(endpoint)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, _ error) {
		if r.Method == http.MethodGet {
			f.outage.Store(true)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method == http.MethodPost && r.URL.Path == "/jobs" {
			var job managedTestRequest
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err != nil || json.Unmarshal(data, &job) != nil || job.ID == "" || job.Callback == "" {
				t.Error("invalid job admission")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			select {
			case f.admitted <- job:
			default:
				t.Error("unexpected extra admission")
			}
		} else if r.Method == http.MethodGet && f.hold.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(relay.Close)
	return relay.URL + "/jobs"
}

func (f *recoveryFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	app := f.app.Load()
	if app == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	switch {
	case f.hold.Load() && r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/_flint/media-processing/webhook/"):
		// Reject once, then acknowledge the redelivery without waking Flint.
		if f.dropped.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/_flint/media-processing/source/"):
		f.source(app, w, r)
	default:
		app.ServeHTTP(w, r)
	}
}

func (f *recoveryFixture) source(app *laravel.App, w http.ResponseWriter, r *http.Request) {
	first := f.reads.Add(1) == 1
	if !first && !f.damage.Load() {
		app.ServeHTTP(w, r)
		return
	}
	checked := httptest.NewRecorder()
	app.ServeHTTP(checked, r)
	if checked.Code != http.StatusOK {
		w.WriteHeader(checked.Code)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	if !first {
		f.damaged.Add(1)
		_, _ = io.WriteString(w, "truncated")
		return
	}
	// Flush the PNG signature, then leave the first transfer open until
	// the supervisor kills its worker. A server-side timeout fails the test.
	if _, err := w.Write(checked.Body.Next(8)); err != nil {
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}
	close(f.transfer)
	select {
	case <-r.Context().Done():
		close(f.interrupted)
	case <-time.After(65 * time.Second):
	}
}

func (f *recoveryFixture) start(t *testing.T, env *config.Env, keep bool) context.Context {
	t.Helper()
	profiles := starterMediaProfiles(1280, 720, true, false)
	profiles[0].KeepOriginal = keep
	processor, err := mediaresizer.New(mediaresizer.Config{
		Endpoint: env.String("FLINT_MEDIA_RESIZER_URL", ""), Token: env.String("FLINT_MEDIA_RESIZER_TOKEN", ""),
		Profiles: profiles, ReconcileEvery: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := newVideoWithProcessing(env, &videoProcessing{Processor: processor})
	if err != nil {
		t.Fatal(err)
	}
	return startManagedRuntime(t, env, &f.app, runtime)
}

func (f *recoveryFixture) next(t *testing.T, origin string) managedTestRequest {
	t.Helper()
	select {
	case job := <-f.admitted:
		if !strings.HasPrefix(job.Callback, origin+"/_flint/media-processing/webhook/"+job.ID+"?proof=") {
			t.Fatal("callback does not belong to the current host and attempt")
		}
		return job
	case <-time.After(20 * time.Second):
		t.Fatal("no real media admission")
		return managedTestRequest{}
	}
}

func processorSignal(t *testing.T, dir *os.Root, action string) {
	t.Helper()
	if err := dir.WriteFile(action, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	awaitMediaEvent(t, action+" was not acknowledged", 60*time.Second, func() bool {
		_, err := dir.Stat(action)
		return os.IsNotExist(err)
	})
}

func awaitMediaEvent(t *testing.T, reason string, limit time.Duration, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal(reason)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

type recoveryPhoto struct {
	original models.DemoProduct
	source   []byte
	link     string
}

func uploadRecoveryPhoto(ctx context.Context, t *testing.T, b managedTestBrowser, title string, red uint8) recoveryPhoto {
	t.Helper()
	source := managedPNG(t, 1600, red)
	product := submitManagedProduct(t, ctx, b, title, source)
	return recoveryPhoto{product, source, fmt.Sprintf("%s/%d/files/photo", managedProductsPath, product.ID)}
}

func (p recoveryPhoto) unchanged(ctx context.Context, t *testing.T, b managedTestBrowser) {
	t.Helper()
	assertManagedProductFile(t, ctx, p.original, b, p.link, p.source)
}

func (p recoveryPhoto) ready(ctx context.Context, t *testing.T, b managedTestBrowser, keep bool) {
	t.Helper()
	target := resource.UploadTarget{Resource: "demo-products", RecordID: strconv.FormatInt(p.original.ID, 10), Field: "photo"}
	var current models.DemoProduct
	disk := storage.From(ctx)
	awaitMediaEvent(t, "renditions and retention were not committed", 60*time.Second, func() bool {
		row, err := model.Find[models.DemoProduct](ctx, p.original.ID)
		if err != nil {
			return false
		}
		result, err := mediaresizer.SavedRenditions(ctx, target, row.PhotoKey, "display")
		if err != nil || result.State != resource.ProcessingReady {
			return false
		}
		current = row
		exists, err := disk.Exists(ctx, p.original.PhotoKey)
		return err == nil && exists == keep
	})
	if keep {
		data, err := disk.Get(ctx, p.original.PhotoKey)
		if err != nil || !bytes.Equal(data, p.source) || current.PhotoKey != p.original.PhotoKey ||
			current.Revision != p.original.Revision {
			t.Fatal("retained original was changed")
		}
	} else if current.PhotoKey == p.original.PhotoKey || current.Revision != p.original.Revision+1 {
		t.Fatal("promotion must happen exactly once")
	}
	for variant, side := range map[string]int{"display": 1280, "preview": 320} {
		rendition, err := mediaresizer.SavedRenditions(ctx, target, current.PhotoKey, variant)
		if err != nil || rendition.State != resource.ProcessingReady || rendition.Key == p.original.PhotoKey {
			t.Fatalf("missing independent %s", variant)
		}
		data, err := disk.Get(ctx, rendition.Key)
		if err != nil {
			t.Fatal(err)
		}
		image, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || image.Width != side || image.Height != side {
			t.Fatalf("bad %s dimensions", variant)
		}
		// The product's Image field serves the stored key. Only attachment
		// PreviewMedia fields offer the inline variant routes.
		if variant == "display" {
			if keep {
				managedImageBytes(ctx, t, b, p.link, p.source)
			} else {
				managedImageBytes(ctx, t, b, p.link, data)
			}
		}
		other := target
		other.RecordID = "0"
		wrong, err := mediaresizer.SavedRenditions(ctx, other, current.PhotoKey, variant)
		if err != nil || wrong.Key != "" {
			t.Fatal("variant exposed for the wrong product")
		}
	}
}

func checkRealRecovery(t *testing.T, processorPort uint64, token string, control *os.Root, client string, keep bool) {
	t.Helper()
	test := &recoveryFixture{
		admitted: make(chan managedTestRequest, 4), transfer: make(chan struct{}), interrupted: make(chan struct{}),
	}
	server := httptest.NewUnstartedServer(test)
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	disabled := videoBrowserEnv(t.TempDir(), origin, client)
	relay := test.relay(t, processorPort)
	// Let the processor issue same-origin signed artifact links through the relay.
	port := videoFixtureLoopbackURL(t, relay).Port()
	if err := control.WriteFile("port", []byte(port), 0o600); err != nil {
		t.Fatal(err)
	}
	processorSignal(t, control, "short-reserve")
	env := disabled.With(map[string]string{"FLINT_MEDIA_RESIZER_URL": relay, "FLINT_MEDIA_RESIZER_TOKEN": token})
	seedVideoBrowser(t, env, "products")
	var browser managedTestBrowser
	var photo recoveryPhoto
	var job managedTestRequest
	test.hold.Store(true)
	if !t.Run("inflight", func(t *testing.T) {
		ctx := test.start(t, env, keep)
		browser = signInManagedBrowser(t, ctx, server, origin)
		photo = uploadRecoveryPhoto(ctx, t, browser, "Missed callback", 73)
		job = test.next(t, origin)
		select {
		case <-test.transfer:
			processorSignal(t, control, "crash")
		case <-time.After(30 * time.Second):
			t.Fatal("worker never started downloading the accepted source")
		}
		select {
		case <-test.interrupted:
			if test.reads.Load() != 1 {
				t.Fatal("source transfer retried before restart")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("worker crash did not interrupt the source transfer")
		}
		photo.unchanged(ctx, t, browser)
		assertOperationCount(ctx, t, 1)
	}) {
		return
	}
	if !t.Run("missed", func(t *testing.T) {
		ctx := test.start(t, env, keep)
		processorSignal(t, control, "normal-reserve")
		awaitMediaEvent(t, "missing callback redelivery", 90*time.Second, func() bool { return test.dropped.Load() >= 2 })
		if test.reads.Load() < 2 || len(test.admitted) != 0 {
			t.Fatal("worker did not resume the admitted job")
		}
		photo.unchanged(ctx, t, browser)
	}) {
		return
	}

	processorSignal(t, control, "stop")
	test.hold.Store(false)
	if !t.Run("reconcile", func(t *testing.T) {
		ctx := test.start(t, env, keep)
		awaitMediaEvent(t, "no status request during real outage", 30*time.Second, test.outage.Load)
		photo.unchanged(ctx, t, browser)
		processorSignal(t, control, "start")
		photo.ready(ctx, t, browser, keep)
		for range 2 {
			replayCallback(ctx, t, job)
		}
		photo.ready(ctx, t, browser, keep)
		assertOperationCount(ctx, t, 1)
	}) {
		return
	}
	var failed recoveryPhoto
	var old managedTestRequest
	if !t.Run("failure", func(t *testing.T) {
		processorSignal(t, control, "short-reserve")
		ctx := test.start(t, env, keep)
		test.damage.Store(true)
		failed = uploadRecoveryPhoto(ctx, t, browser, "Interrupted image", 145)
		old = test.next(t, origin)
		awaitMediaEvent(t, "no terminal processor failure", 300*time.Second, func() bool {
			found, err := db.Table("gouploads_media_operations").WhereEq("attempt_id", old.ID).WhereEq("state", "failed").Exists(ctx)
			return err == nil && found
		})
		if test.damaged.Load() == 0 {
			t.Fatal("failure did not exercise damaged input")
		}
		test.damage.Store(false)
		failed.unchanged(ctx, t, browser)
	}) {
		return
	}
	if !t.Run("disabled", func(t *testing.T) {
		calls := test.calls.Load()
		ctx := startManagedMediaFixture(t, disabled, &test.app)
		photo.ready(ctx, t, browser, keep)
		failed.unchanged(ctx, t, browser)
		fresh := uploadRecoveryPhoto(ctx, t, browser, "Unprocessed image", 88)
		fresh.unchanged(ctx, t, browser)
		assertOperationCount(ctx, t, 2)
		if test.calls.Load() != calls {
			t.Fatal("disabled integration made a request")
		}
	}) {
		return
	}
	t.Run("retry", func(t *testing.T) {
		processorSignal(t, control, "normal-reserve")
		ctx := test.start(t, env, keep)
		csrf := browser.csrf(ctx, t, fmt.Sprintf("%s/%d/edit", managedProductsPath, failed.original.ID))
		browser.request(ctx, t, http.MethodPost, failed.link+"/processing-retry", strings.NewReader("{}"),
			"application/json", csrf, http.StatusAccepted)
		attempt := test.next(t, origin)
		if attempt.ID == old.ID {
			t.Fatal("retry reused failed attempt")
		}
		replayCallback(ctx, t, old)
		failed.ready(ctx, t, browser, keep)
		replayCallback(ctx, t, old)
		replayCallback(ctx, t, attempt)
		failed.ready(ctx, t, browser, keep)
		photo.ready(ctx, t, browser, keep)
		assertOperationCount(ctx, t, 2)
		if len(test.admitted) != 0 {
			t.Fatal("unexpected extra processing while disabled or during replay")
		}
	})
}

func replayCallback(ctx context.Context, t *testing.T, job managedTestRequest) {
	t.Helper()
	sender := managedTestBrowser{http: &http.Client{Timeout: 5 * time.Second}}
	sender.request(ctx, t, http.MethodPost, job.Callback, strings.NewReader("{}"), "application/json", "", http.StatusNoContent)
}

func assertOperationCount(ctx context.Context, t *testing.T, want int) {
	t.Helper()
	for _, table := range []string{"gouploads_media_operations", "flint_media_files"} {
		if n, err := db.Table(table).Count(ctx); err != nil || n != want {
			t.Fatalf("want %d rows in %s, got %d: %v", want, table, n, err)
		}
	}
}
