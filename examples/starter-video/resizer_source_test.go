package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gologger "github.com/assurrussa/gologger"
	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	sendresizefile "github.com/assurrussa/gouploads/domain/files/usecases/command/send_resize_file"
	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
	"github.com/google/uuid"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/storage"

	bridge "github.com/assurrussa/flint/integrations/gouploads"
)

// A resizer can fetch a finalized private file without an admin session or a
// public storage URL. The host can reuse Laravel's disk signing instead of
// exposing another download endpoint or duplicating the source file.
func TestResizerSourceUsesPrivateLaravelDisk(t *testing.T) {
	const key = "media/video/main.mp4"
	const other = "media/video/other.mp4"
	const content = "original bytes"
	root := t.TempDir()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.ServeHTTP(w, r)
	}))
	defer server.Close()
	opts := laravel.Options{
		Env: videoBrowserEnv(root, "http://"+server.Listener.Addr().String(), "").With(map[string]string{
			"DATABASE_URL": "",
		}),
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Filesystems.Disks["media"] = config.LocalDisk{
				Root: filepath.Join(root, "media"), Mount: "/private-media",
			}
		},
	}
	var err error
	app, err = laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	disk := storage.From(ctx).Disk("media")
	for _, file := range []string{key, other} {
		if err := disk.Put(ctx, file, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := disk.URL(ctx, key); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("private disk returned a public link: %v", err)
	}
	signed, err := disk.TemporaryURL(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(signed)
	if err != nil || u.Host != server.Listener.Addr().String() || u.Path != "/private-media/"+key {
		t.Fatal("signed URL must use the named disk's mount on the app origin")
	}
	server.Start()
	get := func(raw string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := server.Client().Do(req)
		if err != nil {
			t.Fatalf("read fixture source: %T", err)
		}
		defer func() { _ = r.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, string(body)
	}
	if status, body := get(signed); status != http.StatusOK || body != content {
		t.Fatalf("signed fetch returned status %d, bytes %q", status, body)
	}
	tampered := *u
	tampered.Path = strings.ReplaceAll(tampered.Path, key, other)
	if status, _ := get(tampered.String()); status != http.StatusNotFound {
		t.Fatalf("signing one source must not authorize another existing file: %d", status)
	}
	u.RawQuery = ""
	if status, _ := get(u.String()); status != http.StatusNotFound {
		t.Fatalf("unsigned private media was not refused: %d", status)
	}
	t.Run("live-resizer", func(t *testing.T) {
		checkLiveResizerSource(t, disk, "media/live-local")
	})
	t.Run("live-resizer-s3", func(t *testing.T) {
		endpoint := os.Getenv("FLINT_TEST_STARTER_VIDEO_AWS_ENDPOINT")
		if endpoint == "" {
			t.Skip("requires a disposable local S3-compatible bucket")
		}
		requireLoopbackOrigin(t, endpoint)
		if os.Getenv("FLINT_TEST_STARTER_VIDEO_AWS_ACCESS_KEY_ID") == "" ||
			os.Getenv("FLINT_TEST_STARTER_VIDEO_AWS_SECRET_ACCESS_KEY") == "" {
			t.Fatal("provide the disposable bucket's explicit credentials")
		}
		s3 := storage.From(ctx).Disk("s3")
		prefix := "flint-resizer-test/" + uuid.NewString()
		t.Cleanup(func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = s3.DeleteDirectory(cleanup, prefix)
		})
		checkLiveResizerSource(t, s3, prefix)
	})
}

func requireLoopbackOrigin(t *testing.T, origin string) {
	t.Helper()
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.Fragment != "" || !net.ParseIP(parsed.Hostname()).IsLoopback() {
		t.Fatal("only a disposable loopback HTTP fixture is supported")
	}
}

func checkLiveResizerSource(t *testing.T, disk *storage.Disk, prefix string) {
	t.Helper()
	endpoint := os.Getenv("FLINT_TEST_MEDIA_RESIZER_URL")
	if endpoint == "" {
		t.Skip("requires a disposable local Media Resizer")
	}
	requireLoopbackOrigin(t, endpoint)
	token := os.Getenv("FLINT_TEST_MEDIA_RESIZER_TOKEN")
	if token == "" {
		t.Fatal("missing loopback fixture token")
	}
	fixture, err := os.ReadFile("testdata/clip.mp4.b64")
	if err != nil {
		t.Fatal(err)
	}
	video, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(fixture)))
	if err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 64, 48))); err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer httpClient.CloseIdleConnections()
	client, err := clientresizer.New(clientresizer.NewOptions(httpClient, endpoint+"/jobs", endpoint+"/jobs", gologger.Discard(),
		clientresizer.WithImageResizerToken(token), clientresizer.WithVideoResizerToken(token), clientresizer.WithArtifactClient(httpClient)))
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		kind, format string
		original     []byte
	}{{"video", "mp4", video}, {"image", "png", picture.Bytes()}} {
		t.Run(sample.kind, func(t *testing.T) {
			verifyResizedOriginal(t, disk, client, prefix, sample.kind, sample.format, sample.original)
		})
	}
}

func verifyResizedOriginal(t *testing.T, disk *storage.Disk, client *clientresizer.Service, prefix, kind, format string, original []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	object := host.ObjectType("flint_media_" + strings.ReplaceAll(uuid.NewString(), "-", ""))
	directory := path.Join(prefix, object.String(), "9", uuid.NewString())
	key := path.Join(directory, "original."+format)
	if err := disk.Put(ctx, key, original); err != nil {
		t.Fatal(err)
	}
	preset := sendresizefile.Preset{Name: "resized", Format: format, Width: 32, Height: 24, Quality: 82}
	if kind == "image" {
		preset.Fit = "cover"
	}
	file := host.File{
		FileType: host.GetFileTypeString(kind), UserID: new(int64(4)), ObjectType: object, ObjectID: host.ObjectIDPtr(9),
		FolderPath: directory, FileName: path.Base(key), Size: int64(len(original)), Slug: uuid.NewString(),
		Data: &host.FileData{Presets: map[host.PresetName]host.FilePreset{
			"main": {RelativePath: key, Size: int64(len(original))},
		}},
	}
	files, tx := newResizeFixtureRepo(t, disk)
	if err := tx.RunInTx(ctx, func(ctx context.Context) error {
		id, err := files.Create(ctx, file)
		file.ID = id
		return err
	}); err != nil {
		t.Fatalf("seed finalized file: %v", err)
	}
	storage := &videoStorage{finals: map[host.ObjectType]videoDestination{object: {disk: disk, prefix: prefix}}}
	artifacts := &resizeArtifacts{files: files, transaction: tx, client: client, storage: storage, maximumBytes: 1 << 20}
	var tickets []resizeTicket
	admission := &resizeAdmission{
		namespace: "flint-disposable-fixture", profile: preset, client: client, files: files, storage: storage,
		onQueued: func(_ context.Context, ticket resizeTicket, _ time.Time) error {
			tickets = append(tickets, ticket)
			return nil
		},
	}
	invalid, err := host.MarshalAfterProcessPayload(host.NewAfterProcessPayload(uploadActorID(5), host.UserTypeAdmin, file.ID, resizeAdmissionJob))
	if err != nil {
		t.Fatal(err)
	}
	if err := admission.Handle(ctx, invalid); err == nil || len(tickets) > 0 {
		t.Fatal("an after-job for another actor was not denied")
	}
	payload, err := host.MarshalAfterProcessPayload(host.NewAfterProcessPayload(uploadActorID(4), host.UserTypeAdmin, file.ID, resizeAdmissionJob))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := admission.Handle(ctx, payload); err != nil {
			t.Fatal(err)
		}
	}
	if len(tickets) != 2 || tickets[0] != tickets[1] {
		t.Fatal("retry after an uncertain submission must admit the same Media Resizer job")
	}
	ticket := tickets[0]
	encoded, err := json.Marshal(resizePollTicket{resizeTicket: ticket, Deadline: time.Now().Add(45 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	var artifact clientresizer.JobArtifact
	updateErr := errors.New("fixture rejects the last metadata update")
	failure := &failedDerivativeCommit{resizeArtifactFiles: files, err: updateErr}
	artifacts.files = failure
	poll := &resizePoll{
		client: client,
		save: func(ctx context.Context, completed resizeTicket, result clientresizer.JobArtifact) error {
			if completed != ticket {
				t.Fatal("received a result for a different source")
			}
			artifact = result
			return artifacts.save(ctx, completed, result)
		},
		failed: func(context.Context, resizeTicket) error { return errors.New("Media Resizer processing failed") },
	}
	timer := time.NewTicker(250 * time.Millisecond)
	defer timer.Stop()
	for {
		err = poll.Handle(ctx, string(encoded))
		if err == nil {
			break
		}
		if errors.Is(err, updateErr) {
			record, readErr := files.GetByID(ctx, file.ID)
			if readErr != nil {
				t.Fatal(readErr)
			}
			reserved := false
			for name, preset := range record.GetData().Presets {
				if name != "main" && preset.RelativePath != "" && !readyResizeArtifact(preset) {
					reserved = true
					if exists, readErr := disk.Exists(ctx, preset.RelativePath); readErr != nil || !exists {
						t.Fatalf("the written object must have a durable cleanup key: %v", readErr)
					}
				}
			}
			if !reserved {
				t.Fatal("rolled-back final commit left no cleanup key")
			}
			artifacts.files = files
			continue
		}
		if _, ok := outbox.DeferTime(err); !ok {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("Media Resizer did not finish")
		case <-timer.C:
		}
	}
	artifact.URL = "" // The retry must not need another remote download.
	if err := artifacts.save(ctx, ticket, artifact); err != nil {
		t.Fatal(err)
	}
	completed, err := files.GetByID(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	presets := completed.GetData().Presets
	if len(presets) != 2 || presets["main"].RelativePath != key || presets["main"].Size != int64(len(original)) {
		t.Fatal("derivative must not replace the original or create duplicate entries")
	}
	var result host.FilePreset
	for name, preset := range presets {
		if name != "main" {
			result = preset
		}
	}
	data, err := disk.Get(ctx, result.RelativePath)
	if err != nil || bytes.Equal(data, original) {
		t.Fatalf("expected a distinct derivative, got %d bytes: %v", len(data), err)
	}
	switch kind {
	case "video":
		if !bytes.Contains(data, []byte("ftyp")) {
			t.Fatal("derivative is not an MP4")
		}
	case "image":
		info, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || info.Width != 32 || info.Height != 24 {
			t.Fatalf("derivative dimensions = %dx%d, err = %v", info.Width, info.Height, err)
		}
	}
	stored, err := disk.Get(ctx, key)
	if err != nil || !bytes.Equal(stored, original) {
		t.Fatalf("original upload was not preserved: %v", err)
	}
}

type failedDerivativeCommit struct {
	resizeArtifactFiles
	err error
}

func (f *failedDerivativeCommit) Update(ctx context.Context, id int64, file host.File) error {
	for key, preset := range file.GetData().Presets {
		if key != "main" && readyResizeArtifact(preset) {
			return f.err
		}
	}
	return f.resizeArtifactFiles.Update(ctx, id, file)
}

func newResizeFixtureRepo(t *testing.T, disk *storage.Disk) (host.OriginalFilePersistence, host.TransactionRunner) {
	t.Helper()
	root := t.TempDir()
	dsn := os.Getenv("FLINT_TEST_MEDIA_ARTIFACT_DATABASE_URL")
	if dsn == "" {
		dsn = "sqlite:" + path.Join(root, "resize.sqlite")
	} else {
		connection, err := url.Parse(dsn)
		if err != nil || (connection.Scheme != "postgres" && connection.Scheme != "mysql") ||
			!net.ParseIP(connection.Hostname()).IsLoopback() || connection.Path == "" {
			t.Fatal("only a dedicated loopback PostgreSQL or MySQL fixture is supported")
		}
	}
	app, err := laravel.New(laravel.Options{
		Env:     config.NewEnv(map[string]string{"APP_BASE_PATH": root, "DATABASE_URL": dsn}),
		Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Connection = configureVideoConnection(cfg.Database.Connection)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	writer := db.From(ctx).Writer()
	cfg := host.StorageConfig{
		Driver: host.StorageDriverLocal, ProcessingMode: host.ProcessingOriginalOnly,
		Local: host.StorageLocalConfig{Root: path.Join(root, "spool")}, Public: host.StoragePublicConfig{Prefix: videoPrefix},
	}
	persistence, err := bridge.NewLaravelPersistence(writer, cfg, disk, videoJobs)
	if err != nil {
		t.Fatal(err)
	}
	runtime, _, closeRuntime, err := openBackend(ctx, writer, cfg, persistence, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeRuntime() })
	tx, ok := runtime.Files.(host.TransactionRunner)
	if !ok {
		t.Fatal("the native file repository does not expose its transaction")
	}
	return runtime.Files, tx
}
