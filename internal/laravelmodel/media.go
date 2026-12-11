package laravelmodel

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"path"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) admitFiles(ctx context.Context, row T, mutation resource.Mutation) error {
	for _, binding := range s.fields {
		field := binding.field
		key := mutation.StoredFiles[field.Key]
		if key == "" || field.Upload == nil || field.Upload.Processing == nil {
			continue
		}
		id, err := s.id(reflect.ValueOf(row))
		if err != nil {
			return err
		}
		stored, err := s.findOn(ctx, model.Query[T](), id, false, false)
		if err != nil {
			return err
		}
		actual, err := fileObjectKey(stored, binding)
		if errors.Is(err, resource.ErrNotFound) || actual != key {
			continue
		}
		if err != nil {
			return err
		}
		processing, resumable := mutation.ProcessFiles[field.Key]
		if !resumable {
			processing = mutation.ProcessMultipartFiles[field.Key]
		}
		file := resource.CommittedFile{
			Target: resource.UploadTarget{Resource: s.descriptor.Key, RecordID: id, Field: field.Key},
			Disk:   field.Upload.Disk, Key: key, Process: processing, Resumable: resumable,
		}
		if err := field.Upload.Processing.Admit(ctx, file); err != nil {
			return err
		}
	}
	return nil
}

// PromoteMedia changes only the physical reference of a file the integration
// has already admitted. Compare the actual key on the writer before publishing.
func (s *store[T]) PromoteMedia(ctx context.Context, target resource.UploadTarget, source, ready string) (bool, error) {
	if source == ready || !fs.ValidPath(source) || !fs.ValidPath(ready) || strings.Contains(ready, "\\") ||
		path.Dir(source) != path.Dir(ready) || resource.RichTextMediaMIME(ready) == "" {
		return false, resource.ErrNotFound
	}
	for _, binding := range s.fields {
		field := binding.field
		if field.Key != target.Field || field.Upload == nil || field.Upload.Processing == nil {
			continue
		}
		query := s.activeMediaQuery()
		if err := s.checkMutationConnection(ctx, query); err != nil {
			return false, err
		}
		row, err := s.findOn(ctx, query, target.RecordID, true, false)
		if errors.Is(err, resource.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		key, err := fileObjectKey(row, binding)
		if errors.Is(err, resource.ErrNotFound) || key != source {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		changes := db.Values{field.Column: ready}
		if revision, versioned := s.version(row); versioned {
			if revision == math.MaxInt64 {
				return false, errors.New("record revision exhausted")
			}
			column := s.revision.field.Column
			query = query.WhereEq(column, revision)
			changes[column] = revision + 1
		}
		affected, err := query.WhereEq(s.key.field.Column, target.RecordID).WhereEq(field.Column, source).Update(ctx, changes)
		return affected == 1, err
	}
	return false, nil
}

// ManagedMediaKey is for the processor's post-commit ownership recheck. Include
// trashed rows to preserve bytes that can be restored.
func (s *store[T]) ManagedMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	return s.mediaKey(ctx, target, model.Query[T]())
}

// ActiveMediaKey resolves a live row for an operation that already owns an upload.
func (s *store[T]) ActiveMediaKey(ctx context.Context, target resource.UploadTarget) (string, error) {
	return s.mediaKey(ctx, target, s.activeMediaQuery())
}

func (s *store[T]) activeMediaQuery() *model.Builder[T] {
	query := s.trashScope(model.Query[T](), false)
	if s.options.MediaScope != nil {
		query = query.Scope(s.options.MediaScope)
	}
	return query
}

func (s *store[T]) mediaKey(ctx context.Context, target resource.UploadTarget, query *model.Builder[T]) (string, error) {
	for _, binding := range s.fields {
		field := binding.field
		if field.Key != target.Field || field.Upload == nil || field.Upload.Processing == nil {
			continue
		}
		row, err := s.findOn(db.Writer(ctx), query, target.RecordID, false, false)
		if err != nil {
			return "", err
		}
		return fileObjectKey(row, binding)
	}
	return "", resource.ErrNotFound
}
