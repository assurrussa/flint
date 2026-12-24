package exporting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"maps"
	"slices"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func (r Request) query() resource.Query {
	return resource.Query{Filters: r.Filters, Sort: r.Sort}
}

func (r Request) selection(observe func(string, excel.Row)) laravelmodel.ExportSelection {
	return laravelmodel.ExportSelection{RecordIDs: r.RecordIDs, Fields: r.Fields, Observe: observe}
}

// Normalize validates an authorized request without reading the matching rows.
// Freeze the column declaration now. Record IDs are a set, unlike the fields.
func Normalize(ctx context.Context, model laravelmodel.Exportable, req Request, scope string) (Request, error) {
	if !model.CanQueueExport() {
		return Request{}, resource.ErrForbidden
	}
	if err := ctx.Err(); err != nil {
		return Request{}, err
	}
	// JSON replaces invalid UTF-8 with U+FFFD, changing both the command
	// digest and the filter the worker would run.
	for key, value := range req.Filters {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return Request{}, resource.ErrInvalidQuery
		}
	}
	if err := model.ValidateExport(ctx, req.query(), req.selection(nil), req.Format, scope); err != nil {
		return Request{}, err
	}
	if req.Fields == nil {
		fields, err := exportFieldsFor(ctx, model)
		if err != nil {
			return Request{}, err
		}
		req.Fields = fields
	} else {
		req.Fields = slices.Clone(req.Fields)
	}
	req.RecordIDs = slices.Clone(req.RecordIDs)
	slices.Sort(req.RecordIDs)
	if len(req.Filters) == 0 {
		req.Filters = nil
	} else {
		req.Filters = maps.Clone(req.Filters)
	}
	return req, nil
}

// Generate writes a provisional file for an already authorized scope. The
// caller owns the file and publishes the audit separately. Progress runs in
// the database cursor and may only update in-memory counters.
func Generate(
	ctx context.Context, model laravelmodel.Exportable, req Request, scope string, progress func(int),
) (*File, string, error) {
	if !model.CanQueueExport() {
		return nil, "", resource.ErrForbidden
	}
	digest, err := newDigest(ctx, model, req, scope, progress)
	if err != nil {
		return nil, "", err
	}
	result := &File{}
	complete := false
	defer func() {
		if !complete && result.file != nil {
			_ = result.Close()
		}
	}()
	if err := result.generate(ctx, model, req, scope, digest.observe); err != nil {
		return nil, "", err
	}
	complete = true
	return result, digest.sum(), nil
}

// Fingerprint repeats the authorized selection on the writer without encoding
// a file, updating progress or recording another export event.
func Fingerprint(ctx context.Context, model laravelmodel.Exportable, req Request, scope string) (string, error) {
	if !model.CanQueueExport() {
		return "", resource.ErrForbidden
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	digest, err := newDigest(ctx, model, req, scope, nil)
	if err != nil {
		return "", err
	}
	limit, _ := model.ExportLimits()
	n, err := model.Export(ctx, req.query(), req.selection(digest.observe), req.Format, scope, nil, limit)
	if err != nil {
		return "", err
	}
	if n == 0 && req.RecordIDs != nil {
		return "", ErrSelectionEmpty
	}
	return digest.sum(), nil
}

type rowDigest struct {
	h        hash.Hash
	n        int
	progress func(int)
}

func newDigest(
	ctx context.Context, model laravelmodel.Exportable, req Request, scope string, progress func(int),
) (*rowDigest, error) {
	d := &rowDigest{h: sha256.New(), progress: progress}
	fields := req.Fields
	if fields == nil {
		var err error
		fields, err = exportFieldsFor(ctx, model)
		if err != nil {
			return nil, err
		}
	}
	_, _ = fmt.Fprintf(d.h, "flint.export.v1:%q:%q:%q:%q", model.Definition().Key, scope, req.Format, fields)
	return d, nil
}

// Include the key independently of the selected columns, so two rows with
// identical visible cells cannot substitute for one another. Length-prefix
// arbitrary strings and distinguish NULL, empty string, bool and integer.
func (d *rowDigest) observe(id string, row excel.Row) {
	_, _ = fmt.Fprintf(d.h, "r%d:%s", len(id), id)
	for _, cell := range row {
		if text, ok := cell.(string); ok {
			_, _ = fmt.Fprintf(d.h, "s%d:%s", len(text), text)
		} else {
			_, _ = fmt.Fprintf(d.h, "%T:%v;", cell, cell)
		}
	}
	d.n++
	if d.progress != nil {
		d.progress(d.n)
	}
}

func (d *rowDigest) sum() string {
	return hex.EncodeToString(d.h.Sum(nil))
}
