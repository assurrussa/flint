package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"strconv"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

// DetailAttachment is server-only. Never serialize the Laravel disk or key.
type DetailAttachment struct {
	ID, Label, MIME string
	Disk, Key       string
}

func (s *store[T]) AuthorizeDetailRow(ctx context.Context, id string) error {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return err
	}
	row, err := s.find(db.Writer(ctx), id, false)
	if err != nil {
		return err
	}
	return s.authorize(ctx, resource.List, &row)
}

// DetailAttachments uses the already compiled belongs-to binding and the normal
// resource read rules. A single lookup does not depend on the displayed limit.
func (s *store[T]) DetailAttachments(
	ctx context.Context, parentID string, binding resource.RichTextAttachmentUpload, id string, limit int,
) ([]DetailAttachment, error) {
	ctx = db.Writer(ctx)
	query, file, disk, err := s.detailAttachmentQuery(ctx, parentID, binding)
	if err != nil {
		return nil, err
	}
	if id != "" {
		row, err := s.findOn(ctx, query, id, false, false)
		if err != nil {
			return nil, err
		}
		item, err := s.detailAttachment(ctx, row, file, disk)
		if err != nil {
			return nil, err
		}
		return []DetailAttachment{item}, nil
	}
	if limit > 0 {
		query = query.WhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
			for _, ext := range resource.RichTextMediaExtensions() {
				q = q.OrWhereLike(file.field.Column, "%"+ext, false)
			}
			return q
		}).Limit(limit)
	}
	rows, err := query.OrderByDesc(s.key.field.Column).Get(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]DetailAttachment, 0, len(rows))
	for _, row := range rows {
		item, err := s.detailAttachment(ctx, row, file, disk)
		switch {
		case errors.Is(err, resource.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *store[T]) detailAttachmentQuery(
	ctx context.Context, parentID string, options resource.RichTextAttachmentUpload,
) (*model.Builder[T], binding, string, error) {
	var empty binding
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, empty, "", err
	}
	for _, relation := range s.relations {
		if relation.field.field.Key != options.ParentField {
			continue
		}
		var id any = parentID
		if relation.field.scalarType().Kind() == reflect.String {
			if !textID.MatchString(parentID) {
				return nil, empty, "", resource.ErrNotFound
			}
		} else {
			integer, err := strconv.ParseInt(parentID, 10, 64)
			if err != nil {
				return nil, empty, "", resource.ErrNotFound
			}
			id = integer
		}
		for _, file := range s.fields {
			if file.field.Key != options.FileField || !file.field.Read || file.field.Upload == nil {
				continue
			}
			disks := config.From(ctx).Filesystems
			disk := file.field.Upload.Disk
			if disk == "" {
				disk = disks.Default
			}
			if !privateRichTextDisk(disks.Disks[disk]) {
				return nil, empty, "", resource.ErrNotFound
			}
			query := s.trashScope(s.scoped(ctx), false).WhereEq(relation.field.field.Column, id)
			query, err := s.visible(ctx, query)
			return query, file, disk, err
		}
	}
	return nil, empty, "", resource.ErrNotFound
}

func (s *store[T]) detailAttachment(ctx context.Context, row T, file binding, disk string) (DetailAttachment, error) {
	if err := s.authorize(ctx, resource.List, &row); err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			err = resource.ErrNotFound
		}
		return DetailAttachment{}, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, &row)
	if err != nil {
		return DetailAttachment{}, err
	}
	if !fp.canRead(file.field) {
		return DetailAttachment{}, resource.ErrNotFound
	}
	key, err := fileObjectKey(row, file)
	if err != nil {
		return DetailAttachment{}, err
	}
	value := reflect.ValueOf(row)
	id, err := s.id(value)
	if err != nil {
		return DetailAttachment{}, err
	}
	label := "#" + id
	for _, field := range s.fields {
		if field.field.Key == file.field.Upload.FilenameField && fp.canRead(field.field) {
			if name, ok := field.publicValue(value.FieldByIndex(field.index)).(string); ok {
				// Fall back to the opaque record ID, not to the storage path.
				label = richTextMediaLabel(resource.RichTextImage{Label: name, Key: label})
			}
			break
		}
	}
	return DetailAttachment{ID: id, Label: label, MIME: resource.RichTextMediaMIME(key), Disk: disk, Key: key}, nil
}
