//go:build !flintfast

package laravelmodel_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type galleryProduct struct {
	ID       int64  `db:"id,pk"`
	Name     string `db:"name"`
	Revision int64  `db:"revision"`
}

func (galleryProduct) TableName() string { return "gallery_products" }

type galleryPhoto struct {
	ID        int64           `db:"id,pk"`
	ProductID int64           `db:"product_id"`
	Label     string          `db:"label"`
	FileKey   string          `db:"file_key"`
	SortOrder int64           `db:"sort_order"`
	IsCover   bool            `db:"is_cover"`
	Revision  int64           `db:"revision"`
	Product   *galleryProduct `model:"belongs_to,foreign_key=product_id"`
}

func (galleryPhoto) TableName() string { return "gallery_photos" }

type (
	galleryScopeKey     struct{}
	galleryRestrictions struct {
		parent, photo                      *db.DB
		partial, denyDelete, modifySibling bool
		hideRow, moveSibling, denyUpdate   bool
		written                            func(context.Context, resource.Operation, int64) error
	}
)

func galleryProductScope(c context.Context, q *model.Builder[galleryProduct]) *model.Builder[galleryProduct] {
	restriction, _ := c.Value(galleryScopeKey{}).(galleryRestrictions)
	if restriction.parent != nil {
		return q.On(restriction.parent)
	}
	return q.WhereGt("id", int64(0))
}

func galleryPhotoScope(c context.Context, q *model.Builder[galleryPhoto]) *model.Builder[galleryPhoto] {
	restriction, _ := c.Value(galleryScopeKey{}).(galleryRestrictions)
	if restriction.photo != nil {
		return q.On(restriction.photo)
	}
	if restriction.partial {
		return q.WhereEq("id", int64(11))
	}
	return q.WhereGt("id", int64(0))
}

func deleteGalleryPhoto(c context.Context, photo *galleryPhoto) error {
	restriction, _ := c.Value(galleryScopeKey{}).(galleryRestrictions)
	if restriction.denyDelete {
		return resource.ErrForbidden
	}
	if restriction.modifySibling {
		if _, err := db.Exec(c, "UPDATE gallery_photos SET revision = revision + 1 WHERE id = 10"); err != nil {
			return err
		}
	}
	if restriction.moveSibling && photo.ID == 10 {
		if _, err := db.Exec(c, "UPDATE gallery_photos SET product_id = 2 WHERE id = 11"); err != nil {
			return err
		}
	}
	return model.Delete(c, photo)
}

func afterGalleryWrite(c context.Context, op resource.Operation, id int64) error {
	restriction, _ := c.Value(galleryScopeKey{}).(galleryRestrictions)
	if restriction.written != nil {
		return restriction.written(c, op, id)
	}
	return nil
}

func checkGalleryBindingErrors(
	t *testing.T, app *db.DB, compileParent func(*db.DB) laravelmodel.Compiled, compiledPhotos laravelmodel.Compiled,
) {
	t.Helper()
	for _, other := range []*db.DB{nil, app} {
		err := laravelmodel.BindGalleries(map[string]laravelmodel.Compiled{
			"gallery-products": compileParent(other), "gallery-photos": compiledPhotos,
		})
		if err == nil || !strings.Contains(err.Error(), "same database pool") {
			t.Fatalf("pool mismatch: %v", err)
		}
	}
	if err := laravelmodel.BindGalleries(map[string]laravelmodel.Compiled{"gallery-photos": compiledPhotos}); err == nil {
		t.Fatal("accepted unrelated upload")
	}
}

func setupGalleryTestStore(
	t *testing.T, business *db.DB, allowDelete bool, providers ...resource.ResumableUpload,
) (context.Context, laravelmodel.GalleryResource, *storage.Disk) {
	t.Helper()
	tmp := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{
		"APP_BASE_PATH": tmp,
		"APP_KEY":       crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":  "sqlite:" + filepath.Join(tmp, "gallery.sqlite"),
	}))
	ctx := panel.WithPrincipal(client.Context(), panel.Principal{Namespace: "staff", Subject: "editor-1"})

	app := ctx
	if business != nil {
		ctx = business.Context(ctx)
	}
	checkApp := func(c context.Context) error {
		if db.From(c).Pool() != db.From(app).Pool() {
			return errors.New("policy lost application pool")
		}
		return nil
	}
	disk := seedGalleryRows(t, ctx)

	compileParent := func(connection *db.DB) laravelmodel.Compiled {
		compiledProd, err := laravelmodel.Compile(resource.Definition[galleryProduct]{
			Key:         "gallery-products",
			Title:       "Products",
			Concurrency: resource.Concurrency{RevisionColumn: "revision"},
			Fields: []resource.Field{
				fields.Text("name", "Name", fields.Editable(), fields.Required()),
				fields.Gallery("gallery", "Photos", resource.GalleryUpload{
					Resource:    "gallery-photos",
					ParentField: "product",
					FileField:   "file",
					SortColumn:  "sort_order",
					CoverColumn: "is_cover",
					MaxItems:    10,
				}, fields.Editable()),
			},
		}, laravelmodel.Options[galleryProduct]{
			Connection: connection, Scope: galleryProductScope,
			Authorize: func(c context.Context, _ resource.Operation, _ *galleryProduct) error { return checkApp(c) },
			History:   laravelmodel.History[galleryProduct]().Fields("name").TrackActions(),
			AfterWrite: func(c context.Context, op resource.Operation, p galleryProduct) error {
				return afterGalleryWrite(c, op, p.ID)
			},
		})
		if err != nil {
			t.Fatalf("Compile product: %v", err)
		}
		return compiledProd
	}
	compiledProd := compileParent(business)
	var remove func(context.Context, *galleryPhoto) error
	if allowDelete {
		remove = deleteGalleryPhoto
	}
	upload := resource.Upload{
		Mode: resource.Multipart, Disk: "local", Directory: "product-photos",
		FilenameField: "label", MediaTypes: []string{"image/png", "image/jpeg"}, MaxBytes: 2 << 20,
	}
	if len(providers) != 0 {
		upload.Mode, upload.Resumable, upload.FilenameField = resource.TUS, providers[0], ""
	}
	compiledPhotos, err := laravelmodel.Compile(resource.Definition[galleryPhoto]{
		Key:         "gallery-photos",
		Title:       "Product photos",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("label", "Label", fields.Editable()),
			fields.Integer("sort_order", "Position"),
			fields.Boolean("is_cover", "Cover"),
			fields.File("file", "File", upload, fields.Column("file_key")),
		},
	}, laravelmodel.Options[galleryPhoto]{
		Connection: business, Scope: galleryPhotoScope, Delete: remove,
		Authorize: func(c context.Context, op resource.Operation, row *galleryPhoto) error {
			p, _ := c.Value(galleryScopeKey{}).(galleryRestrictions)
			if row != nil && row.ID == 10 && (op == resource.List && p.hideRow || op == resource.Update && p.denyUpdate) {
				return resource.ErrForbidden
			}
			return checkApp(c)
		},
		History: laravelmodel.History[galleryPhoto]().Fields("label", "sort_order", "is_cover").TrackActions().TransactionalWriters(),
		AfterWrite: func(c context.Context, op resource.Operation, p galleryPhoto) error {
			return afterGalleryWrite(c, op, p.ID)
		},
		Relations: []laravelmodel.Relation[galleryPhoto]{
			laravelmodel.BelongsTo[galleryPhoto, galleryProduct](
				"product", "Product", "product", galleryProductScope, func(p galleryProduct) string { return p.Name },
				fields.Editable(), fields.Required(),
			),
		},
	})
	if err != nil {
		t.Fatalf("Compile photos: %v", err)
	}
	if business != nil {
		checkGalleryBindingErrors(t, db.From(app), compileParent, compiledPhotos)
	}
	if err := laravelmodel.BindGalleries(map[string]laravelmodel.Compiled{
		"gallery-products": compiledProd,
		"gallery-photos":   compiledPhotos,
	}); err != nil {
		t.Fatalf("BindGalleries: %v", err)
	}
	gal, ok := compiledProd.(laravelmodel.GalleryResource)
	if !ok {
		t.Fatal("compiled product does not implement GalleryResource")
	}
	if business != nil {
		install, remove := galleryFailure(db.From(ctx).Dialect())
		if _, err := db.Exec(ctx, install); err != nil {
			t.Fatal(err)
		}
		_, err = gal.SaveGallery(app, "1", "gallery", resource.GallerySaveInput{
			Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
		})
		if err == nil || !strings.Contains(err.Error(), "rollback") {
			t.Fatalf("rollback: %v", err)
		}
		if _, err = db.Exec(ctx, remove); err != nil {
			t.Fatal(err)
		}
	}
	return app, gal, disk
}

func TestGalleryTrackedUploadRequiresSharedWriter(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "isolated.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	// This provider must never be reached from a different transaction.
	provider := struct {
		resource.ResumableUpload
		resource.UploadReplacementTracking
	}{}
	ctx, gal, _ := setupGalleryTestStore(t, conn, false, provider)
	state, err := gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.CanUpload || !state.CanSave || len(state.Items) != 2 {
		t.Fatalf("expected editable gallery without tracked uploads: %+v %v", state, err)
	}
	if err := gal.AuthorizeGalleryTUS(ctx, "1", "gallery"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("transport admission on a different pool: %v", err)
	}
	if _, err := gal.StageGalleryTUS(ctx, "1", "gallery", "original"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("status request on a different pool: %v", err)
	}
	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource: "gallery-products", ParentID: "1", Field: "gallery", Disk: "local", TUSReceipt: "original",
		ObjectKey: "product-photos/c.png", Label: "C", MIME: "image/png", Size: 14,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, err = gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "10", Revision: "1"}, {ID: "11", Revision: "1"}, {UploadReceipt: token}},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("accepted tracked original on a different pool: %v", err)
	}
}

func TestGalleryMultipartRequiresCompleteSetBeforeStoringBytes(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "business.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, gal, disk := setupGalleryTestStore(t, conn, true)
	fileCount := func() int {
		total := 0
		for _, err := range disk.Files(ctx, "product-photos") {
			if err != nil {
				t.Fatal(err)
			}
			total++
		}
		return total
	}
	before := fileCount()
	client := webtest.New(t, &web.Kernel{Handler: func(r *web.Request) *web.Response {
		var form struct {
			File *web.Upload `json:"file"`
		}
		if err := r.BindInto(&form); err != nil {
			return web.Fail(err)
		}
		for _, restriction := range []galleryRestrictions{{hideRow: true}, {partial: true}} {
			limited := context.WithValue(ctx, galleryScopeKey{}, restriction)
			staged, err := gal.StageGalleryFile(limited, "1", "gallery", form.File)
			if !errors.Is(err, resource.ErrForbidden) || staged.Receipt != "" {
				t.Errorf("staged upload for a partial gallery: %v", err)
			}
		}
		if fileCount() != before {
			t.Error("denied uploads wrote private files")
		}
		staged, err := gal.StageGalleryFile(ctx, "1", "gallery", form.File)
		if err != nil || staged.Receipt == "" {
			t.Errorf("staging in a complete gallery: %v", err)
		}
		return web.Text("ok")
	}})
	client.Upload("/", nil, webtest.File{
		Field: "file", Name: "new.png", Content: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01"),
	}).AssertOK()
	if fileCount() != before+1 {
		t.Fatal("expected exactly one staged file")
	}
}

type galleryUploadProbe struct {
	resource.ResumableUpload
	resolved int
}

func (p *galleryUploadProbe) Resolve(context.Context, resource.UploadTarget, string) (resource.CompletedUpload, error) {
	p.resolved++
	return resource.CompletedUpload{}, resource.ErrUploadPending
}

func TestGalleryTUSRechecksVisibilityBeforeAdmissionAndResolution(t *testing.T) {
	t.Parallel()
	provider := &galleryUploadProbe{}
	ctx, gal, _ := setupGalleryTestStore(t, nil, true, provider)
	if err := gal.AuthorizeGalleryTUS(ctx, "1", "gallery"); err != nil {
		t.Fatal(err)
	}
	deny := func(limited context.Context) {
		t.Helper()
		if err := gal.AuthorizeGalleryTUS(limited, "1", "gallery"); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("partial gallery admitted TUS upload: %v", err)
		}
		if _, err := gal.StageGalleryTUS(limited, "1", "gallery", "pending"); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("partial gallery accepted TUS receipt: %v", err)
		}
	}
	deny(context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{hideRow: true}))
	deny(context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{partial: true}))
	rollback := errors.New("rollback invalid key")
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := db.Exec(tx, "UPDATE gallery_photos SET file_key = '' WHERE id = 10"); err != nil {
			return err
		}
		deny(tx)
		return rollback
	})
	if !errors.Is(err, rollback) || provider.resolved != 0 {
		t.Fatalf("expected rollback and no provider calls, got %v and %d", err, provider.resolved)
	}
	_, err = gal.StageGalleryTUS(ctx, "1", "gallery", "pending")
	if !errors.Is(err, resource.ErrUploadPending) || provider.resolved != 1 {
		t.Fatalf("authorized resolution after rollback: %v, calls %d", err, provider.resolved)
	}
}

func TestGalleryWriteRequiresCompleteSetAndDeletePolicy(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "isolated.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, gal, _ := setupGalleryTestStore(t, conn, false)
	state, err := gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.CanDelete {
		t.Fatalf("delete not configured: %+v %v", state, err)
	}
	input := resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}},
		Removed: []resource.RevisionedID{{ID: "10", Revision: "1"}},
	}
	if _, err := gal.SaveGallery(ctx, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("delete: %v", err)
	}
	other, gallery, _ := setupGalleryTestStore(t, nil, true)
	deny := context.WithValue(other, galleryScopeKey{}, galleryRestrictions{denyDelete: true})
	if _, err := gallery.SaveGallery(deny, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("delete callback: %v", err)
	}
	idx := 0
	input.Removed = nil
	input.CoverIndex = &idx
	limited := context.WithValue(other, galleryScopeKey{}, galleryRestrictions{partial: true})
	if _, err := gallery.SaveGallery(limited, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("partial edit: %v", err)
	}
	for _, scope := range []galleryRestrictions{{parent: conn}, {photo: conn}} {
		cross := context.WithValue(other, galleryScopeKey{}, scope)
		if _, err := gallery.LoadGallery(cross, "1", "gallery"); err == nil {
			t.Fatal("mixed pools on load")
		}
		if _, err := gallery.GalleryItemFile(cross, "1", "gallery", "10"); err == nil {
			t.Fatal("mixed pools on download")
		}
	}
}

func TestGalleryRequiresIndividualAccessAndCurrentMembership(t *testing.T) {
	t.Parallel()
	ctx, gal, _ := setupGalleryTestStore(t, nil, true)
	input := resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
	}
	limited := context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{hideRow: true})
	state, err := gal.LoadGallery(limited, "1", "gallery")
	if err != nil || state.CanSave || state.CanUpload || state.CanDelete || len(state.Items) != 1 {
		t.Fatalf("partial list: %+v %v", state, err)
	}
	if _, err = gal.SaveGallery(limited, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("hidden attachment reordered: %v", err)
	}
	locked := context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{denyUpdate: true})
	if _, err = gal.SaveGallery(locked, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("read-only attachment reordered: %v", err)
	}
	move := context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{moveSibling: true})
	input.Items = nil
	input.Removed = []resource.RevisionedID{{ID: "10", Revision: "1"}, {ID: "11", Revision: "1"}}
	var conflict *resource.ConflictError
	if _, err = gal.SaveGallery(move, "1", "gallery", input); !errors.As(err, &conflict) {
		t.Fatalf("reparented attachment removed: %v", err)
	}
	state, err = gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.Revision != "1" || len(state.Items) != 2 || state.Items[0].ID != "10" {
		t.Fatalf("partial write: %+v %v", state, err)
	}
}

func TestGalleryCannotRemoveItemHiddenByInvalidFileKey(t *testing.T) {
	t.Parallel()
	ctx, gal, _ := setupGalleryTestStore(t, nil, true)
	if _, err := db.Exec(ctx, "UPDATE gallery_photos SET file_key = '' WHERE id = 10"); err != nil {
		t.Fatal(err)
	}
	state, err := gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.CanSave || len(state.Items) != 1 || state.Items[0].ID != "11" {
		t.Fatalf("partial gallery: %+v %v", state, err)
	}
	_, err = gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}},
		Removed: []resource.RevisionedID{{ID: "10", Revision: "1"}},
	})
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("removed hidden attachment: %v", err)
	}
}

func TestGalleryLifecycleSharesBusinessTransaction(t *testing.T) {
	t.Parallel()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "catalog.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	app, gal, _ := setupGalleryTestStore(t, conn, true)
	business, journal := journalFixture(t, conn.Context(app))
	ctx := db.From(app).Context(business)
	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource: "gallery-products", ParentID: "1", Field: "gallery", Disk: "local",
		ObjectKey: "product-photos/c.png", Label: "C", MIME: "image/png", Size: 14,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	input := resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {UploadReceipt: token}},
		Removed: []resource.RevisionedID{{ID: "10", Revision: "1"}},
	}
	fail := true
	calls := make(map[resource.Operation]int)
	ctx = context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{
		written: func(tx context.Context, op resource.Operation, id int64) error {
			if !db.InTransaction(tx) || db.From(tx).Pool() != conn.Pool() {
				t.Fatal("hook ran outside the business transaction")
			}
			calls[op]++
			if id == 1 && op == resource.Update && fail {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	if _, err = gal.SaveGallery(ctx, "1", "gallery", input); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("failed parent hook: %v", err)
	}
	historyEvents(t, business, journal, 0)
	clear(calls)
	fail = false
	if _, err = gal.SaveGallery(ctx, "1", "gallery", input); err != nil {
		t.Fatal(err)
	}
	if calls[resource.Update] != 2 || calls[resource.Create] != 1 || calls[resource.Delete] != 1 {
		t.Fatalf("incorrect hook calls: %v", calls)
	}
	events := historyEvents(t, business, journal, 4)
	if events[0].Resource != "gallery-products" || events[0].Kind != audit.Updated || events[0].Revision != "2" ||
		events[1].Kind != audit.Created || events[2].Kind != audit.Updated || events[2].RecordID != "11" ||
		events[3].Kind != audit.Deleted || events[2].Before["sort_order"] == events[2].After["sort_order"] {
		t.Fatalf("unexpected gallery events: %+v", events)
	}
}

func TestGalleryDeleteHookCannotOverwriteAnotherPhoto(t *testing.T) {
	t.Parallel()
	ctx, gal, _ := setupGalleryTestStore(t, nil, true)
	ctx = context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{modifySibling: true})
	first := 0
	_, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "10", Revision: "1"}},
		Removed: []resource.RevisionedID{{ID: "11", Revision: "1"}}, CoverIndex: &first,
	})
	if _, ok := errors.AsType[*resource.ConflictError](err); !ok {
		t.Fatalf("expected revision conflict, got %v", err)
	}
	state, err := gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.Revision != "1" || len(state.Items) != 2 || state.Items[0].Revision != "1" {
		t.Fatalf("partial change from rejected gallery write: %+v %v", state, err)
	}
}

func TestGalleryDeleteHookCannotReplaceASiblingFile(t *testing.T) {
	t.Parallel()
	for _, removeBoth := range []bool{false, true} {
		ctx, gal, _ := setupGalleryTestStore(t, nil, true)
		ctx = context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{
			written: func(tx context.Context, op resource.Operation, id int64) error {
				if op != resource.Delete || id != 11 {
					return nil
				}
				_, err := db.Table("gallery_photos").WhereEq("id", 10).Update(tx, db.Values{"file_key": "product-photos/c.png"})
				return err
			},
		})
		input := resource.GallerySaveInput{Revision: "1", Removed: []resource.RevisionedID{{ID: "11", Revision: "1"}}}
		if removeBoth {
			input.Removed = append(input.Removed, resource.RevisionedID{ID: "10", Revision: "1"})
		} else {
			input.Items = []resource.GalleryItemInput{{ID: "10", Revision: "1"}}
			input.CoverIndex = new(0)
		}
		_, err := gal.SaveGallery(ctx, "1", "gallery", input)
		if _, ok := errors.AsType[*resource.ConflictError](err); !ok {
			t.Fatalf("remove both %t: expected a file conflict, got %v", removeBoth, err)
		}
		file, err := gal.GalleryItemFile(ctx, "1", "gallery", "10")
		if err != nil || file.Key != "product-photos/a.png" {
			t.Fatalf("original file was not restored: %+v %v", file, err)
		}
	}
}

func TestGalleryUpdateHookCannotOverwriteNextPhoto(t *testing.T) {
	for _, change := range []struct {
		column string
		value  any
	}{
		{"revision", 5},
		{"product_id", 2},
		{"sort_order", 8},
		{"is_cover", false},
		{"file_key", "product-photos/c.png"},
	} {
		t.Run(change.column, func(t *testing.T) {
			ctx, gal, _ := setupGalleryTestStore(t, nil, true)
			before, err := gal.LoadGallery(ctx, "1", "gallery")
			if err != nil {
				t.Fatal(err)
			}
			var written []int64
			ctx = context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{
				written: func(tx context.Context, op resource.Operation, id int64) error {
					written = append(written, id)
					if op != resource.Update || id != 11 {
						return nil
					}
					_, err := db.Table("gallery_photos").WhereEq("id", 10).Update(tx, db.Values{change.column: change.value})
					return err
				},
			})
			_, err = gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
				Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
			})
			if _, ok := errors.AsType[*resource.ConflictError](err); !ok || !slices.Equal(written, []int64{11}) {
				t.Fatalf("expected conflict before writing photo 10, writes %v, got %v", written, err)
			}
			after, err := gal.LoadGallery(ctx, "1", "gallery")
			if err != nil || after.Revision != before.Revision || !slices.Equal(after.Items, before.Items) {
				t.Fatalf("rejected reorder did not roll back: %+v %v", after, err)
			}
		})
	}
}

func TestGalleryHookCannotSwapAnEarlierPhotoWithAnIdenticalLabelAndMIME(t *testing.T) {
	t.Parallel()
	ctx, gal, _ := setupGalleryTestStore(t, nil, true)
	ctx = context.WithValue(ctx, galleryScopeKey{}, galleryRestrictions{
		written: func(tx context.Context, op resource.Operation, id int64) error {
			if op != resource.Update || id != 10 {
				return nil
			}
			_, err := db.Table("gallery_photos").WhereEq("id", 11).Update(tx, db.Values{"file_key": "product-photos/c.png"})
			return err
		},
	})
	_, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
	})
	if _, ok := errors.AsType[*resource.ConflictError](err); !ok {
		t.Fatalf("expected conflict after changing the file behind photo 11, got %v", err)
	}
	file, err := gal.GalleryItemFile(ctx, "1", "gallery", "11")
	if err != nil || file.Key != "product-photos/b.png" {
		t.Fatalf("original object was not restored: %+v %v", file, err)
	}
}

func TestGalleryReorderSkipsOccupiedTemporaryPositions(t *testing.T) {
	t.Parallel()
	ctx, gal, _ := setupGalleryTestStore(t, nil, true)
	if _, err := db.Exec(ctx, "UPDATE gallery_photos SET sort_order=1004 WHERE id=11"); err != nil {
		t.Fatal(err)
	}
	third := galleryPhoto{ID: 12, ProductID: 1, SortOrder: 3, Revision: 1, FileKey: "product-photos/c.png", Label: "C"}
	if err := model.Create(ctx, &third); err != nil {
		t.Fatal(err)
	}
	first := 0
	state, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1", Items: []resource.GalleryItemInput{{ID: "10", Revision: "1"}, {ID: "11", Revision: "1"}},
		Removed: []resource.RevisionedID{{ID: "12", Revision: "1"}}, CoverIndex: &first,
	})
	if err != nil || len(state.Items) != 2 || state.Items[0].Position != 1 || state.Items[1].Position != 2 {
		t.Fatalf("reorder with sparse positions: %+v %v", state, err)
	}
}

func galleryFailure(dialect db.Dialect) (install, remove string) {
	if dialect == db.Postgres {
		return "ALTER TABLE gallery_products ADD CONSTRAINT rollback_test CHECK (revision = 1)",
			"ALTER TABLE gallery_products DROP CONSTRAINT rollback_test"
	}
	if dialect == db.MySQL {
		return "CREATE TRIGGER fail_save BEFORE UPDATE ON gallery_products FOR EACH ROW " +
				"SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'rollback'",
			"DROP TRIGGER fail_save"
	}
	return "CREATE TRIGGER fail_save BEFORE UPDATE ON gallery_products BEGIN SELECT RAISE(ABORT, 'rollback'); END",
		"DROP TRIGGER fail_save"
}

func TestGalleryReorderCoverConflictAndUniqueConstraint(t *testing.T) {
	t.Run("app", func(t *testing.T) { testGallerySave(t, nil) })
	t.Run("business", func(t *testing.T) {
		resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
			t.Helper()
			conn, err := db.Open(db.Config{URL: dsn}, driver)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			testGallerySave(t, conn)
		})
	})
}

func testGallerySave(t *testing.T, business *db.DB) {
	t.Helper()
	ctx, gal, disk := setupGalleryTestStore(t, business, true)
	if _, err := gal.GalleryItemFile(ctx, "1", "gallery", "10"); err != nil {
		t.Fatal(err)
	}
	state, err := gal.LoadGallery(ctx, "1", "gallery")
	if err != nil || state.Revision != "1" || len(state.Items) != 2 || !state.Items[0].Cover || state.Items[0].ID != "10" {
		t.Fatalf("LoadGallery: %+v, err=%v", state, err)
	}

	// 1. Staged receipt for C + swap B before A + set C as cover + remove A -> atomic under UNIQUE(product_id, sort_order)!
	receipt, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource:  "gallery-products",
		ParentID:  "1",
		Field:     "gallery",
		Disk:      "local",
		ObjectKey: "product-photos/c.png",
		Label:     "C",
		MIME:      "image/png",
		Size:      14,
	}, time.Now())
	if err != nil {
		t.Fatalf("Sign receipt: %v", err)
	}

	// Forged/tampered receipt must fail with ErrForbidden and leave DB untouched.
	if _, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1",
		Items: []resource.GalleryItemInput{
			{ID: "10", Revision: "1"},
			{ID: "11", Revision: "1"},
			{UploadReceipt: receipt + "tampered"},
		},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("tampered receipt want ErrForbidden, got %v", err)
	}

	// RolePreview blocks gallery writes while allowing read-only LoadGallery & GalleryItemFile.
	roCtx := accesscheck.Bind(ctx, treeReadOnlyDecision{})
	roState, err := gal.LoadGallery(roCtx, "1", "gallery")
	if err != nil || roState.CanSave || roState.CanUpload || len(roState.Items) != 2 {
		t.Fatalf("RolePreview LoadGallery: %+v, err=%v", roState, err)
	}
	if _, err := gal.SaveGallery(roCtx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1",
		Items:    []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("RolePreview SaveGallery want ErrForbidden, got %v", err)
	}

	// Valid save: reorder B to pos 1, attach C at pos 2 as cover, detach A (leaving A's bytes on disk!).
	coverIdx := 1
	saved, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1",
		Items: []resource.GalleryItemInput{
			{ID: "11", Revision: "1"},
			{UploadReceipt: receipt, Label: "Cover C"},
		},
		Removed:    []resource.RevisionedID{{ID: "10", Revision: "1"}},
		CoverIndex: &coverIdx,
	})
	if err != nil {
		t.Fatalf("SaveGallery: %v", err)
	}
	if saved.Revision != "2" || len(saved.Items) != 2 ||
		saved.Items[0].ID != "11" || saved.Items[0].Position != 1 || saved.Items[0].Cover ||
		saved.Items[1].Position != 2 || !saved.Items[1].Cover || saved.Items[1].Label != "Cover C" {
		t.Fatalf("unexpected saved gallery: %+v", saved)
	}
	// Detached file bytes on private disk MUST remain intact (host owns retention).
	if exists, err := disk.Exists(ctx, "product-photos/a.png"); err != nil || !exists {
		t.Fatalf("detached file bytes must remain on disk: exists=%v err=%v", exists, err)
	}

	// Stale revision from second concurrent editor returns ConflictError!
	_, err = gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "1",
		Items:    []resource.GalleryItemInput{{ID: "11", Revision: "1"}, {ID: "10", Revision: "1"}},
	})
	var conflict *resource.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("stale SaveGallery want ConflictError, got %v", err)
	}

	// Swap order of remaining two items (revision 2 -> 3) under UNIQUE(product_id, sort_order).
	coverZero := 0
	swapped, err := gal.SaveGallery(ctx, "1", "gallery", resource.GallerySaveInput{
		Revision: "2",
		Items: []resource.GalleryItemInput{
			{ID: saved.Items[1].ID, Revision: saved.Items[1].Revision},
			{ID: saved.Items[0].ID, Revision: saved.Items[0].Revision},
		},
		CoverIndex: &coverZero,
	})
	if err != nil || swapped.Revision != "3" || swapped.Items[0].ID != saved.Items[1].ID || !swapped.Items[0].Cover {
		t.Fatalf("swap under UNIQUE constraint failed: %+v, err=%v", swapped, err)
	}
}

func seedGalleryRows(t *testing.T, ctx context.Context) *storage.Disk {
	t.Helper()
	for _, stmt := range []string{
		`CREATE TABLE gallery_products (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE gallery_photos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id INTEGER NOT NULL,
			label TEXT NOT NULL,
			file_key TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			is_cover BOOLEAN NOT NULL DEFAULT FALSE,
			revision INTEGER NOT NULL DEFAULT 1,
			UNIQUE(product_id, sort_order)
		)`,
	} {
		switch db.From(ctx).Dialect() {
		case db.Postgres:
			stmt = strings.ReplaceAll(stmt, "INTEGER PRIMARY KEY AUTOINCREMENT", "SERIAL PRIMARY KEY")
		case db.SQLite:
		// The fixture uses SQLite syntax by default.
		case db.MySQL, db.MariaDB:
			stmt = strings.ReplaceAll(stmt, "AUTOINCREMENT", "AUTO_INCREMENT")
		}
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatalf("DDL: %v", err)
		}
	}

	prod := galleryProduct{ID: 1, Name: "Camera", Revision: 1}
	if err := model.Create(ctx, &prod); err != nil {
		t.Fatal(err)
	}
	disk := storage.From(ctx).Disk("local")
	for _, key := range []string{"product-photos/a.png", "product-photos/b.png", "product-photos/c.png"} {
		if err := disk.Put(ctx, key, []byte("fake-png-bytes")); err != nil {
			t.Fatalf("seed disk %s: %v", key, err)
		}
	}
	photos := []galleryPhoto{
		{ID: 10, ProductID: 1, Label: "A", FileKey: "product-photos/a.png", SortOrder: 1, IsCover: true, Revision: 1},
		{ID: 11, ProductID: 1, Label: "B", FileKey: "product-photos/b.png", SortOrder: 2, IsCover: false, Revision: 1},
	}
	for i := range photos {
		if err := model.Create(ctx, &photos[i]); err != nil {
			t.Fatal(err)
		}
	}

	return disk
}
