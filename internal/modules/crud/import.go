package crud

import (
	"encoding/json/v2"
	"errors"
	"mime"
	"net/http"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	importPreviewPath = "/import/preview"
	importApplyPath   = "/import/apply"
)

func (h resourceHandler) putImport(r *web.Request, props inertia.Props) error {
	imp, ok := h.importable()
	if !ok {
		return nil
	}
	formats := imp.ImportFormats()
	target := panelweb.MutationURL(r.Context(), h.collectionURL(r)+importPreviewPath)
	if len(formats) == 0 || target == "" {
		return nil
	}
	if _, err := imp.PrepareImport(r); err != nil {
		if errors.Is(err, resource.ErrForbidden) && !errors.Is(err, rbac.ErrUnavailable) {
			return nil
		}
		return err
	}
	props["importPreviewUrl"] = target
	if panelweb.OperationsEnabled(r) && imp.CanQueueImport() {
		props["importQueueUrl"] = target + "/queue"
	}
	if imp.CanApplyImport() {
		props["importApplyUrl"] = panelweb.MutationURL(r.Context(), h.collectionURL(r)+importApplyPath)
	}
	props["importFormats"] = formats
	props["importMaxBytes"] = imp.ImportMaxBytes()
	return nil
}

func (h resourceHandler) previewImport(r *web.Request) *web.Response {
	imp, ok := h.importable()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	preview, err := imp.PrepareImport(r)
	var result importing.Preview
	if err == nil {
		result, err = readImport(r, imp.ImportMaxBytes(), preview)
	}
	if err != nil {
		return h.importError(r, err, importing.Report{})
	}
	return web.JSON(result).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) applyImport(r *web.Request) *web.Response {
	imp, ok := h.importable()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	apply, err := imp.PrepareImportApply(r)
	var report importing.Report
	if err == nil {
		report, err = readImportUpload(r, imp.ImportMaxBytes(), true, apply)
	}
	if err != nil {
		return h.importError(r, err, report)
	}
	return web.JSON(report).WithHeader("Cache-Control", "private, no-store")
}

// Never serialize an arbitrary policy error as a record or form. Diagnostics
// from the import engine have already been restricted to public input fields.
func (h resourceHandler) importError(r *web.Request, err error, report importing.Report) *web.Response {
	var response *web.Response
	var conflict *resource.ConflictError
	var validation *resource.ValidationError
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		response = web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, resource.ErrForbidden):
		response = h.resourceError(r, resource.ErrForbidden)
	case errors.Is(err, resource.ErrNotFound):
		response = h.resourceError(r, resource.ErrNotFound)
	case errors.Is(err, importing.ErrLimit):
		response = panelweb.CodedResponseError(r, http.StatusRequestEntityTooLarge,
			"import_limit", "The import exceeds the configured limits.")
	case errors.Is(err, importing.ErrStale), errors.As(err, &conflict):
		response = importFailure(http.StatusConflict, "import_stale", "Preview the file again before applying it.", report)
	case errors.Is(err, importing.ErrInvalid), errors.As(err, &validation):
		response = importFailure(http.StatusUnprocessableEntity, "invalid_import", "Invalid import file or column mapping.", report)
	default:
		response = web.Fail(err)
	}
	return response.WithHeader("Cache-Control", "private, no-store")
}

func importFailure(status int, code, message string, report importing.Report) *web.Response {
	body := map[string]any{"code": code, "message": message}
	if report.Total > 0 {
		body["report"] = report
	}
	return web.JSON(body).WithStatus(status)
}

// ReadImport decodes one bounded preview upload. The reader is only valid during run.
func ReadImport(
	r *web.Request, limit int64, run func(importing.Request) (importing.Preview, error),
) (importing.Preview, error) {
	return readImport(r, limit, run)
}

func readImport(
	r *web.Request, limit int64, preview func(importing.Request) (importing.Preview, error),
) (importing.Preview, error) {
	return readImportUpload(r, limit, false, func(req importing.ApplyRequest) (importing.Preview, error) {
		return preview(req.Request)
	})
}

// Laravel removes the bounded multipart upload on request completion.
// The apply client sends CSRF in the header, keeping the three-field limit.
func readImportUpload[R any](
	r *web.Request, limit int64, applying bool, run func(importing.ApplyRequest) (R, error),
) (R, error) {
	var zero R
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" || r.URL.RawQuery != "" {
		return zero, importing.ErrInvalid
	}
	var form map[string]any
	if err := r.BindInto(&form); err != nil {
		return zero, importing.ErrInvalid
	}
	var confirmation string
	if applying {
		var ok bool
		confirmation, ok = form["confirmation"].(string)
		if !ok || confirmation == "" {
			return zero, importing.ErrInvalid
		}
	}
	for key, value := range form {
		if applying && key == "confirmation" {
			continue
		}
		if key == "_token" {
			if _, ok := value.(string); !ok {
				return zero, importing.ErrInvalid
			}
		} else if key != "file" && key != "format" && key != "mapping" {
			return zero, importing.ErrInvalid
		}
	}
	upload, ok := form["file"].(*web.Upload)
	if !ok || upload == nil || upload.Size == 0 {
		return zero, importing.ErrInvalid
	}
	if upload.Size > limit {
		return zero, importing.ErrLimit
	}
	format, ok := form["format"].(string)
	if !ok || format == "" {
		return zero, importing.ErrInvalid
	}
	req := importing.Request{Format: excel.Format(format), Size: upload.Size}
	if raw, provided := form["mapping"]; provided {
		// json/v2 rejects duplicate names, including escaped spellings.
		mapping, ok := raw.(string)
		if !ok || json.Unmarshal([]byte(mapping), &req.Mapping) != nil || req.Mapping == nil {
			return zero, importing.ErrInvalid
		}
	}
	file, err := upload.Open()
	if err != nil {
		return zero, err
	}
	defer func() { _ = file.Close() }()
	req.Reader = file
	return run(importing.ApplyRequest{Request: req, Confirmation: confirmation})
}
