package bootstrap

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/storage"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func demoMessageResource(video bool) flint.Registration {
	definition := flint.Resource[models.DemoMessage]{
		Key: demoMessageKey, Title: "Demo messages", DirectView: true, SoftDelete: true, BulkTrash: true,
		Navigation:  resource.Navigation{Icon: documentIcon},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []resource.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("subject", "Subject", fields.Editable(), fields.Required(), fields.Searchable()),
			fields.RichText("body", "Message", fields.Editable(), fields.Required(),
				fields.WithRichTextPreset(resource.RichTextArticle),
				fields.WithRichTextImages(demoMessageImages),
				fields.WithRichTextAttachmentResource(resource.RichTextAttachmentUpload{
					Resource: demoAttachmentKey, ParentField: attachmentPostField, FileField: "file",
					IDPrefix: "attachment-", BackgroundCreate: true,
				})),
			fields.HTML("html_annotation", "HTML annotation", fields.Editable(), fields.HideOnIndex(), fields.HideOnDetail()),
		},
	}
	if video {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("video", "Message video", demoVideoProfile, fields.Column("video_key")),
		)
	}
	return flint.Model(definition.WithOptions(flint.ModelOptions[models.DemoMessage]{
		Scope:          demoCatalogScope[models.DemoMessage],
		Authorize:      demoMessagePermission,
		ValidateCreate: validateDemoMessage,
		ValidateUpdate: validateDemoMessage,
	}))
}

func validateDemoMessage(_ context.Context, row models.DemoMessage) (validation.Errors, error) {
	const maxHTMLBytes = 128 << 10
	var invalid validation.Errors
	if row.HTMLAnnotation != nil && len(*row.HTMLAnnotation) > maxHTMLBytes {
		invalid.Add("html_annotation", "The HTML annotation must not exceed 128 KiB (131072 UTF-8 bytes).")
	}
	return invalid, nil
}

func demoMessagePermission(ctx context.Context, operation resource.Operation, _ *models.DemoMessage) error {
	if _, ok := flint.PrincipalFrom(ctx); ok &&
		(operation == resource.List || operation == resource.Create || operation == resource.Update ||
			operation == resource.Delete || operation == resource.Restore) {
		return nil // Built-in Flint Access also checks each resource permission.
	}
	return resource.ErrForbidden
}

func demoMessageImages(ctx context.Context, target resource.UploadTarget) ([]resource.RichTextImage, error) {
	id, err := strconv.ParseInt(target.RecordID, 10, 64)
	if err != nil || id < 1 {
		return nil, resource.ErrNotFound
	}
	disk := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk)
	var items []resource.RichTextImage
	for _, image := range []struct{ name, label string }{
		{"landscape", "Coastal landscape"}, {"details", "Coastal details"},
	} {
		key := seeders.DemoMessageMediaPath(id, image.name+".png")
		exists, err := disk.Exists(ctx, key)
		if err != nil {
			return nil, err
		}
		if exists {
			items = append(items, resource.RichTextImage{
				ID: fmt.Sprintf("%d-%s", id, image.name), Label: image.label, Disk: seeders.DemoMessageMediaDisk, Key: key,
			})
		}
	}
	return items, nil
}

func demoAttachmentImageID(id int64) string { return "attachment-" + strconv.FormatInt(id, 10) }
