package laravelmodel

import (
	"context"
	"io/fs"
	"path"
	"reflect"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

// FileKey applies the normal read policy before returning a disk object key.
func (s *store[T]) FileKey(ctx context.Context, id, fieldKey string) (string, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return "", err
	}
	for _, field := range s.fields {
		if !field.field.Read || field.field.Key != fieldKey || field.field.Upload == nil {
			continue
		}
		// A recently detached or deleted file record must not be served from a stale replica.
		row, err := s.find(db.Writer(ctx), id, false)
		if err != nil {
			return "", err
		}
		value, err := reflect.ValueOf(row).FieldByIndexErr(field.index)
		if err != nil || value.Kind() == reflect.Pointer && value.IsNil() {
			return "", resource.ErrNotFound
		}
		key := reflect.Indirect(value).String()
		directory := field.field.Upload.Directory
		validFolder := directory == "" || path.Dir(key) == directory
		if field.field.Upload.Mode == resource.TUS {
			validFolder = strings.HasPrefix(key, directory+"/")
		}
		if !fs.ValidPath(key) || key == "." || strings.Contains(key, "\\") || !validFolder {
			return "", resource.ErrNotFound
		}
		return key, nil
	}
	return "", resource.ErrNotFound
}

// AuthorizeUploadRow checks the saved live row without projecting form data,
// querying choice labels, or running editor display callbacks on every chunk.
func (s *store[T]) AuthorizeUploadRow(ctx context.Context, id string) error {
	row, err := s.find(ctx, id, false)
	if err != nil {
		return err
	}
	return s.authorize(ctx, resource.Update, &row)
}

// PreflightUpload avoids saving objects for malformed mutations or obviously
// forbidden/stale requests. The normal locked write still repeats authorization
// and revision checks because the row can change during the upload.
func (s *store[T]) PreflightUpload(
	ctx context.Context, id string, operation resource.Operation, mutation resource.Mutation,
) error {
	if err := s.authorizeUpload(ctx, id, operation, mutation.Revision); err != nil {
		return err
	}
	_, err := s.validate(operation, mutation)

	return err
}

func (s *store[T]) authorizeUpload(ctx context.Context, id string, operation resource.Operation, revision string) error {
	if operation == resource.Create {
		return s.Authorize(ctx, operation)
	}
	if operation != resource.Update {
		return resource.ErrForbidden
	}
	row, err := s.find(ctx, id, false)
	if err != nil {
		return err
	}
	if err := s.authorize(ctx, operation, &row); err != nil {
		return err
	}

	return s.checkRevision(ctx, row, revision)
}
