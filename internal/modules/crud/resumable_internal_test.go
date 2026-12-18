package crud

import (
	"errors"
	"reflect"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type gallerySlot struct {
	attachmentProjectionResource
	laravelmodel.GalleryResource
	settings *resource.Upload
}

func (g gallerySlot) GalleryTUS(string) *resource.Upload { return g.settings }

func TestResumableSettingsPriority(t *testing.T) {
	// Deliberately overlap capabilities to pin down the order of selection.
	field := resource.Field{
		Key: "body", Read: true, Update: true,
		Gallery: &resource.GalleryUpload{},
		RichTextUpload: &resource.RichTextAttachmentUpload{
			Resource: "attachments", ParentField: "post", FileField: "file", IDPrefix: "attachment-",
		},
		Upload: &resource.Upload{Mode: resource.TUS, Directory: "ordinary"},
	}
	source := gallerySlot{
		attachmentProjectionResource: attachmentProjectionResource{model: reflect.TypeFor[struct{ Title string }]()},
		settings:                     &resource.Upload{Mode: resource.TUS, Directory: "gallery"},
	}
	resources := map[string]laravelmodel.Compiled{
		"attachments": attachmentProjectionResource{relation: source.model, denyCreate: true, fields: []resource.Field{{
			Key: "file", Create: true, Upload: &resource.Upload{
				Mode: resource.Multipart, Directory: "inline", InlineVideo: projectionVideoProvider{},
			},
		}}},
	}
	if slot := resumableSettings(resources, source, field); slot.upload != source.settings || slot.inline {
		t.Fatalf("expected gallery: %+v", slot)
	}
	source.settings = nil
	if slot := resumableSettings(resources, source, field); slot.upload != nil {
		t.Fatalf("disabled gallery fell through: %+v", slot)
	}
	field.Gallery = nil
	slot := resumableSettings(resources, source, field)
	if !slot.inline || slot.upload == nil || slot.upload.Directory != "inline" {
		t.Fatalf("expected inline: %+v", slot)
	}
	// The ordinary file would be editable, but creating the inline attachment is forbidden.
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	source.fields = []resource.Field{field}
	resources["posts"] = source
	target := resource.UploadTarget{Resource: "posts", RecordID: "1", Field: "body"}
	if _, err := AuthorizeResumableUpload(writer.Context(t.Context()), resources, target); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("ignored attachment create policy: %v", err)
	}
	field.RichTextUpload = nil
	slot = resumableSettings(resources, source, field)
	if slot.inline || slot.upload == nil || slot.upload.Directory != "ordinary" {
		t.Fatalf("expected ordinary TUS: %+v", slot)
	}
	field.Update = false
	if slot := resumableSettings(resources, source, field); slot.upload != nil {
		t.Fatalf("read-only declaration: %+v", slot)
	}
}

func TestResumableSlotWithoutRowAuthorization(t *testing.T) {
	// Hide the underlying model's media capability.
	store := struct{ laravelmodel.Compiled }{attachmentProjectionResource{fields: []resource.Field{
		{Key: "file", Update: true, Upload: &resource.Upload{Mode: resource.TUS}},
		{Key: "title", Update: true},
	}}}
	resources := map[string]laravelmodel.Compiled{"posts": store}
	for _, target := range []resource.UploadTarget{
		{Resource: "posts", RecordID: "1", Field: "file"},
		{Resource: "posts", RecordID: "1", Field: "title"},
		{Resource: "missing", RecordID: "1", Field: "file"},
	} {
		if _, err := AuthorizeResumableUpload(t.Context(), resources, target); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("admission for %+v: %v", target, err)
		}
	}
}
