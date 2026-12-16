package laravelmodel_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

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
	return model.Delete(c, photo)
}

func setupGalleryTestStore(
	t *testing.T, business *db.DB, allowDelete bool,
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
	compiledPhotos, err := laravelmodel.Compile(resource.Definition[galleryPhoto]{
		Key:         "gallery-photos",
		Title:       "Product photos",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("label", "Label", fields.Editable()),
			fields.File("file", "File", resource.Upload{
				Mode:          resource.Multipart,
				Disk:          "local",
				Directory:     "product-photos",
				FilenameField: "label",
				MediaTypes:    []string{"image/png", "image/jpeg"},
				MaxBytes:      2 << 20,
			}, fields.Column("file_key"), fields.Editable()),
		},
	}, laravelmodel.Options[galleryPhoto]{
		Connection: business, Scope: galleryPhotoScope, Delete: remove,
		Authorize: func(c context.Context, _ resource.Operation, _ *galleryPhoto) error { return checkApp(c) },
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
		for _, other := range []*db.DB{nil, db.From(app)} {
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

func TestGalleryWriteRequiresCompleteSetAndDeletePolicy(t *testing.T) {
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

func TestGalleryDeleteHookCannotOverwriteAnotherPhoto(t *testing.T) {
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

func TestGalleryReorderSkipsOccupiedTemporaryPositions(t *testing.T) {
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
