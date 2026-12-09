package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func demoMessageResource(video bool, attachments demoAttachmentAccess) flint.Registration {
	definition := flint.Resource[models.DemoMessage]{
		Key: demoMessageKey, Title: "Demo messages", SoftDelete: true, BulkTrash: true,
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []resource.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("subject", "Subject", fields.Editable(), fields.Required(), fields.Searchable()),
			fields.RichText("body", "Message", fields.Editable(), fields.Required(),
				fields.WithRichTextPreset(resource.RichTextArticle), fields.WithRichTextImages(attachments.messageImages),
				fields.WithRichTextMediaLookup(attachments.messageMediaLookup)),
		},
	}
	if video {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("video", "Message video", demoVideoProfile, fields.Column("video_key")),
		)
	}
	return flint.Model(definition, flint.ModelOptions[models.DemoMessage]{
		Scope:     demoCatalogScope[models.DemoMessage],
		Authorize: demoMessagePermission,
	})
}

func demoMessagePermission(ctx context.Context, operation resource.Operation, _ *models.DemoMessage) error {
	if _, ok := flint.PrincipalFrom(ctx); ok &&
		(operation == resource.List || operation == resource.Create || operation == resource.Update ||
			operation == resource.Delete || operation == resource.Restore) {
		return nil // Built-in Flint Access also checks each resource permission.
	}
	return resource.ErrForbidden
}

func (a demoAttachmentAccess) messageImages(ctx context.Context, target resource.UploadTarget) ([]resource.RichTextImage, error) {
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
	if err := a.checkDemoResource(ctx, demoAttachmentKey, resource.List); err != nil {
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
			return items, nil
		}
		return nil, err
	}
	images, err := attachedMessageImages(ctx, id, resource.MaxRichTextImages-len(items))
	return append(items, images...), err
}

func attachedMessageImages(ctx context.Context, postID int64, maxItems int) ([]resource.RichTextImage, error) {
	query := demoAttachmentScope(ctx, model.Query[models.DemoMessageAttachment]()).WhereEq("post_id", postID).
		WhereGroup(func(q *model.Builder[models.DemoMessageAttachment]) *model.Builder[models.DemoMessageAttachment] {
			return q.WhereLike("file_key", "%.png", true).OrWhereLike("file_key", "%.jpg", true).
				OrWhereLike("file_key", "%.jpeg", true).OrWhereLike("file_key", "%.webp", true).
				OrWhereLike("file_key", "%.mp4", true).OrWhereLike("file_key", "%.webm", true)
		}).OrderByDesc("id").Limit(maxItems)
	rows, err := query.Get(db.Writer(ctx))
	if err != nil {
		return nil, err
	}
	images := make([]resource.RichTextImage, 0, len(rows))
	for _, row := range rows {
		if media, ok := messageAttachmentMedia(row); ok {
			images = append(images, media)
		}
	}
	return images, nil
}

func (a demoAttachmentAccess) messageMediaLookup(
	ctx context.Context, target resource.UploadTarget, key string,
) (resource.RichTextImage, error) {
	var zero resource.RichTextImage
	id, attached := strings.CutPrefix(key, "attachment-")
	if !attached || positiveAttachmentPost(id) == "" || positiveAttachmentPost(target.RecordID) == "" {
		return zero, resource.ErrNotFound
	}
	if err := a.checkDemoResource(ctx, demoAttachmentKey, resource.List); err != nil {
		return zero, err
	}
	row, err := demoAttachmentScope(ctx, model.Query[models.DemoMessageAttachment]()).
		WhereEq("post_id", target.RecordID).Find(db.Writer(ctx), id)
	if db.IsNotFound(err) {
		return zero, resource.ErrNotFound
	}
	if err != nil {
		return zero, err
	}
	if media, ok := messageAttachmentMedia(row); ok {
		return media, nil
	}
	return zero, resource.ErrNotFound
}

func messageAttachmentMedia(row models.DemoMessageAttachment) (resource.RichTextImage, bool) {
	mediaType := attachmentInlineMIME(row.FileKey)
	if mediaType == "" {
		return resource.RichTextImage{}, false
	}
	var kind resource.RichTextMediaKind
	if strings.HasPrefix(mediaType, "video/") {
		kind = resource.RichTextVideo
	}
	return resource.RichTextImage{
		ID: demoAttachmentImageID(row.ID), Label: demoAttachmentImageLabel(row.Label),
		Disk: seeders.DemoMessageMediaDisk, Key: row.FileKey, Kind: kind,
	}, true
}

func demoAttachmentImageID(id int64) string { return "attachment-" + strconv.FormatInt(id, 10) }

func demoAttachmentImageLabel(label string) string {
	label = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, label))
	if label == "" {
		return "Image attachment"
	}
	for len(label) > 256 {
		_, size := utf8.DecodeLastRuneInString(label)
		label = label[:len(label)-size]
	}
	return label
}
