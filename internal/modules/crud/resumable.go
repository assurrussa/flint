package crud

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type resumableField struct {
	upload  *resource.Upload
	gallery laravelmodel.GalleryResource
	inline  bool
}

func resumableSettings(
	resources map[string]laravelmodel.Compiled, store laravelmodel.Compiled, field resource.Field,
) resumableField {
	// A gallery owns the slot even when its attachment field has TUS disabled.
	if gallery, ok := store.(laravelmodel.GalleryResource); ok && field.Gallery != nil {
		return resumableField{upload: gallery.GalleryTUS(field.Key), gallery: gallery}
	}
	if video := RichTextVideoSettings(resources, store, field); video != nil {
		return resumableField{upload: video, inline: true}
	}
	if !field.Update || field.Upload == nil || field.Upload.Mode != resource.TUS {
		return resumableField{}
	}
	settings := *field.Upload
	settings.MediaTypes = slices.Clone(settings.MediaTypes)
	return resumableField{upload: &settings}
}

// ResumableUploadFields describes configured slots without looking up a record.
func ResumableUploadFields(resources map[string]laravelmodel.Compiled) []resource.ResumableUploadField {
	var fields []resource.ResumableUploadField
	for key, store := range resources {
		for _, field := range store.Definition().Fields {
			slot := resumableSettings(resources, store, field)
			if slot.upload != nil {
				fields = append(fields, resource.ResumableUploadField{
					Resource: key, Field: field.Key, Settings: *slot.upload, Inline: slot.inline,
				})
			}
		}
	}
	return fields
}

// AuthorizeResumableUpload rechecks the selected record and any attachment policy.
func AuthorizeResumableUpload(
	ctx context.Context, resources map[string]laravelmodel.Compiled, target resource.UploadTarget,
) (resource.Upload, error) {
	store := resources[target.Resource]
	if store == nil || target.RecordID == "" {
		return resource.Upload{}, resource.ErrNotFound
	}
	for _, field := range store.Definition().Fields {
		if field.Key != target.Field {
			continue
		}
		slot := resumableSettings(resources, store, field)
		if slot.upload == nil {
			break
		}
		var err error
		switch {
		case slot.gallery != nil:
			err = slot.gallery.AuthorizeGalleryTUS(ctx, target.RecordID, field.Key)
		case slot.inline:
			err = AuthorizeRichTextVideo(db.Writer(ctx), resources, target, field)
		default:
			media, ok := store.(laravelmodel.MediaResource)
			if !ok {
				return resource.Upload{}, resource.ErrNotFound
			}
			writeCtx := db.From(ctx).Writer().Context(ctx)
			err = media.AuthorizeEditRow(writeCtx, target.RecordID)
			if err == nil {
				if scoped, ok := store.(laravelmodel.FieldScoped); ok && scoped.HasFieldPolicy() {
					err = scoped.AuthorizeFieldAccess(writeCtx, target.RecordID, field.Key, resource.Update)
				}
			}
		}
		if err != nil {
			return resource.Upload{}, err
		}
		return *slot.upload, nil
	}
	return resource.Upload{}, resource.ErrNotFound
}
