// Package exporting prepares an authorized collection download before releasing any bytes.
package exporting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"slices"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

// Event denotes a collection export. It never refers to a versioned record.
const Event = "resource.export"

var (
	// ErrTransaction prevents a caller from receiving an audited file and rolling back its event.
	ErrTransaction = errors.New("flint: audited exports require a context outside a transaction")
	// ErrSelectionEmpty reports a valid explicit selection with no remaining matches.
	ErrSelectionEmpty = errors.New("flint: no selected records are available")
	// ErrSelectionChanged prevents reusing a browser selection in another list context.
	ErrSelectionChanged = errors.New("flint: export selection context changed")
)

// Request selects an ordered result independently of page size or cursor.
type Request struct {
	Filters map[string]string
	Sort    resource.Sort
	Format  excel.Format
	// RecordIDs restricts the filtered result to these IDs in list order.
	// Nil selects all matches. An explicit empty slice is invalid.
	RecordIDs []string
	// Fields lists unique public keys in file order. Nil uses the declaration.
	// An explicit empty slice is invalid.
	Fields []string
}

// File owns a private temporary file. Close it even if reading fails.
type File struct {
	file        *os.File
	Name        string
	ContentType string
	Rows        int
	// Skipped counts selected IDs no longer available in the filtered result.
	Skipped int
	Size    int64
}

func (f *File) Read(p []byte) (int, error) { return f.file.Read(p) }

func (f *File) Close() error {
	return errors.Join(f.file.Close(), os.Remove(f.file.Name()))
}

type boundedFile struct {
	file      *os.File
	remaining int64
}

func (w *boundedFile) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, laravelmodel.ErrExportLimit
	}
	n, err := w.file.Write(p)
	w.remaining -= int64(n)
	return n, err
}

// SelectionContext detects changes between page visits, including changes of
// partition with overlapping IDs. It is never used to grant access.
func SelectionContext(ctx context.Context, key, scope string, filters map[string]string) string {
	principal, _ := panel.PrincipalFrom(ctx)
	values := url.Values{
		"panel": {panelstore.Table(ctx, "")}, "resource": {key},
		"principal": {panel.PreferenceKey(principal)}, "scope": {scope},
	}
	for field, value := range filters {
		values.Set("filter."+field, value)
	}
	digest := sha256.Sum256([]byte(values.Encode()))
	return hex.EncodeToString(digest[:])
}

// Prepare checks the policy, releases the DB cursor and records the outcome
// before handing the caller a file. A success records generation, not delivery.
func Prepare(ctx context.Context, model laravelmodel.Compiled, req Request, expectedContext string) (*File, error) {
	if laravelmodel.Journal(ctx) != nil && db.InTransaction(ctx) {
		return nil, ErrTransaction
	}
	scope, err := model.AuthorizeExport(ctx)
	key := model.Definition().Key
	if err == nil && expectedContext != "" && expectedContext != SelectionContext(ctx, key, scope, req.Filters) {
		err = ErrSelectionChanged
	}
	result := &File{}
	delivered := false
	defer func() {
		if !delivered && result.file != nil {
			_ = result.Close()
		}
	}()
	if err == nil {
		err = result.generate(ctx, model, req, scope)
	}
	if logErr := result.logOutcome(ctx, model, scope, req, err); logErr != nil {
		return nil, errors.Join(err, logErr)
	}
	if err != nil {
		return nil, err
	}
	delivered = true
	return result, nil
}

func (f *File) generate(ctx context.Context, model laravelmodel.Compiled, req Request, scope string) error {
	if !slices.Contains(model.ExportFormats(), req.Format) {
		return resource.ErrInvalidQuery
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "flint-export-*")
	if err != nil {
		return err
	}
	f.file = tmp
	f.Name = model.Definition().Key + "." + string(req.Format)
	f.ContentType = "text/csv; charset=utf-8"
	if req.Format == excel.XLSX {
		f.ContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	limit, size := model.ExportLimits()
	dst := &boundedFile{file: tmp, remaining: size}
	query := resource.Query{Filters: req.Filters, Sort: req.Sort}
	selection := laravelmodel.ExportSelection{RecordIDs: req.RecordIDs, Fields: req.Fields}
	f.Rows, err = model.Export(ctx, query, selection, req.Format, scope, dst, limit)
	if err != nil {
		return err
	}
	if req.RecordIDs != nil {
		f.Skipped = len(req.RecordIDs) - f.Rows
		if f.Rows == 0 {
			return ErrSelectionEmpty
		}
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	f.Size = size - dst.remaining
	return ctx.Err()
}

func (f *File) logOutcome(ctx context.Context, model laravelmodel.Compiled, scope string, req Request, cause error) error {
	journal, actor, source := laravelmodel.ExportJournal(ctx)
	if journal == nil {
		return nil
	}
	event := audit.Event(Event).Subject(model.Definition().Key, "").Actor(actor).Scope(scope).Source(source).Action("export")
	if req.Format == excel.CSV || req.Format == excel.XLSX {
		event = event.Metadata("format", string(req.Format))
	}
	if req.RecordIDs != nil {
		event = event.Metadata("mode", "selected").Metadata("requested", len(req.RecordIDs))
	} else {
		event = event.Metadata("mode", "all")
	}
	if cause == nil || errors.Is(cause, ErrSelectionEmpty) {
		columns := len(req.Fields)
		if req.Fields == nil {
			columns = len(model.ExportFields())
		}
		event = event.Metadata("rows", f.Rows).Metadata("skipped", f.Skipped).Metadata("columns", columns)
	}
	if cause == nil {
		return journal.Log(ctx, event.Outcome(audit.Success))
	}
	outcome := audit.Failure
	if errors.Is(cause, resource.ErrForbidden) {
		outcome = audit.Denied
	}
	// The request may already be cancelled. Keep its trusted identity and
	// database configuration, but bound this last write separately.
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return journal.Log(logCtx, event.Outcome(outcome))
}
