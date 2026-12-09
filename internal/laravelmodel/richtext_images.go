package laravelmodel

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"reflect"
	"strings"
	"unicode"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/resource"
)

func richTextImageIDs(doc richTextNode) []string {
	var ids []string
	for _, node := range doc.Content {
		if node.Type == richTextImage && node.Attrs != nil {
			ids = append(ids, node.Attrs.ID)
		}
	}
	return ids
}

func richTextImages(
	ctx context.Context, field resource.Field, resourceKey, id string,
) ([]resource.RichTextImage, error) {
	items, err := field.RichTextImages(ctx, resource.UploadTarget{Resource: resourceKey, RecordID: id, Field: field.Key})
	if err != nil {
		return nil, err
	}
	if len(items) > resource.MaxRichTextImages {
		return nil, errors.New("rich text image source returned too many images")
	}
	seen := make(map[string]bool, len(items))
	for _, image := range items {
		if !validRichTextImage(image) || seen[image.ID] || !privateRichTextDisk(config.From(ctx).Filesystems.Disks[image.Disk]) {
			return nil, errors.New("rich text image source returned an invalid image")
		}
		seen[image.ID] = true
	}
	return items, nil
}

func validRichTextImage(image resource.RichTextImage) bool {
	if !resource.ValidRichTextImageID(image.ID) || strings.TrimSpace(image.Label) == "" || len(image.Label) > 256 ||
		strings.ContainsFunc(image.Label, unicode.IsControl) || image.Disk == "" ||
		!fs.ValidPath(image.Key) || strings.Contains(image.Key, "\\") {
		return false
	}
	switch strings.ToLower(path.Ext(image.Key)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func privateRichTextDisk(disk config.Disk) bool {
	switch value := disk.(type) {
	case config.LocalDisk:
		return !value.Public
	case config.S3Disk, config.CloudDisk:
		// Bucket access is controlled by the host; the Flint URL is authenticated.
		return true
	}
	return false
}

func (s *store[T]) withRichTextImages(ctx context.Context, record *resource.Record) error {
	for _, b := range s.fields {
		if !b.field.Update || !b.field.Read || b.field.RichTextImages == nil {
			continue
		}
		if record.RichTextImages == nil {
			if err := s.Authorize(ctx, resource.List); err != nil {
				if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
					return nil // An update-only host policy may still edit plain text.
				}
				return err
			}
			record.RichTextImages = make(map[string][]resource.RichTextImage)
		}
		items, err := richTextImages(ctx, b.field, s.descriptor.Key, record.ID)
		if err != nil {
			return err
		}
		record.RichTextImages[b.field.Key] = items
	}
	return nil
}

func (s *store[T]) validateRichTextImages(ctx context.Context, row *T, changes map[string]any) error {
	for _, b := range s.fields {
		if b.field.RichTextImages == nil {
			continue
		}
		value, supplied := changes[b.field.Column]
		if !supplied {
			continue
		}
		target := reflect.Indirect(reflect.ValueOf(value))
		if !target.IsValid() {
			continue
		}
		doc, _, err := decodeRichText(target.String())
		if err != nil {
			return err
		}
		ids := richTextImageIDs(doc)
		if len(ids) == 0 {
			continue
		}
		if err := s.Authorize(ctx, resource.List); err != nil {
			return err
		}
		recordID, err := s.id(reflect.ValueOf(*row))
		if err != nil {
			return err
		}
		items, err := richTextImages(ctx, b.field, s.descriptor.Key, recordID)
		if err != nil {
			return err
		}
		if !allowedRichTextImages(ids, items) {
			return &resource.ValidationError{Fields: map[string]string{b.field.Key: "An image is not available for this record."}}
		}
	}
	return nil
}

func allowedRichTextImages(ids []string, items []resource.RichTextImage) bool {
	allowed := make(map[string]bool, len(items))
	for _, image := range items {
		allowed[image.ID] = true
	}
	for _, id := range ids {
		if !allowed[id] {
			return false
		}
	}
	return true
}

// RichTextImage uses the same scoped update and list policy as form image
// options without rebuilding relation choices or other fields' image sets.
func (s *store[T]) RichTextImage(ctx context.Context, recordID, key, imageID string) (resource.RichTextImage, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.RichTextImage{}, err
	}
	for _, b := range s.fields {
		if b.field.Key != key || b.field.RichTextImages == nil {
			continue
		}
		row, err := s.find(ctx, recordID, false)
		if err != nil {
			return resource.RichTextImage{}, err
		}
		if err := s.authorize(ctx, resource.Update, &row); err != nil {
			return resource.RichTextImage{}, err
		}
		items, err := richTextImages(ctx, b.field, s.descriptor.Key, recordID)
		if err != nil {
			return resource.RichTextImage{}, err
		}
		for _, image := range items {
			if image.ID == imageID {
				return image, nil
			}
		}
		break
	}
	return resource.RichTextImage{}, resource.ErrNotFound
}
