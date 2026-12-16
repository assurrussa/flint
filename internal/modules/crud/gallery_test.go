package crud_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type galleryReadOnlyDecision struct{}

func (galleryReadOnlyDecision) Grants(context.Context, string) ([]rbac.ScopeRef, error) {
	return nil, nil
}
func (galleryReadOnlyDecision) Check(context.Context, string, ...rbac.ScopeRef) error { return nil }
func (galleryReadOnlyDecision) AllowsMutation() bool                                  { return false }

type httpGalleryProduct struct {
	ID       int64  `db:"id,pk"`
	Name     string `db:"name"`
	Revision int64  `db:"revision"`
}

func (httpGalleryProduct) TableName() string { return "http_gallery_products" }

type httpGalleryPhoto struct {
	ID        int64               `db:"id,pk"`
	ProductID int64               `db:"product_id"`
	Label     string              `db:"label"`
	FileKey   string              `db:"file_key"`
	SortOrder int64               `db:"sort_order"`
	IsCover   bool                `db:"is_cover"`
	Revision  int64               `db:"revision"`
	Product   *httpGalleryProduct `model:"belongs_to,foreign_key=product_id"`
}

func (httpGalleryPhoto) TableName() string { return "http_gallery_photos" }

func tinyPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newGalleryHTTPApp(
	t *testing.T,
	principalFn func(*web.Request) flint.Principal,
	authProd func(context.Context, resource.Operation, *httpGalleryProduct) error,
	authPhoto func(context.Context, resource.Operation, *httpGalleryPhoto) error,
) *laraveltest.Client {
	t.Helper()
	tmp := t.TempDir()
	prodScope := func(_ context.Context, q *model.Builder[httpGalleryProduct]) *model.Builder[httpGalleryProduct] {
		return q.WhereGt("id", int64(0))
	}
	photoScope := func(_ context.Context, q *model.Builder[httpGalleryPhoto]) *model.Builder[httpGalleryPhoto] {
		return q.WhereGt("id", int64(0))
	}
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			return principalFn(r), true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD(), flint.Module{
		ID: "test.gallery",
		Resources: []flint.Registration{
			flint.Model(flint.Resource[httpGalleryProduct]{
				Key:         "gallery-products",
				Title:       "Products",
				Concurrency: flint.Concurrency{RevisionColumn: "revision"},
				Fields: []flint.Field{
					fields.Text("name", "Name", fields.Editable(), fields.Required()),
					fields.Gallery("gallery", "Photos", resource.GalleryUpload{
						Resource:    "gallery-photos",
						ParentField: "product",
						FileField:   "file",
						SortColumn:  "sort_order",
						CoverColumn: "is_cover",
						MaxItems:    5,
					}, fields.Editable()),
				},
			}, flint.ModelOptions[httpGalleryProduct]{
				Scope:     prodScope,
				Authorize: authProd,
			}),
			flint.Model(flint.Resource[httpGalleryPhoto]{
				Key:         "gallery-photos",
				Title:       "Photos",
				Concurrency: flint.Concurrency{RevisionColumn: "revision"},
				Fields: []flint.Field{
					fields.Text("label", "Label", fields.Editable()),
					fields.File("file", "File", resource.Upload{
						Mode:          resource.Multipart,
						Disk:          "local",
						Directory:     "product-photos",
						FilenameField: "label",
						MediaTypes:    []string{"image/png"},
						MaxBytes:      1 << 20,
					}, fields.Column("file_key"), fields.Editable()),
				},
			}, flint.ModelOptions[httpGalleryPhoto]{
				Scope:     photoScope,
				Authorize: authPhoto,
				Relations: []flint.Relation[httpGalleryPhoto]{
					flint.BelongsTo[httpGalleryPhoto, httpGalleryProduct](
						"product", "Product", "product",
						prodScope, func(p httpGalleryProduct) string { return p.Name },
						fields.Editable(),
					),
				},
			}),
		},
	})

	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_BASE_PATH":  tmp,
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(tmp, "crud-gallery.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	for _, stmt := range []string{
		`CREATE TABLE http_gallery_products (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE http_gallery_photos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id INTEGER NOT NULL,
			label TEXT NOT NULL,
			file_key TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			is_cover BOOLEAN NOT NULL DEFAULT 0,
			revision INTEGER NOT NULL DEFAULT 1,
			UNIQUE(product_id, sort_order)
		)`,
	} {
		if _, err := db.Exec(app.Context(), stmt); err != nil {
			t.Fatalf("DDL: %v", err)
		}
	}
	prod := httpGalleryProduct{ID: 1, Name: "Lens", Revision: 1}
	if err := model.Create(app.Context(), &prod); err != nil {
		t.Fatal(err)
	}
	disk := storage.From(app.Context()).Disk("local")
	pngBytes := tinyPNG(t, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	if err := disk.Put(app.Context(), "product-photos/first.png", pngBytes); err != nil {
		t.Fatal(err)
	}
	if err := disk.Put(app.Context(), "product-photos/second.png", pngBytes); err != nil {
		t.Fatal(err)
	}
	for _, photo := range []httpGalleryPhoto{
		{ID: 10, ProductID: 1, Label: "first.png", FileKey: "product-photos/first.png", SortOrder: 1, IsCover: true, Revision: 1},
		{ID: 11, ProductID: 1, Label: "second.png", FileKey: "product-photos/second.png", SortOrder: 2, IsCover: false, Revision: 1},
	} {
		p := photo
		if err := model.Create(app.Context(), &p); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func TestGalleryHTTPUploadSaveConflictAndPrivateBytes(t *testing.T) {
	allowAllProd := func(context.Context, resource.Operation, *httpGalleryProduct) error { return nil }
	allowAllPhoto := func(context.Context, resource.Operation, *httpGalleryPhoto) error { return nil }
	app := newGalleryHTTPApp(
		t,
		func(*web.Request) flint.Principal { return flint.Principal{Namespace: "staff", Subject: "editor-1"} },
		allowAllProd,
		allowAllPhoto,
	)

	// Load edit page to initialize CSRF session & verify galleries prop.
	app.Get("/office/gallery-products/1/edit").AssertOK()

	loadResp := app.GetJSON("/office/gallery-products/1/gallery/gallery").AssertOK()
	var initial resource.GalleryState
	if err := json.Unmarshal([]byte(loadResp.Body), &initial); err != nil {
		t.Fatal(err)
	}
	if !initial.CanSave || !initial.CanUpload || !initial.CanDelete || len(initial.Items) != 2 {
		t.Fatalf("unexpected initial gallery state: %+v", initial)
	}
	if initial.SaveURL == "" || initial.UploadURL == "" {
		t.Fatalf("expected mutation URLs on editable gallery: %+v", initial)
	}

	// Stage a new PNG via multipart upload.
	pngBytes := tinyPNG(t, color.RGBA{R: 200, G: 50, B: 50, A: 255})
	upResp := app.Upload(initial.UploadURL, nil, webtest.File{
		Field:   "file",
		Name:    "third.png",
		Content: pngBytes,
	}).AssertOK()
	var staged resource.StagedGalleryUpload
	if err := json.Unmarshal([]byte(upResp.Body), &staged); err != nil {
		t.Fatal(err)
	}
	if staged.Receipt == "" || staged.Label != "third.png" {
		t.Fatalf("unexpected staged upload: %+v", staged)
	}

	// Save gallery: reorder (11 first, staged third second), remove 10, set staged third as cover.
	coverIdx := 1
	savePayload := resource.GallerySaveInput{
		Revision: initial.Revision,
		Items: []resource.GalleryItemInput{
			{ID: "11", Revision: initial.Items[1].Revision},
			{UploadReceipt: staged.Receipt, Label: staged.Label},
		},
		Removed: []resource.RevisionedID{
			{ID: "10", Revision: initial.Items[0].Revision},
		},
		CoverIndex: &coverIdx,
	}
	saveResp := app.PatchJSON(initial.SaveURL, savePayload).AssertOK()
	var saved struct {
		Gallery resource.GalleryState `json:"gallery"`
	}
	if err := json.Unmarshal([]byte(saveResp.Body), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Gallery.Items) != 2 {
		t.Fatalf("expected 2 saved items, got %d", len(saved.Gallery.Items))
	}
	if saved.Gallery.Items[0].ID != "11" || saved.Gallery.Items[0].Cover {
		t.Fatalf("expected item 11 first and non-cover, got %+v", saved.Gallery.Items[0])
	}
	if !saved.Gallery.Items[1].Cover || saved.Gallery.Items[1].Label != "third.png" {
		t.Fatalf("expected third.png second and cover, got %+v", saved.Gallery.Items[1])
	}

	// Removing row 10 must retain bytes on private disk.
	exists, err := storage.From(app.Context()).Disk("local").Exists(app.Context(), "product-photos/first.png")
	if err != nil || !exists {
		t.Fatalf("expected removed gallery item bytes retained on disk (exists=%v, err=%v)", exists, err)
	}

	// Stale version returns 409 Conflict with fresh current state.
	conflictResp := app.PatchJSON(initial.SaveURL, resource.GallerySaveInput{
		Revision: initial.Revision,
		Items:    []resource.GalleryItemInput{{ID: "11", Revision: initial.Items[1].Revision}},
	}).AssertStatus(http.StatusConflict)
	var conflictBody struct {
		Code    string                 `json:"code"`
		Current *resource.GalleryState `json:"current"`
	}
	if err := json.Unmarshal([]byte(conflictResp.Body), &conflictBody); err != nil {
		t.Fatal(err)
	}
	if conflictBody.Code != "record_changed" || conflictBody.Current == nil || conflictBody.Current.Revision == initial.Revision {
		t.Fatalf("unexpected conflict response: %+v", conflictBody)
	}
}

func TestGalleryHTTPReaderPreviewAndReadOnlyBoundary(t *testing.T) {
	readOnlyProd := func(_ context.Context, op resource.Operation, _ *httpGalleryProduct) error {
		if op == resource.List {
			return nil
		}
		return resource.ErrForbidden
	}
	readOnlyPhoto := func(_ context.Context, op resource.Operation, _ *httpGalleryPhoto) error {
		if op == resource.List {
			return nil
		}
		return resource.ErrForbidden
	}
	app := newGalleryHTTPApp(
		t,
		func(*web.Request) flint.Principal { return flint.Principal{Namespace: "staff", Subject: "reader-1"} },
		readOnlyProd,
		readOnlyPhoto,
	)

	// Reader can load gallery state without edit URLs and can preview/download private bytes.
	loadResp := app.GetJSON("/office/gallery-products/1/gallery/gallery").AssertOK()
	var state resource.GalleryState
	if err := json.Unmarshal([]byte(loadResp.Body), &state); err != nil {
		t.Fatal(err)
	}
	if state.CanSave || state.CanUpload || state.CanDelete || state.SaveURL != "" || state.UploadURL != "" {
		t.Fatalf("reader must not receive mutation capability: %+v", state)
	}
	if len(state.Items) != 2 || state.Items[0].PreviewURL == "" || state.Items[0].DownloadURL == "" {
		t.Fatalf("expected preview/download URLs for reader: %+v", state)
	}

	app.Get(state.Items[0].PreviewURL).AssertOK().
		AssertHeader("Cache-Control", "private, no-store").
		AssertHeader("X-Content-Type-Options", "nosniff")
	app.Get(state.Items[0].DownloadURL).AssertOK()

	// Direct mutation endpoints must be rejected with 403.
	app.Get("/office/gallery-products").AssertOK()
	app.PatchJSON("/office/gallery-products/1/gallery/gallery", resource.GallerySaveInput{
		Revision: state.Revision,
		Items:    []resource.GalleryItemInput{{ID: "10", Revision: state.Items[0].Revision}},
	}).AssertStatus(http.StatusForbidden)
	app.Upload("/office/gallery-products/1/gallery/gallery/upload", nil, webtest.File{
		Field:   "file",
		Name:    "nope.png",
		Content: tinyPNG(t, color.RGBA{A: 255}),
	}).AssertStatus(http.StatusForbidden)

	// Ensure read-only access decision disables mutation capabilities cleanly.
	roCtx := accesscheck.Bind(app.Context(), galleryReadOnlyDecision{})
	if accesscheck.AllowsMutation(roCtx) {
		t.Fatal("expected read-only decision to block mutations")
	}
}
