package laravelmodel

import (
	"context"
	"errors"
	"strings"

	"github.com/assurrussa/flint/resource"
)

// BindRichTextAttachmentResource resolves the registered attachment once the catalogue is complete.
func (s *store[T]) BindRichTextAttachmentResource(field string, target Compiled) {
	mediaTarget, ok := target.(MediaResource)
	if !ok {
		return
	}
	for i := range s.fields {
		f := &s.fields[i].field
		if f.Key != field || f.RichTextUpload == nil || f.RichTextMedia != nil {
			continue
		}
		source := attachmentMediaSource{target: mediaTarget, binding: *f.RichTextUpload, extra: f.RichTextImages}
		for _, declared := range target.Definition().Fields {
			if declared.Key == source.binding.FileField && declared.Upload != nil && declared.Upload.Processing != nil {
				source.managed = true
				break
			}
		}
		f.RichTextImages, f.RichTextMedia = source.recent, source.byID
		s.descriptor.Fields[i].RichTextImages, s.descriptor.Fields[i].RichTextMedia = source.recent, source.byID
		return
	}
}

type attachmentMediaSource struct {
	target  MediaResource
	binding resource.RichTextAttachmentUpload
	extra   resource.RichTextImageSource
	managed bool
}

func (s attachmentMediaSource) recent(ctx context.Context, slot resource.UploadTarget) ([]resource.RichTextImage, error) {
	var items []resource.RichTextImage
	if s.extra != nil {
		extra, err := s.extra(ctx, slot)
		if err != nil {
			return nil, err
		}
		for _, item := range extra {
			if strings.HasPrefix(item.ID, s.binding.IDPrefix) {
				return nil, errors.New("rich text media source used a reserved attachment ID")
			}
		}
		items = append(items, extra...)
	}
	limit := resource.MaxRichTextImages - len(items)
	if limit <= 0 {
		return items, nil // The common picker validation rejects an oversized source.
	}
	rows, err := s.target.DetailAttachments(ctx, slot.RecordID, s.binding, "", limit)
	if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if item, ok := s.media(row); ok {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s attachmentMediaSource) byID(ctx context.Context, slot resource.UploadTarget, key string) (resource.RichTextImage, error) {
	id, ok := strings.CutPrefix(key, s.binding.IDPrefix)
	if !ok || id == "" || !resource.ValidRichTextImageID(key) {
		return resource.RichTextImage{}, resource.ErrNotFound
	}
	rows, err := s.target.DetailAttachments(ctx, slot.RecordID, s.binding, id, 1)
	if err != nil {
		return resource.RichTextImage{}, err
	}
	if len(rows) == 1 && rows[0].ID == id {
		if item, ok := s.media(rows[0]); ok {
			return item, nil
		}
	}
	return resource.RichTextImage{}, resource.ErrNotFound
}

func (s attachmentMediaSource) media(row DetailAttachment) (resource.RichTextImage, bool) {
	item := resource.RichTextImage{
		ID: s.binding.IDPrefix + row.ID, Label: row.Label, Disk: row.Disk, Key: row.Key, Managed: s.managed,
	}
	if strings.HasPrefix(row.MIME, "video/") {
		item.Kind = resource.RichTextVideo
	} else if !strings.HasPrefix(row.MIME, "image/") {
		return resource.RichTextImage{}, false
	}
	return item, true
}
