package laravelmodel

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/resourcefiles"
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
		fp, err := s.effectiveFieldPolicy(ctx, &row)
		if err != nil {
			return "", err
		}
		if !fp.canRead(field.field) {
			return "", resource.ErrForbidden
		}
		return fileObjectKey(row, field)
	}
	return "", resource.ErrNotFound
}

func fileObjectKey[T any](row T, field binding) (string, error) {
	value, err := reflect.ValueOf(row).FieldByIndexErr(field.index)
	if err != nil || value.Kind() == reflect.Pointer && value.IsNil() {
		return "", resource.ErrNotFound
	}
	key := reflect.Indirect(value).String()
	if !resourcefiles.ValidObjectKey(field.field.Upload, key) {
		return "", resource.ErrNotFound
	}
	return key, nil
}

// AuthorizeEditRow checks the saved live row without projecting form data,
// querying choice labels, or running editor display callbacks on every chunk.
func (s *store[T]) AuthorizeEditRow(ctx context.Context, id string) error {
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
	row, err := s.authorizeUpload(ctx, id, operation, mutation.Revision)
	if err != nil {
		return err
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return err
	}
	_, err = s.validateFor(operation, mutation, fp)

	return err
}

func (s *store[T]) authorizeUpload(ctx context.Context, id string, operation resource.Operation, revision string) (*T, error) {
	if operation == resource.Create {
		return nil, s.Authorize(ctx, operation)
	}
	if operation != resource.Update {
		return nil, resource.ErrForbidden
	}
	row, err := s.find(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, operation, &row); err != nil {
		return nil, err
	}
	if err := s.checkRevision(ctx, row, revision); err != nil {
		return nil, err
	}
	return &row, nil
}

// A filename default must never target keys, relations, hidden model state or
// a field supplied by another upload.
func validateUploadFilenameFields(fields []binding) error {
	targets := make(map[string]bool)
	for _, binding := range fields {
		file := binding.field
		if file.Upload == nil || file.Upload.FilenameField == "" {
			continue
		}
		target := file.Upload.FilenameField
		if !file.Create || file.Upload.Mode != resource.Multipart || targets[target] {
			return fmt.Errorf("file %s requires a unique multipart create filename target", file.Key)
		}
		targets[target] = true
		valid := false
		for _, binding := range fields {
			f := binding.field
			if f.Key == target && f.Kind == resource.Text && f.Create && !f.Required &&
				!binding.relation && binding.typ.Kind() == reflect.String {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("file %s filename target %s must be an optional writable text field", file.Key, target)
		}
	}
	return nil
}
