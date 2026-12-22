package crud

import (
	"net/http"
	"net/url"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	fileProcessingStatusSuffix = "/processing-status"
	fileProcessingRetrySuffix  = "/processing-retry"
)

type fileProcessingOptions struct {
	StatusURL string `json:"statusUrl"`
	RetryURL  string `json:"retryUrl,omitempty"`
}

type fileProcessingResponse struct {
	Processing string `json:"processing"`
	CopyURL    string `json:"copyUrl,omitempty"`
	Retryable  bool   `json:"retryable,omitempty"`
}

func managedReadableFile(field resource.Field) bool {
	return field.Read && field.Upload != nil && field.Upload.Processing != nil
}

func installFileProcessingRoutes(module *panelweb.Module, h resourceHandler, path string) {
	if !slices.ContainsFunc(h.fileFields, managedReadableFile) {
		return
	}
	base := path + "/{id}/files/{field}"
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodPost, Path: base + fileProcessingStatusSuffix, Handler: h.fileProcessingStatus},
		panelweb.Route{Method: http.MethodPost, Path: base + fileProcessingRetrySuffix, Handler: h.retryFileProcessing},
	)
}

func (h resourceHandler) putFileProcessing(r *web.Request, props inertia.Props, record resource.Record) {
	options := make(map[string]fileProcessingOptions)
	for _, field := range h.fileFields {
		value, ok := record.Values[field.Key].(string)
		if !managedReadableFile(field) || !ok || value == "" {
			continue
		}
		base := h.processingFileURL(r, record.ID, field.Key)
		entry := fileProcessingOptions{StatusURL: panelweb.MutationURL(r.Context(), base+fileProcessingStatusSuffix)}
		if entry.StatusURL == "" {
			continue
		}
		if _, ok := field.Upload.Processing.(resource.FileProcessingRetry); ok {
			entry.RetryURL = panelweb.MutationURL(r.Context(), base+fileProcessingRetrySuffix)
		}
		options[field.Key] = entry
	}
	if len(options) > 0 {
		props["fileProcessing"] = options
	}
}

func (h resourceHandler) processingFileURL(r *web.Request, id, field string) string {
	return h.recordURL(r, id) + "/files/" + url.PathEscape(field)
}

func (h resourceHandler) authorizedProcessingFile(
	r *web.Request, target resource.UploadTarget,
) (*resource.Upload, string, error) {
	for _, field := range h.fileFields {
		if field.Key != target.Field || !managedReadableFile(field) {
			continue
		}
		mediaCap, ok := h.media()
		if !ok {
			return nil, "", resource.ErrNotFound
		}
		ctx := db.Writer(r)
		if err := mediaCap.AuthorizeEditRow(ctx, target.RecordID); err != nil {
			return nil, "", err
		}
		key, err := mediaCap.FileKey(ctx, target.RecordID, target.Field)
		return field.Upload, key, err
	}
	return nil, "", resource.ErrNotFound
}

func (h resourceHandler) fileProcessingStatus(r *web.Request) *web.Response {
	target := h.uploadTarget(r.PathValue("id"), r.PathValue("field"))
	field, key, err := h.authorizedProcessingFile(r, target)
	if err != nil {
		return h.resourceError(r, err)
	}
	status, err := h.managedResult(r, field, target, key, "")
	if err != nil {
		return h.resourceError(r, err)
	}
	_, canRetry := field.Processing.(resource.FileProcessingRetry)
	retryable := canRetry && status.State == resource.ProcessingFailed
	if status.State == "" {
		status, err = legacyProcessingResult(r, field, target, key)
		if err != nil {
			return h.resourceError(r, err)
		}
	}
	response := fileProcessingResponse{Processing: status.State, Retryable: retryable}
	if status.State == resource.ProcessingReady {
		response.CopyURL = h.processingFileURL(r, target.RecordID, target.Field) + "?variant=processed"
	}
	return web.JSON(response).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) retryFileProcessing(r *web.Request) *web.Response {
	target := h.uploadTarget(r.PathValue("id"), r.PathValue("field"))
	field, key, err := h.authorizedProcessingFile(r, target)
	if err != nil {
		return h.resourceError(r, err)
	}
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		if err := scoped.AuthorizeFieldAccess(db.Writer(r), target.RecordID, target.Field, resource.Update); err != nil {
			return h.resourceError(r, err)
		}
	}
	retry, ok := field.Processing.(resource.FileProcessingRetry)
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	status, err := h.managedResult(r, field, target, key, "")
	if err != nil {
		return h.resourceError(r, err)
	}
	if status.State != resource.ProcessingFailed {
		return web.Abort(http.StatusConflict).WithHeader("Cache-Control", "private, no-store")
	}
	if err := retry.RetryFile(db.Writer(r), target, key); err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string]bool{"accepted": true}).WithStatus(http.StatusAccepted).
		WithHeader("Cache-Control", "private, no-store")
}
