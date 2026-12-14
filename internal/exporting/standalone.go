package exporting

import (
	"context"
	"errors"
	"io"
	"iter"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

var sourceKey = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// StandaloneSource describes a host-owned list without registering a CRUD
// resource. The host must keep its policy, filtered query and column
// projection on the server; HTTP readers control none of this configuration.
type StandaloneSource struct {
	// Key is the stable audit subject and download basename.
	Key string
	// Headers are the ordered column labels.
	Headers []string
	// Formats restricts the source to explicitly configured CSV and/or XLSX.
	Formats []excel.Format
	// Both limits must be positive. Zero for both uses native export defaults.
	MaxRows  int
	MaxBytes int64
	// Authorize checks list and export access before Rows is called. Its
	// optional scope is recorded in the audit log; it does not grant access.
	Authorize func(context.Context) (scope string, err error)
	// Rows streams the same scoped and ordered matches as the host list,
	// independently of pagination. A selected scope is passed through as
	// returned by Authorize. Do not query the database inside row formatting.
	Rows func(ctx context.Context, scope string) iter.Seq2[excel.Row, error]
}

// PrepareStandalone shares the same bounded file and audit pipeline as CRUD
// without accepting selected records, fields, or background execution.
func PrepareStandalone(
	ctx context.Context, spec StandaloneSource, format excel.Format, options excel.FormatOptions,
) (*File, error) {
	if !sourceKey.MatchString(spec.Key) || spec.Authorize == nil || spec.Rows == nil ||
		len(spec.Headers) == 0 || len(spec.Headers) > 16384 || len(spec.Formats) == 0 {
		return nil, resource.ErrInvalidQuery
	}
	spec.Headers = slices.Clone(spec.Headers)
	spec.Formats = slices.Clone(spec.Formats)
	seenHeaders := make(map[string]bool, len(spec.Headers))
	for _, header := range spec.Headers {
		if !utf8.ValidString(header) || strings.TrimSpace(header) == "" || seenHeaders[header] {
			return nil, resource.ErrInvalidQuery
		}
		seenHeaders[header] = true
	}
	for i, f := range spec.Formats {
		if f != excel.CSV && f != excel.XLSX || slices.Contains(spec.Formats[:i], f) {
			return nil, resource.ErrInvalidQuery
		}
	}
	if spec.MaxRows == 0 && spec.MaxBytes == 0 {
		spec.MaxRows, spec.MaxBytes = 100_000, 32<<20
	}
	if spec.MaxRows <= 0 || spec.MaxBytes <= 0 {
		return nil, resource.ErrInvalidQuery
	}
	return prepare(ctx, standaloneSource{StandaloneSource: spec, options: options}, Request{Format: format}, "", "standalone.export")
}

type standaloneSource struct {
	StandaloneSource
	options excel.FormatOptions
}

func (s standaloneSource) Definition() resource.Descriptor { return resource.Descriptor{Key: s.Key} }
func (s standaloneSource) ExportFields() []string          { return s.Headers }
func (s standaloneSource) ExportFormats() []excel.Format   { return s.Formats }
func (s standaloneSource) ExportLimits() (int, int64)      { return s.MaxRows, s.MaxBytes }
func (s standaloneSource) AuthorizeExport(ctx context.Context) (string, error) {
	return s.Authorize(ctx)
}

func (s standaloneSource) Export(
	ctx context.Context, _ resource.Query, _ laravelmodel.ExportSelection,
	format excel.Format, scope string, dst io.Writer, limit int,
) (int, error) {
	count := 0
	rows := func(yield func(excel.Row, error) bool) {
		// The codec must accept the headers before opening the host cursor.
		if err := ctx.Err(); err != nil {
			yield(nil, err)
			return
		}
		input := s.Rows(ctx, scope)
		if input == nil {
			yield(nil, resource.ErrInvalidQuery)
			return
		}
		for row, err := range input {
			if err != nil {
				yield(nil, err)
				return
			}
			if count == limit {
				yield(nil, laravelmodel.ErrExportLimit)
				return
			}
			count++
			if !yield(row, nil) {
				return
			}
		}
	}
	if err := excel.WriteWithOptions(ctx, dst, format, s.Headers, s.options, rows); err != nil {
		if errors.Is(err, excel.ErrLimit) {
			return 0, laravelmodel.ErrExportLimit
		}
		return 0, err
	}
	return count, nil
}
