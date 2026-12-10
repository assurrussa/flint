package gouploads //nolint:testpackage // Uses the bridge suite’s shared private browser fixture.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type browserProduct struct {
	ID       int64
	Name     string
	Revision int64
	Photo    *string
}

func TestBrowserResumesTUS(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the installed Playwright index.mjs")
	}
	for _, variant := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(variant), func(t *testing.T) {
			dir := t.TempDir()
			disk := filepath.Join(dir, "media")
			worker := &pendingUploader{uuid: host.NewUserID()}
			bridge, transport := newBrowserTransport(t, disk, worker)
			app := startBrowserApp(t, dir, variant, bridge, transport, browserDisk{
				disk: config.LocalDisk{Root: disk}, directory: "photos", maxBytes: 1024,
			})
			t.Cleanup(func() { _ = app.Close() })
			ctx := app.Context(t.Context())
			if err := schema.Create(ctx, "browser_products", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.BigInteger("revision")
				table.Text("photo").Nullable()
			}); err != nil {
				t.Fatal(err)
			}
			row := browserProduct{Name: "Existing item", Revision: 1}
			if err := model.Create(ctx, &row); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(app)
			t.Cleanup(server.Close)
			run, stop := context.WithTimeout(t.Context(), 70*time.Second)
			defer stop()
			//nolint:gosec // Fixed executable and repository script; fixtures are arguments, not shell source.
			cmd := exec.CommandContext(run, "node", "browser.mjs", playwright, server.URL, string(variant))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("browser acceptance: %s (%v)", output, err)
			}
			t.Log(string(output))
			actual, err := model.Query[browserProduct]().Find(ctx, row.ID)
			if err != nil || actual.Photo == nil || *actual.Photo != "photos/browser.png" || actual.Revision != 2 {
				t.Fatalf("attachment not persisted: %+v (%v)", actual, err)
			}
		})
	}
}

func newBrowserTransport(t *testing.T, disk string, worker *pendingUploader) (*Bridge, http.Handler) {
	t.Helper()
	store, err := host.NewTusStore(host.StorageConfig{Local: host.StorageLocalConfig{Root: disk}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const actor, id = int64(42), int64(1)
	const entity = host.ObjectType("browser_products_photo")
	config := Config{
		Endpoint: "/uploads/tus", Strategy: "flint", ChunkSize: 32, FileType: host.FileTypeImage,
		ResolveSlot: func(_ context.Context, target resource.UploadTarget) (Binding, error) {
			if target.Resource != "products" || target.RecordID != "1" || target.Field != "photo" {
				return Binding{}, resource.ErrForbidden
			}
			return Binding{ObjectType: entity, ObjectID: id, UserID: actor}, nil
		},
		MatchStorage: func(host.File) bool { return true },
	}
	polls := 0
	config.LookupFile = func(ctx context.Context, _ int64) (host.File, error) {
		worker.mu.Lock()
		defer worker.mu.Unlock()
		if worker.file.ID == 0 || polls == 0 {
			polls++
			return worker.file, nil
		}
		if !worker.file.IsUploadCompleted() {
			if err := storage.Put(ctx, "photos/browser.png", worker.bytes); err != nil {
				return host.File{}, err
			}
			worker.file.Data.Uploader.Status = host.FileUploadTaskStatusCompleted
			worker.file.Data.Presets = map[host.PresetName]host.FilePreset{
				"main": {RelativePath: "photos/browser.png", Size: int64(len(worker.bytes))},
			}
		}
		return worker.file, nil
	}
	bridge, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	handler := host.NewUploadHandlerWithPolicy(worker, nil, store, host.NewSlogLogger(nil),
		func(context.Context, map[string]string) (host.UploadContext, error) {
			// The dedicated loopback fixture authorizes requests before this
			// handler. Real hosts must resolve their Laravel identity here.
			return host.UploadContext{UserID: actor, UserUUID: worker.uuid}, nil
		},
		func(path string) string { return path },
		host.UploadHandlerPolicy{
			Authorize: func(_ context.Context, user host.UploadContext, _ string, file host.File) error {
				if user.UserID != actor || file.ObjectType != entity || file.ObjectID.Int64() != id {
					return errors.New("upload target denied")
				}
				return nil
			},
			ResolveActor: func(_ context.Context, user host.UploadContext) (int64, int64, error) {
				return 0, user.UserID, nil
			},
		})
	handler.RegisterStrategy("flint", imageStrategy{})
	transport, err := host.NewStandardUploadHandler(handler, "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	return bridge, bridge.Transport(transport)
}

type browserDisk struct {
	disk      config.Disk
	directory string
	maxBytes  int64
}

func startBrowserApp(
	t *testing.T, dir string, variant flint.Client, bridge *Bridge, transport http.Handler, files browserDisk,
) *laravel.App {
	t.Helper()
	return startBrowserAppOnDB(t, dir, variant, bridge, transport, files, nil)
}

func startBrowserAppOnDB(
	t *testing.T, dir string, variant flint.Client, bridge *Bridge, transport http.Handler, files browserDisk, conn *db.DB,
) *laravel.App {
	t.Helper()
	panel := flint.NewWithModules(flint.Config{
		Client: variant,
		UploadProfiles: map[string]resource.Upload{
			"resumable-image": {
				Mode: resource.TUS, Resumable: bridge, Preview: resource.Image,
				MaxBytes: files.maxBytes, MediaTypes: []string{"image/png"},
			},
		},
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "fixture", Subject: "42"}, true, nil
		},
		AuthorizePrincipal: func(context.Context, flint.Principal) error { return nil },
	}, flint.Dashboard(), flint.Sidebar(), flint.CRUD(flint.Model(flint.Resource[browserProduct]{
		Key: "products", Title: "Products", UploadDirectory: files.directory,
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable()),
			fields.FileFromProfile("photo", "Photo", "resumable-image"),
		},
	}, flint.ModelOptions[browserProduct]{
		Scope:     func(_ context.Context, q *model.Builder[browserProduct]) *model.Builder[browserProduct] { return q },
		Authorize: func(context.Context, resource.Operation, *browserProduct) error { return nil },
	})))
	app, err := laravel.New(laravel.Options{
		DB: conn,
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_BASE_PATH": dir, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite:./browser.sqlite", "SESSION_DRIVER": "memory",
		}),
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Filesystems = config.Filesystems{Default: "local", Disks: map[string]config.Disk{"local": files.disk}}
		},
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Handle("/uploads/tus", transport)
			router.Handle("/uploads/tus/{path...}", transport).Limits(web.Limits{Body: bridge.config.ChunkSize + 1})
		}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				host, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil || host != "127.0.0.1" || r.Header.Get("X-Upload-Fixture") != "local" {
					return web.Abort(http.StatusForbidden)
				}
				return next(r)
			}))
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return app
}
