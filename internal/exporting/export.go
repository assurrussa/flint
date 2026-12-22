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
	"runtime"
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
	unlinked    bool
	Name        string
	ContentType string
	Rows        int
	// Skipped counts selected IDs no longer available in the filtered result.
	Skipped int
	Size    int64
}

func (f *File) Read(p []byte) (int, error) { return f.file.Read(p) }

func (f *File) Close() error {
	if f.unlinked {
		return f.file.Close()
	}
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

// WithPartition binds a browser selection to the host's trusted partition
// even when a resource scopes its query outside the Access scope adapters.
func WithPartition(ctx context.Context, partition string) context.Context {
	return panelstore.WithPartition(ctx, partition)
}

// SelectionContext detects changes between page visits, including changes of
// partition with overlapping IDs. It is never used to grant access.
func SelectionContext(ctx context.Context, key, scope string, filters map[string]string) string {
	principal, _ := panel.PrincipalFrom(ctx)
	values := url.Values{
		"panel": {panelstore.Table(ctx, "")}, "resource": {key},
		"principal": {panel.PreferenceKey(principal)}, "scope": {scope},
	}
	if partition, _ := panelstore.Partition(ctx); partition != "" {
		values.Set("partition", partition)
	}
	for field, value := range filters {
		values.Set("filter."+field, value)
	}
	digest := sha256.Sum256([]byte(values.Encode()))
	return hex.EncodeToString(digest[:])
}

// A source provides export generation and its stable audit metadata. Native
// resources additionally use the selected-record and background capabilities.
type source interface {
	Definition() resource.Descriptor
	AuthorizeExport(ctx context.Context) (string, error)
	ExportFormats() []excel.Format
	ExportLimits() (int, int64)
	ExportFields() []string
	Export(
		ctx context.Context, query resource.Query, selection laravelmodel.ExportSelection,
		format excel.Format, scope string, dst io.Writer, limit int,
	) (int, error)
}

// Prepare checks the policy, releases the DB cursor and records the outcome
// before handing the caller a file. A success records generation, not delivery.
func Prepare(ctx context.Context, model laravelmodel.Exportable, req Request, expectedContext string) (*File, error) {
	return prepare(ctx, model, req, expectedContext, Event)
}

func prepare(ctx context.Context, model source, req Request, expectedContext, kind string) (*File, error) {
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
		err = result.generate(ctx, model, req, scope, nil)
	}
	if err != nil && laravelmodel.Journal(ctx) != nil {
		// The request may already be cancelled. Bound the synchronous
		// failure event separately while keeping the trusted identity.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
	}
	if logErr := logOutcome(ctx, model, scope, req, result.Rows, result.Skipped, err, kind); logErr != nil {
		return nil, errors.Join(err, logErr)
	}
	if err != nil {
		return nil, err
	}
	delivered = true
	return result, nil
}

func (f *File) generate(
	ctx context.Context, model source, req Request, scope string, observe func(string, excel.Row),
) error {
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
	// Keep the worker's scratch file accessible only by descriptor. A killed
	// worker cannot run Close, but the OS will release its open descriptors.
	if observe != nil && runtime.GOOS != "windows" {
		if err := os.Remove(tmp.Name()); err != nil {
			return err
		}
		f.unlinked = true
	}
	f.Name = model.Definition().Key + "." + string(req.Format)
	f.ContentType = "text/csv; charset=utf-8"
	if req.Format == excel.XLSX {
		f.ContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	limit, size := model.ExportLimits()
	dst := &boundedFile{file: tmp, remaining: size}
	f.Rows, err = model.Export(ctx, req.query(), req.selection(observe), req.Format, scope, dst, limit)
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

// LogOutcome records the final result under the supplied context. A worker
// calls it in the same writer transaction that publishes the operation.
func LogOutcome(
	ctx context.Context, model laravelmodel.Exportable, scope string, req Request, rows, skipped int, cause error,
) error {
	return logOutcome(ctx, model, scope, req, rows, skipped, cause, Event)
}

func exportFieldsFor(ctx context.Context, model source) ([]string, error) {
	if scoped, ok := model.(laravelmodel.FieldScoped); ok {
		return scoped.ExportFieldsFor(ctx)
	}
	return model.ExportFields(), nil
}

func logOutcome(
	ctx context.Context, model source, scope string, req Request, rows, skipped int, cause error, kind string,
) error {
	journal, actor, source := laravelmodel.ExportJournal(ctx)
	if journal == nil {
		return nil
	}
	event := audit.Event(kind).Subject(model.Definition().Key, "").Actor(actor).Scope(scope).Source(source).Action("export")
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
			fields, err := exportFieldsFor(ctx, model)
			if err != nil {
				return err
			}
			columns = len(fields)
		}
		event = event.Metadata("rows", rows).Metadata("skipped", skipped).Metadata("columns", columns)
	}
	if cause == nil {
		return journal.Log(ctx, event.Outcome(audit.Success))
	}
	outcome := audit.Failure
	if errors.Is(cause, resource.ErrForbidden) {
		outcome = audit.Denied
	}
	return journal.Log(ctx, event.Outcome(outcome))
}
