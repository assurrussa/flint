package crud_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"path/filepath"
	"reflect"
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
	"github.com/assurrussa/flint/ext"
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
	maxBytes int64,
	principalFn func(*web.Request) flint.Principal,
	authProd func(context.Context, resource.Operation, *httpGalleryProduct) error,
	authPhoto func(context.Context, resource.Operation, *httpGalleryPhoto) error,
	tus ...*galleryProvider,
) *laraveltest.Client {
	t.Helper()
	tmp := t.TempDir()
	prodScope := func(_ context.Context, q *model.Builder[httpGalleryProduct]) *model.Builder[httpGalleryProduct] {
		return q.WhereGt("id", int64(0))
	}
	photoScope := func(_ context.Context, q *model.Builder[httpGalleryPhoto]) *model.Builder[httpGalleryPhoto] {
		return q.WhereGt("id", int64(0))
	}
	upload := resource.Upload{
		Mode: resource.Multipart, Disk: "local", Directory: "product-photos",
		FilenameField: "label", MediaTypes: []string{"image/png"}, MaxBytes: maxBytes,
	}
	if len(tus) != 0 {
		upload.Mode, upload.Resumable, upload.FilenameField = resource.TUS, tus[0], ""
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
					fields.File("file", "File", upload, fields.Column("file_key"), fields.Editable()),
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

	if len(tus) != 0 {
		tus[0].panel = panel
	}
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

func TestGalleryHTTPMultipartFileBudget(t *testing.T) {
	limit := int64(web.NoLimit)
	app := newGalleryHTTPApp(t, 64<<20, func(r *web.Request) flint.Principal {
		limits := r.Limits()
		limits.Uploads = limit
		r.SetLimits(limits)
		return flint.Principal{Namespace: "staff", Subject: "editor"}
	}, func(context.Context, resource.Operation, *httpGalleryProduct) error { return nil },
		func(context.Context, resource.Operation, *httpGalleryPhoto) error { return nil })
	const base = "/office/gallery-products/1/gallery/gallery"
	app.GetJSON(base).AssertOK().AssertJSONPath("upload.maxBytes", 32<<20)

	// Leave 1 KiB for the file once the multipart framing allowance is reserved.
	limit = (64 << 10) + 1024
	app.GetJSON(base).AssertOK().AssertJSONPath("upload.maxBytes", 1024)
	data := make([]byte, 1025)
	copy(data, tinyPNG(t, color.RGBA{A: 255}))
	app.Upload(base+"/upload", nil, webtest.File{Field: "file", Name: "too-large.png", Content: data}).
		AssertStatus(http.StatusUnprocessableEntity)
	app.Upload(base+"/upload", nil, webtest.File{Field: "file", Name: "fits.png", Content: data[:1024]}).AssertOK()
}

func TestGalleryHTTPUploadSaveConflictAndPrivateBytes(t *testing.T) {
	allowAllProd := func(context.Context, resource.Operation, *httpGalleryProduct) error { return nil }
	allowAllPhoto := func(context.Context, resource.Operation, *httpGalleryPhoto) error { return nil }
	app := newGalleryHTTPApp(
		t, 1024,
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
	if initial.Upload == nil || initial.Upload.MaxBytes != 1024 {
		t.Fatalf("expected the smaller field limit, got %+v", initial.Upload)
	}
	app.Upload(initial.UploadURL, nil, webtest.File{Field: "file", Name: "too-large.png", Content: make([]byte, 1025)}).
		AssertStatus(http.StatusUnprocessableEntity)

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
		t, 1<<20,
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

type galleryProvider struct {
	panel  *flint.Panel
	target resource.UploadTarget
	claims int
}

func (p *galleryProvider) Prepare(_ context.Context, target resource.UploadTarget) (resource.TusClient, error) {
	p.target = target
	return resource.TusClient{Endpoint: "/office/upload", ChunkSize: 1024}, nil
}

func (p *galleryProvider) Resolve(
	_ context.Context, target resource.UploadTarget, receipt string,
) (resource.CompletedUpload, error) {
	if target != p.target {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	result := resource.CompletedUpload{Key: "product-photos/third.png", MediaType: "image/png", Size: 100}
	switch receipt {
	case "pending":
		return resource.CompletedUpload{}, resource.ErrUploadPending
	case "large":
		result.Size = 1<<20 + 1
	case "wrong":
		result.MediaType = "image/jpeg"
	case "ready", "alias":
	default:
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	return result, nil
}

func (*galleryProvider) PendingReplacement(context.Context, resource.UploadTarget) (resource.PendingReplacement, error) {
	return resource.PendingReplacement{}, nil
}

func (p *galleryProvider) ClaimReplacement(ctx context.Context, target resource.UploadTarget, receipt, key string) error {
	if !db.InTransaction(ctx) || target != p.target || receipt != "ready" || key != "product-photos/third.png" {
		return resource.ErrForbidden
	}
	p.claims++
	_, err := db.Exec(ctx, "INSERT INTO gallery_claims (receipt) VALUES (?)", receipt)
	return err
}

func TestGalleryResumableClaimsOriginalInSaveTransaction(t *testing.T) {
	provider := &galleryProvider{}
	app := newGalleryHTTPApp(t, 1<<20,
		func(*web.Request) flint.Principal { return flint.Principal{Namespace: "staff", Subject: "editor"} },
		func(context.Context, resource.Operation, *httpGalleryProduct) error { return nil },
		func(context.Context, resource.Operation, *httpGalleryPhoto) error { return nil }, provider)
	ctx := app.Context()
	const base = "/office/gallery-products/1/gallery/gallery"
	app.GetJSON(base).AssertOK()
	pngBytes := tinyPNG(t, color.RGBA{A: 255})
	if err := storage.From(ctx).Disk("local").Put(ctx, "product-photos/third.png", pngBytes); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE gallery_claims (receipt TEXT PRIMARY KEY)",
		`CREATE TRIGGER concurrent_edit AFTER INSERT ON http_gallery_photos BEGIN
			UPDATE http_gallery_products SET revision = revision + 1 WHERE id = NEW.product_id;
		END`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	stage := func(receipt string) resource.GalleryItemInput {
		response := app.PostJSON(base+"/tus-status", map[string]string{"receipt": receipt}).AssertOK()
		var staged resource.StagedGalleryUpload
		if err := json.Unmarshal([]byte(response.Body), &staged); err != nil || staged.Receipt == "" {
			t.Fatalf("stage failed: %v", err)
		}
		return resource.GalleryItemInput{UploadReceipt: staged.Receipt}
	}
	cover := 0
	input := resource.GallerySaveInput{
		Revision: "1", CoverIndex: &cover,
		Items: []resource.GalleryItemInput{
			{ID: "10", Revision: "1"}, {ID: "11", Revision: "1"}, stage("ready"), stage("alias"),
		},
	}
	app.PatchJSON(base, input).AssertStatus(http.StatusBadRequest)
	if provider.claims != 0 {
		t.Fatal("status polling or duplicate object consumed the original")
	}
	input.Items = input.Items[:3]
	app.PatchJSON(base, input).AssertStatus(http.StatusConflict)
	if provider.claims != 1 {
		t.Fatal("did not exercise rollback after the claim")
	}
	if _, err := db.Exec(ctx, "DROP TRIGGER concurrent_edit"); err != nil {
		t.Fatal(err)
	}
	app.PatchJSON(base, input).AssertOK().AssertJSONPath("gallery.revision", "2")
	if count, err := db.Table("gallery_claims").Count(ctx); err != nil || count != 1 || provider.claims != 2 {
		t.Fatalf("want one durable claim after retry, got %d with %d attempts: %v", count, provider.claims, err)
	}
}

func TestResumableGalleryAndFileSettings(t *testing.T) {
	actor := flint.Principal{Namespace: "staff", Subject: "editor"}
	provider := &galleryProvider{}
	revoked := false
	app := newGalleryHTTPApp(t, 1<<20, func(*web.Request) flint.Principal { return actor },
		func(_ context.Context, op resource.Operation, _ *httpGalleryProduct) error {
			if revoked && op == resource.Update {
				return resource.ErrForbidden
			}
			return nil
		},
		func(_ context.Context, op resource.Operation, _ *httpGalleryPhoto) error {
			if revoked && op == resource.Update {
				return resource.ErrForbidden
			}
			return nil
		}, provider)
	ctx := flint.WithPrincipal(app.Context(), actor)
	panel := provider.panel
	for _, target := range []resource.UploadTarget{
		{Resource: "gallery-products", Field: "gallery", RecordID: "1"},
		{Resource: "gallery-photos", Field: "file", RecordID: "10"},
	} {
		for range 2 {
			fields := ext.Media(panel).ResumableFields()
			settings, err := ext.Media(panel).AuthorizeUpload(ctx, target)
			if err != nil || len(fields) != 2 || settings.Mode != resource.TUS || settings.Resumable != provider ||
				len(settings.MediaTypes) != 1 || settings.MediaTypes[0] != "image/png" {
				t.Fatalf("declarations %+v, admission %+v: %v", fields, settings, err)
			}
			field := fields[0]
			if field.Resource != target.Resource {
				field = fields[1]
			}
			if field.Resource != target.Resource || field.Field != target.Field ||
				field.Inline || !reflect.DeepEqual(field.Settings, settings) {
				t.Fatalf("declaration %+v, admission %+v", field, settings)
			}
			field.Settings.MediaTypes[0] = "changed"
			if settings.MediaTypes[0] != "image/png" {
				t.Fatal("admission shares the declaration's media types")
			}
			settings.MediaTypes[0] = "changed"
		}
		missing := target
		missing.RecordID = "999"
		if _, err := ext.Media(panel).AuthorizeUpload(ctx, missing); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("missing row %+v: %v", missing, err)
		}
		revoked = true
		if _, err := ext.Media(panel).AuthorizeUpload(ctx, target); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("revoked row %+v: %v", target, err)
		}
		revoked = false
	}
	if count, err := db.Table("http_gallery_photos").Count(ctx); err != nil || count != 2 {
		t.Fatalf("unexpected attachment count %d: %v", count, err)
	}
}

func TestGalleryResumableUsesParentTargetAndAttachmentPolicy(t *testing.T) {
	actor := flint.Principal{Namespace: "staff", Subject: "editor"}
	provider := &galleryProvider{}
	deny := false
	app := newGalleryHTTPApp(t, 1<<20, func(r *web.Request) flint.Principal {
		limits := r.Limits()
		limits.Uploads = (64 << 10) + 1024
		r.SetLimits(limits)
		return actor
	},
		func(context.Context, resource.Operation, *httpGalleryProduct) error { return nil },
		func(_ context.Context, op resource.Operation, _ *httpGalleryPhoto) error {
			if deny && op == resource.Create {
				return resource.ErrForbidden
			}
			return nil
		}, provider)
	const base = "/office/gallery-products/1/gallery/gallery"
	var state resource.GalleryState
	resp := app.GetJSON(base).AssertOK()
	if err := json.Unmarshal([]byte(resp.Body), &state); err != nil {
		t.Fatal(err)
	}
	want := resource.UploadTarget{Resource: "gallery-products", Field: "gallery", RecordID: "1"}
	if provider.target != want || state.Upload == nil || state.Upload.TUS == nil || state.UploadURL != base+"/tus-status" {
		t.Fatalf("target %+v, state %+v", provider.target, state)
	}
	if state.Upload.MaxBytes != 1<<20 {
		t.Fatalf("multipart body limit affected TUS: %+v", state.Upload)
	}
	ctx := flint.WithPrincipal(app.Context(), actor)
	settings, err := ext.Media(provider.panel).AuthorizeUpload(ctx, want)
	if err != nil || settings.MaxBytes != 1<<20 || settings.Directory != "product-photos" {
		t.Fatalf("settings %+v, err %v", settings, err)
	}
	app.Upload(base+"/upload", nil, webtest.File{
		Field: "file", Name: "third.png", Content: tinyPNG(t, color.RGBA{A: 255}),
	}).AssertStatus(http.StatusNotFound)
	for receipt, status := range map[string]int{"pending": 202, "large": 403, "wrong": 403, "foreign": 404} {
		app.PostJSON(state.UploadURL, map[string]string{"receipt": receipt}).AssertStatus(status)
	}
	response := app.PostJSON(state.UploadURL, map[string]string{"receipt": "ready"}).AssertOK()
	var staged struct {
		resource.StagedGalleryUpload
		Ready bool `json:"ready"`
	}
	if err := json.Unmarshal([]byte(response.Body), &staged); err != nil || !staged.Ready || staged.Receipt == "" {
		t.Fatalf("missing signed receipt: %v", err)
	}
	deny = true
	if _, err := ext.Media(provider.panel).AuthorizeUpload(ctx, want); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked create policy: %v", err)
	}
	app.PostJSON(state.UploadURL, map[string]string{"receipt": "ready"}).AssertStatus(http.StatusForbidden)
}
