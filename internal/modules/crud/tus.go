package crud

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

var receiptPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type tusStatusResponse struct {
	Ready      bool   `json:"ready"`
	Processing string `json:"processing,omitempty"`
	CopyURL    string `json:"copyUrl,omitempty"`
}

type tusOptions struct {
	resource.TusClient
	StatusURL        string                       `json:"statusUrl"`
	ProcessingStatus bool                         `json:"processingStatus,omitempty"`
	Pending          *resource.PendingReplacement `json:"pending,omitempty"`
}

func (h resourceHandler) tusField(key string) *resource.Upload {
	for _, field := range h.fileFields {
		if field.Key == key && field.Upload.Mode == resource.TUS && field.Update {
			return field.Upload
		}
	}

	return nil
}

func (h resourceHandler) uploadTarget(id, field string) resource.UploadTarget {
	return resource.UploadTarget{Resource: strings.TrimPrefix(h.base, "/"), RecordID: id, Field: field}
}

func (h resourceHandler) putTusProps(r *web.Request, props inertia.Props, id string, definition resource.Descriptor) error {
	if !h.hasTUS {
		return nil
	}
	updatable := make(map[string]bool, len(definition.Fields))
	for _, f := range definition.Fields {
		if f.Update {
			updatable[f.Key] = true
		}
	}
	options := make(map[string]tusOptions)
	for _, field := range h.fileFields {
		if field.Upload.Mode != resource.TUS || !updatable[field.Key] {
			continue
		}
		uploadTarget := h.uploadTarget(id, field.Key)
		config, err := field.Upload.Resumable.Prepare(r, uploadTarget)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if !safeTusEndpoint(config.Endpoint) || config.ChunkSize <= 0 {
			return errors.New("invalid configuration for resumable file uploads")
		}
		target := panelweb.MutationURL(r, h.recordURL(r, id)+"/files/"+url.PathEscape(field.Key)+"/tus-status")
		if target == "" {
			continue
		}
		// A disabled processing strategy must not hide existing results.
		_, processing := field.Upload.Resumable.(resource.UploadProcessing)
		pending, err := pendingReplacement(r, field.Upload.Resumable, uploadTarget)
		if err != nil {
			return err
		}
		option := tusOptions{TusClient: config, StatusURL: target, ProcessingStatus: processing}
		if pending.Receipt != "" {
			option.Pending = &pending
		}
		options[field.Key] = option
	}
	props["tusUploads"] = options
	return nil
}

func pendingReplacement(
	ctx context.Context, provider resource.ResumableUpload, target resource.UploadTarget,
) (resource.PendingReplacement, error) {
	var empty resource.PendingReplacement
	tracker, ok := provider.(resource.UploadReplacementTracking)
	if !ok {
		return empty, nil
	}
	replacement, err := tracker.PendingReplacement(ctx, target)
	if errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrForbidden) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	if !receiptPattern.MatchString(replacement.Receipt) || replacement.ExpiresAt.IsZero() {
		return empty, nil
	}
	return replacement, nil
}

func safeTusEndpoint(endpoint string) bool {
	u, err := url.ParseRequestURI(endpoint)
	return err == nil && strings.HasPrefix(endpoint, "/") && !strings.HasPrefix(endpoint, "//") &&
		!strings.Contains(u.Path, "\\") && u.RawQuery == "" && u.Fragment == ""
}

func resolveCompleted(
	ctx context.Context, settings *resource.Upload, target resource.UploadTarget, receipt string,
) (string, error) {
	ready, err := resolveCompletedFile(ctx, settings, target, receipt)
	return ready.Key, err
}

func resolveCompletedFile(
	ctx context.Context, settings *resource.Upload, target resource.UploadTarget, receipt string,
) (resource.CompletedUpload, error) {
	if !receiptPattern.MatchString(receipt) {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	object, err := settings.Resumable.Resolve(ctx, target, receipt)
	if err != nil {
		return resource.CompletedUpload{}, err
	}
	if object.Size <= 0 || object.Size > settings.MaxBytes || !slices.Contains(settings.MediaTypes, object.MediaType) ||
		!fs.ValidPath(object.Key) || !strings.HasPrefix(object.Key, settings.Directory+"/") || strings.Contains(object.Key, "\\") {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	return object, nil
}

func (h resourceHandler) resolveReceipts(
	r *web.Request, op resource.Operation, mutation resource.Mutation,
) (resource.Mutation, *web.Response) {
	if len(mutation.Uploads) == 0 {
		return mutation, nil
	}
	var zero resource.Mutation
	if op != resource.Update || !h.hasTUS || len(mutation.Uploads) > len(h.fileFields) {
		return zero, h.resourceError(r, uploadReceiptFailure("_form"))
	}
	id := r.PathValue("id")
	record, err := h.resource.Form(r, id, resource.Update)
	if err != nil {
		return zero, h.resourceError(r, err)
	}
	if record.Revision != "" && record.Revision != mutation.Revision {
		return zero, h.resourceError(r, &resource.ConflictError{Current: record})
	}
	mutation.StoredFiles = make(map[string]string, len(mutation.Uploads))
	mutation.ProcessFiles = make(map[string]bool, len(mutation.Uploads))
	scoped, hasPolicy := h.fieldScoped()
	hasPolicy = hasPolicy && scoped.HasFieldPolicy()
	for key, receipt := range mutation.Uploads {
		if _, duplicate := mutation.Values[key]; duplicate {
			return zero, h.resourceError(r, &resource.ValidationError{Fields: map[string]string{key: "Send one value for this field."}})
		}
		settings := h.tusField(key)
		if settings == nil {
			return zero, h.resourceError(r, uploadReceiptFailure("_form"))
		}
		if hasPolicy {
			if err := scoped.AuthorizeFieldAccess(r, record.ID, key, resource.Update); err != nil {
				return zero, h.resourceError(r, err)
			}
		}
		stored, err := resolveCompletedFile(r, settings, h.uploadTarget(record.ID, key), receipt)
		if err != nil {
			if errors.Is(err, resource.ErrUploadPending) || errors.Is(err, resource.ErrNotFound) ||
				errors.Is(err, resource.ErrForbidden) {
				return zero, h.resourceError(r, uploadReceiptFailure(key))
			}
			return zero, h.resourceError(r, err)
		}
		mutation.StoredFiles[key] = stored.Key
		mutation.ProcessFiles[key] = stored.Process
	}
	return mutation, nil
}

func uploadReceiptFailure(key string) error {
	return &resource.ValidationError{Fields: map[string]string{key: "The upload is not ready to attach."}}
}

func (h resourceHandler) tusStatus(r *web.Request) *web.Response {
	field := r.PathValue("field")
	settings := h.tusField(field)
	if settings == nil {
		return web.Abort(http.StatusNotFound)
	}
	record, err := h.resource.Form(r, r.PathValue("id"), resource.Update)
	if err != nil {
		return h.resourceError(r, err)
	}
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		if err := scoped.AuthorizeFieldAccess(r, record.ID, field, resource.Update); err != nil {
			return h.resourceError(r, err)
		}
	}
	input, invalid := panelweb.ReadJSON[struct {
		Receipt string `json:"receipt"`
	}](r)
	if invalid != nil {
		return invalid
	}
	target := h.uploadTarget(record.ID, field)
	var original string
	if input.Receipt == "" {
		if _, ok := settings.Resumable.(resource.UploadProcessing); !ok {
			return web.Abort(http.StatusNotFound)
		}
		mediaCap, ok := h.media()
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		original, err = mediaCap.FileKey(r, record.ID, field)
	} else {
		original, err = resolveCompleted(r, settings, target, input.Receipt)
	}
	switch {
	case errors.Is(err, resource.ErrUploadPending):
		return web.JSON(tusStatusResponse{}).WithStatus(http.StatusAccepted).WithHeader("Cache-Control", "no-store")
	case err != nil:
		return h.resourceError(r, err)
	}
	body := tusStatusResponse{Ready: true}
	result, err := h.processingResult(r, settings, target, original)
	if err != nil {
		// The separate derivative must not make an otherwise valid original
		// impossible to attach. A saved-file status read can report the error.
		if input.Receipt == "" {
			return h.resourceError(r, err)
		}
	} else {
		body.Processing = result.State
		if result.State == resource.ProcessingReady && input.Receipt == "" {
			body.CopyURL = h.recordURL(r, record.ID) + "/files/" + url.PathEscape(field) + "?variant=processed"
		}
	}
	return web.JSON(body).WithHeader("Cache-Control", "no-store")
}
