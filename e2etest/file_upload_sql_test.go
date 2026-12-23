package e2etest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type fuSQLItem struct {
	ID       int64  `db:"id,pk"`
	Name     string `db:"name"`
	PhotoKey string `db:"photo_key"`
	Revision int64  `db:"revision"`
}

func (fuSQLItem) TableName() string { return "fu_sql_items" }

func TestFileUploadSQLDialects(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		dialect string
		driver  db.Driver
		env     string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_FILE_UPLOAD_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_FILE_UPLOAD_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			t.Parallel()
			dsn := ""
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			checkFileUploadSQL(t, target.driver, dsn)
		})
	}
}

func setupFileUploadSQLApp(t *testing.T, driver db.Driver, dsn string) *laraveltest.Client {
	t.Helper()
	cfg := panelConfig()
	cfg.BasePath = "/admin"
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			return flint.Principal{}, false, nil
		}
		return flint.Principal{Namespace: "e2e", Subject: subject}, true, nil
	}
	allowOwner := func(ctx context.Context, _ resource.Operation, _ *fuSQLItem) error {
		actor, ok := flint.PrincipalFrom(ctx)
		if !ok || actor.Subject != "owner" {
			return resource.ErrForbidden
		}
		return nil
	}
	items := flint.Model(flint.Resource[fuSQLItem]{
		Key: "items", Title: "Items",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.File("photo", "Photo", resource.Upload{
				Directory: "photos", Disk: "local", MaxBytes: 64 * 1024, MediaTypes: []string{"image/png"},
			}, fields.Column("photo_key")),
		},
		Scope:     func(_ context.Context, q *model.Builder[fuSQLItem]) *model.Builder[fuSQLItem] { return q },
		Authorize: allowOwner,
	})
	panel := flint.New(cfg, flint.CRUD(items))
	options := appearanceAppOptions(t, panel, "fu_sql_")
	uploadRoot := t.TempDir()
	options.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: uploadRoot}
	}
	env := map[string]string{"SESSION_DRIVER": "memory"}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "uploads.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	ctx := app.Context()
	if err := schema.DropIfExists(ctx, "fu_sql_items"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "fu_sql_items", func(b *schema.Blueprint) {
		b.ID()
		b.String("name")
		b.String("photo_key").Default("")
		b.BigInteger("revision").Default(1)
	}); err != nil {
		t.Fatal(err)
	}
	return app
}

func sendPhotoMultipart(
	t *testing.T, app *laraveltest.Client, subject, method, path, mutation, content string,
) *webtest.Response {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("mutation", mutation); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		part, err := w.CreateFormFile("files[photo]", "photo.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	if subject != "" {
		req.Header.Set("X-Test-Subject", subject)
	}
	return app.Do(req)
}

func checkFileUploadSQL(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	app := setupFileUploadSQLApp(t, driver, dsn)
	ctx := app.Context()
	first := encodeSQLTestPNG(t, 20)
	second := encodeSQLTestPNG(t, 120)

	const base = "/admin/items"
	bad := sendPhotoMultipart(t, app, "owner", http.MethodPost, base, `{"values":{"name":"Bad"}}`, "not-a-png")
	if bad.Status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid upload status = %d, want 422 (%s)", bad.Status, bad.Body)
	}
	created := sendPhotoMultipart(t, app, "owner", http.MethodPost, base, `{"values":{"name":"Lamp"}}`, first)
	if created.Status != http.StatusOK {
		t.Fatalf("create upload status = %d, want 200 (%s)", created.Status, created.Body)
	}
	item, err := model.Query[fuSQLItem]().WhereEq("name", "Lamp").First(ctx)
	if err != nil || item.PhotoKey == "" || item.Revision != 1 {
		t.Fatalf("persisted upload = %+v, %v", item, err)
	}
	firstKey := item.PhotoKey
	path := fmt.Sprintf("%s/%d", base, item.ID)
	fileURL := path + "/files/photo"

	owner := app.WithHeader("X-Test-Subject", "owner")
	other := app.WithHeader("X-Test-Subject", "other")
	res := owner.Get(fileURL).AssertOK()
	if res.Body != first || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected download response: len=%d cache=%q", len(res.Body), res.Header.Get("Cache-Control"))
	}
	other.Get(fileURL).AssertStatus(http.StatusForbidden)
	denied := sendPhotoMultipart(t, app, "other", http.MethodPatch, path, `{"revision":"1"}`, second)
	if denied.Status != http.StatusForbidden {
		t.Fatalf("unauthorized replace status = %d, want 403", denied.Status)
	}

	if rec := sendPhotoMultipart(t, app, "owner", http.MethodPatch, path, `{"revision":"1"}`, second); rec.Status != http.StatusOK {
		t.Fatalf("replace upload status = %d, want 200 (%s)", rec.Status, rec.Body)
	}
	stale := sendPhotoMultipart(t, app, "owner", http.MethodPatch, path, `{"revision":"1"}`, first)
	if stale.Status != http.StatusConflict {
		t.Fatalf("stale replace status = %d, want 409", stale.Status)
	}
	if got := owner.Get(fileURL).AssertOK().Body; got != second {
		t.Fatalf("replaced photo mismatch: len=%d want=%d", len(got), len(second))
	}
	updated, err := model.Find[fuSQLItem](ctx, item.ID)
	if err != nil || updated.PhotoKey == firstKey || updated.Revision != 2 {
		t.Fatalf("updated item = %+v, %v", updated, err)
	}
	disk := storage.From(ctx)
	if exists, err := disk.Exists(ctx, updated.PhotoKey); err != nil || !exists {
		t.Fatalf("new photo missing on disk: exists=%v err=%v", exists, err)
	}

	clearBody, err := json.Marshal(map[string]any{
		"revision": strconv.FormatInt(updated.Revision, 10),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, path, bytes.NewReader(clearBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Test-Subject", "owner")
	rec := app.Do(req)
	if rec.Status != http.StatusOK && rec.Status != http.StatusNoContent {
		t.Fatalf("delete uploaded item status = %d (%s)", rec.Status, rec.Body)
	}
	if _, err := model.Find[fuSQLItem](ctx, item.ID); err == nil {
		t.Fatal("expected uploaded item to be deleted")
	}
}

func encodeSQLTestPNG(t *testing.T, red uint8) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: red, G: 40, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
