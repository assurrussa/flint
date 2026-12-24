package laravelmodel

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

type richTextMediaRef struct {
	compressed bool
	id         string
	kind       resource.RichTextMediaKind
}

func richTextMediaRefs(doc richTextNode) []richTextMediaRef {
	var refs []richTextMediaRef
	for _, node := range doc.Content {
		switch node.Type {
		case richTextImage:
			refs = append(refs, richTextMediaRef{id: node.Attrs.ID})
		case richTextVideo:
			refs = append(refs, richTextMediaRef{
				id: node.Attrs.ID, kind: resource.RichTextVideo, compressed: node.Attrs.Variant == "compressed",
			})
		}
	}
	return refs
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
	items = slices.Clone(items)
	for i, image := range items {
		if !validRichTextImage(image) || seen[image.ID] || !privateRichTextDisk(config.From(ctx).Filesystems.Disks[image.Disk]) {
			return nil, errors.New("rich text image source returned an invalid image")
		}
		seen[image.ID] = true
		items[i].Label = richTextMediaLabel(image)
	}
	return items, nil
}

func richTextMediaLookup(
	ctx context.Context, field resource.Field, target resource.UploadTarget, id string,
) (resource.RichTextImage, error) {
	item, err := field.RichTextMedia(ctx, target, id)
	if err != nil {
		return resource.RichTextImage{}, err
	}
	if item.ID != id || !validRichTextImage(item) || !privateRichTextDisk(config.From(ctx).Filesystems.Disks[item.Disk]) {
		return resource.RichTextImage{}, errors.New("rich text media lookup returned invalid media")
	}
	item.Label = richTextMediaLabel(item)
	return item, nil
}

func (s *store[T]) richTextMediaTarget(field resource.Field, id string) resource.UploadTarget {
	return resource.UploadTarget{Resource: s.descriptor.Key, RecordID: id, Field: field.Key}
}

func validRichTextImage(image resource.RichTextImage) bool {
	if !resource.ValidRichTextImageID(image.ID) || image.Disk == "" {
		return false
	}
	mime := resource.RichTextMediaMIME(image.Key)
	return image.Kind == resource.RichTextVideo && strings.HasPrefix(mime, "video/") ||
		image.Kind == "" && strings.HasPrefix(mime, "image/")
}

func richTextMediaLabel(image resource.RichTextImage) string {
	label := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, image.Label))
	if label == "" {
		label = path.Base(image.Key)
	}
	for len(label) > 256 {
		_, size := utf8.DecodeLastRuneInString(label)
		label = label[:len(label)-size]
	}
	return label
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

func (s *store[T]) withRichTextImagesFor(ctx context.Context, record *resource.Record, fp resolvedFieldPolicy) error {
	for _, b := range s.fields {
		if !fp.canUpdate(b.field) || !fp.canRead(b.field) || b.field.RichTextImages == nil {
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
		if raw, ok := record.Values[b.field.Key].(string); b.field.RichTextMedia != nil && ok && raw != "" {
			refs, _, err := decodeRichText(raw)
			if err == nil {
				items, err = s.appendReferencedMedia(ctx, b.field, record.ID, items, richTextMediaRefs(refs))
			}
			if err != nil && !errors.Is(err, errRichText) {
				return err
			}
		}
		record.RichTextImages[b.field.Key] = items
	}
	return nil
}

func (s *store[T]) appendReferencedMedia(
	ctx context.Context, field resource.Field, recordID string, items []resource.RichTextImage, refs []richTextMediaRef,
) ([]resource.RichTextImage, error) {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		seen[item.ID] = true
	}
	for _, ref := range refs {
		if seen[ref.id] {
			continue
		}
		seen[ref.id] = true
		item, err := richTextMediaLookup(ctx, field, s.richTextMediaTarget(field, recordID), ref.id)
		switch {
		case errors.Is(err, resource.ErrNotFound), errors.Is(err, resource.ErrForbidden):
			continue
		case err != nil:
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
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
		refs := richTextMediaRefs(doc)
		if len(refs) == 0 {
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
		if b.field.RichTextMedia != nil {
			items, err = s.appendReferencedMedia(ctx, b.field, recordID, items, refs)
			if err != nil {
				return err
			}
		}
		if err := s.validateVideoVariants(ctx, s.richTextMediaTarget(b.field, recordID), refs, items); err != nil {
			return err
		}
		if !allowedRichTextMedia(refs, items) {
			return &resource.ValidationError{Fields: map[string]string{
				b.field.Key: "A media attachment is not available for this record.",
			}}
		}
	}
	return nil
}

func (s *store[T]) validateVideoVariants(
	ctx context.Context, slot resource.UploadTarget, refs []richTextMediaRef, items []resource.RichTextImage,
) error {
	// Resolve each selected copy once even when the document embeds it repeatedly.
	selected := make(map[string]bool)
	for _, ref := range refs {
		if ref.compressed {
			selected[ref.id] = true
		}
	}
	for _, item := range items {
		if !selected[item.ID] {
			continue
		}
		result, _, err := s.ProcessedRichTextVideo(ctx, slot, item)
		if err != nil {
			return err
		}
		if result.State != resource.ProcessingReady {
			return &resource.ValidationError{Fields: map[string]string{slot.Field: "The compressed video is not ready to insert."}}
		}
	}
	return nil
}

func allowedRichTextMedia(refs []richTextMediaRef, items []resource.RichTextImage) bool {
	allowed := make(map[string]resource.RichTextMediaKind, len(items))
	for _, image := range items {
		allowed[image.ID] = image.Kind
	}
	for _, ref := range refs {
		if kind, ok := allowed[ref.id]; !ok || kind != ref.kind {
			return false
		}
	}
	return true
}

func (s *store[T]) richTextMediaReadField(ctx context.Context, recordID, key string) (resource.Field, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return resource.Field{}, err
	}
	for _, b := range s.fields {
		if b.field.Key != key || b.field.RichTextImages == nil {
			continue
		}
		row, err := s.find(ctx, recordID, false)
		if err != nil {
			return resource.Field{}, err
		}
		if err := s.authorize(ctx, resource.Update, &row); err != nil {
			return resource.Field{}, err
		}
		fp, err := s.effectiveFieldPolicy(ctx, &row)
		if err != nil {
			return resource.Field{}, err
		}
		if !fp.canRead(b.field) || !fp.canUpdate(b.field) {
			return resource.Field{}, resource.ErrForbidden
		}
		return b.field, nil
	}
	return resource.Field{}, resource.ErrNotFound
}

// RichTextImageOptions returns the bounded picker after enforcing media read access.
func (s *store[T]) RichTextImageOptions(
	ctx context.Context, recordID, key string,
) ([]resource.RichTextImage, error) {
	ctx = db.Writer(ctx)
	field, err := s.richTextMediaReadField(ctx, recordID, key)
	if err != nil {
		return nil, err
	}
	return richTextImages(ctx, field, s.descriptor.Key, recordID)
}

// RichTextImage uses the same scoped update and list policy as form image
// options without rebuilding relation choices or other fields' image sets.
func (s *store[T]) RichTextImage(ctx context.Context, recordID, key, imageID string) (resource.RichTextImage, error) {
	ctx = db.Writer(ctx)
	field, err := s.richTextMediaReadField(ctx, recordID, key)
	if err != nil {
		return resource.RichTextImage{}, err
	}
	if field.RichTextMedia != nil {
		media, err := richTextMediaLookup(ctx, field, s.richTextMediaTarget(field, recordID), imageID)
		if !errors.Is(err, resource.ErrNotFound) {
			return media, err
		}
		// Legacy or manually supplied items can still live only in the picker.
	}
	items, err := richTextImages(ctx, field, s.descriptor.Key, recordID)
	if err != nil {
		return resource.RichTextImage{}, err
	}
	for _, media := range items {
		if media.ID == imageID {
			return media, nil
		}
	}
	return resource.RichTextImage{}, resource.ErrNotFound
}

// BindRichTextVideo links a compiled attachment declaration during catalogue installation.
func (s *store[T]) BindRichTextVideo(field string, upload resource.Upload) {
	if s.inlineVideos == nil {
		s.inlineVideos = make(map[string]resource.Upload)
	}
	s.inlineVideos[field] = upload
}

// ProcessedRichTextVideo resolves a derivative of a server-authorized attachment
// and reports whether the result came from the attachment file processor.
func (s *store[T]) ProcessedRichTextVideo(
	ctx context.Context, slot resource.UploadTarget, item resource.RichTextImage,
) (resource.ProcessingResult, bool, error) {
	upload, ok := s.inlineVideos[slot.Field]
	if result, err := s.savedVideoRendition(ctx, upload, slot.Field, item); err != nil || result.State != "" {
		return result, true, err
	}
	processor, has := upload.InlineVideo.(resource.UploadProcessing)
	if !ok || !has || item.Kind != resource.RichTextVideo || !strings.HasPrefix(item.Key, upload.Directory+"/") {
		return resource.ProcessingResult{}, false, nil
	}
	disk := upload.Disk
	if disk == "" {
		disk = config.From(ctx).Filesystems.Default
	}
	if item.Disk != disk {
		return resource.ProcessingResult{}, false, nil
	}
	result, err := processor.Processing(ctx, slot, item.Key)
	if err != nil {
		return resource.ProcessingResult{}, false, err
	}
	if result.State == resource.ProcessingReady && (result.Key == item.Key || !fs.ValidPath(result.Key) ||
		!strings.HasPrefix(result.Key, upload.Directory+"/") || resource.RichTextMediaMIME(result.Key) != "video/mp4") {
		return resource.ProcessingResult{}, false, resource.ErrNotFound
	}
	return result, false, nil
}

func (s *store[T]) savedVideoRendition(
	ctx context.Context, upload resource.Upload, field string, item resource.RichTextImage,
) (resource.ProcessingResult, error) {
	if item.Kind != resource.RichTextVideo || upload.Processing == nil && upload.SavedRenditions == nil {
		return resource.ProcessingResult{}, nil
	}
	target, found := s.attachmentFileTarget(field, item.ID)
	if !found {
		return resource.ProcessingResult{}, nil
	}
	result, err := upload.LookupRendition(ctx, target, item.Key, "")
	if result.State == resource.ProcessingReady && (path.Dir(result.Key) != path.Dir(item.Key) ||
		resource.RichTextMediaMIME(result.Key) != "video/mp4") {
		return resource.ProcessingResult{}, resource.ErrNotFound
	}
	return result, err
}

func (s *store[T]) attachmentFileTarget(field, id string) (resource.UploadTarget, bool) {
	for _, binding := range s.fields {
		if binding.field.Key != field || binding.field.RichTextUpload == nil {
			continue
		}
		upload := binding.field.RichTextUpload
		record, matches := strings.CutPrefix(id, upload.IDPrefix)
		if matches && record != "" {
			return resource.UploadTarget{Resource: upload.Resource, RecordID: record, Field: upload.FileField}, true
		}
	}
	return resource.UploadTarget{}, false
}
