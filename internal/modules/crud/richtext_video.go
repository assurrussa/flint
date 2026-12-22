package crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// RichTextVideoSettings derives the transport slot from the attachment's create field.
func RichTextVideoSettings(
	resources map[string]laravelmodel.Compiled, source laravelmodel.Compiled, field resource.Field,
) *resource.Upload {
	binding := field.RichTextUpload
	if binding == nil || !field.Update || !field.Read {
		return nil
	}
	file := attachmentUpload(source, resources[binding.Resource], binding)
	if file == nil || file.InlineVideo == nil {
		return nil
	}
	video := *file
	video.Mode, video.Resumable, video.MediaTypes = resource.TUS, file.InlineVideo, []string{"video/mp4"}
	return &video
}

func richTextVideoField(
	resources map[string]laravelmodel.Compiled, slot resource.UploadTarget,
) (resource.Field, *resource.Upload) {
	parent := resources[slot.Resource]
	if parent != nil {
		for _, field := range parent.Definition().Fields {
			if field.Key == slot.Field {
				return field, RichTextVideoSettings(resources, parent, field)
			}
		}
	}
	return resource.Field{}, nil
}

// AuthorizeRichTextVideo checks the saved parent and the target resource independently.
func AuthorizeRichTextVideo(
	ctx context.Context, resources map[string]laravelmodel.Compiled, slot resource.UploadTarget, field resource.Field,
) error {
	parent := resources[slot.Resource]
	parentMedia, ok := parent.(laravelmodel.MediaResource)
	if !ok {
		return resource.ErrNotFound
	}
	if err := parent.Authorize(ctx, resource.List); err != nil {
		return err
	}
	if err := parentMedia.AuthorizeEditRow(ctx, slot.RecordID); err != nil {
		return err
	}
	if scoped, ok := parent.(laravelmodel.FieldScoped); ok && scoped.HasFieldPolicy() {
		if err := scoped.AuthorizeFieldAccess(ctx, slot.RecordID, slot.Field, resource.Update); err != nil {
			return err
		}
	}
	target := resources[field.RichTextUpload.Resource]
	if err := target.Authorize(ctx, resource.List); err != nil {
		return err
	}
	return target.Authorize(ctx, resource.Create)
}

// CompleteRichTextVideo commits one attachment while leaving the document untouched.
func CompleteRichTextVideo(
	ctx context.Context, resources map[string]laravelmodel.Compiled, slot resource.UploadTarget,
	receipt string, background bool,
) (string, error) {
	field, video := richTextVideoField(resources, slot)
	if video == nil {
		return "", resource.ErrNotFound
	}
	binding := field.RichTextUpload
	if background && !binding.BackgroundCreate {
		return "", resource.ErrForbidden
	}
	if err := AuthorizeRichTextVideo(ctx, resources, slot, field); err != nil {
		return "", err
	}
	stored, err := resolveCompletedFile(ctx, video, slot, receipt)
	if err != nil {
		return "", err
	}
	id, err := video.InlineVideo.CommitAttachment(ctx, slot, receipt, func(ctx context.Context, name string) (string, error) {
		if err := AuthorizeRichTextVideo(ctx, resources, slot, field); err != nil {
			return "", err
		}
		parent, err := json.Marshal(slot.RecordID)
		if err != nil {
			return "", err
		}
		mutation := resource.Mutation{
			Values:       map[string]json.RawMessage{binding.ParentField: parent},
			StoredFiles:  map[string]string{binding.FileField: stored.Key},
			ProcessFiles: map[string]bool{binding.FileField: stored.Process},
		}
		applyFilenameDefault(&mutation, video.FilenameField, name)
		record, err := resources[binding.Resource].Create(ctx, mutation)
		return record.ID, err
	})
	if err != nil {
		return "", err
	}
	return binding.IDPrefix + id, nil
}

func (h resourceHandler) richTextVideoStatus(r *web.Request) *web.Response {
	slot := h.uploadTarget(r.PathValue("id"), r.PathValue("field"))
	field, video := richTextVideoField(h.resources, slot)
	if video == nil {
		return web.Abort(http.StatusNotFound)
	}
	ctx := db.Writer(r)
	if err := AuthorizeRichTextVideo(ctx, h.resources, slot, field); err != nil {
		return h.resourceError(r, err)
	}
	input, invalid := panelweb.ReadJSON[struct {
		Receipt string `json:"receipt"`
	}](r)
	if invalid != nil {
		return invalid
	}
	_, err := resolveCompleted(ctx, video, slot, input.Receipt)
	if errors.Is(err, resource.ErrUploadPending) {
		return web.JSON(tusStatusResponse{}).WithStatus(http.StatusAccepted).WithHeader("Cache-Control", "no-store")
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(tusStatusResponse{Ready: true}).WithHeader("Cache-Control", "no-store")
}

func (h resourceHandler) confirmRichTextVideo(r *web.Request) *web.Response {
	input, invalid := panelweb.ReadJSON[struct {
		Receipt string `json:"receipt"`
	}](r)
	if invalid != nil {
		return invalid
	}
	slot := h.uploadTarget(r.PathValue("id"), r.PathValue("field"))
	id, err := CompleteRichTextVideo(db.Writer(r), h.resources, slot, input.Receipt, false)
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string]string{"id": id}).WithHeader("Cache-Control", "no-store")
}

func (h resourceHandler) retryRichTextVideo(r *web.Request) *web.Response {
	ctx := db.Writer(r)
	slot := h.uploadTarget(r.PathValue("id"), r.PathValue("field"))
	field, video := richTextVideoField(h.resources, slot)
	if video == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := AuthorizeRichTextVideo(ctx, h.resources, slot, field); err != nil {
		return h.resourceError(r, err)
	}
	mediaCap, ok := h.media()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	item, err := mediaCap.RichTextImage(ctx, slot.RecordID, slot.Field, r.PathValue("image"))
	if err != nil {
		return h.resourceError(r, err)
	}
	status, managed, err := mediaCap.ProcessedRichTextVideo(ctx, slot, item)
	if err != nil {
		return h.resourceError(r, err)
	}
	if status.State != resource.ProcessingFailed {
		return web.Abort(http.StatusConflict)
	}
	retry, err := h.richTextVideoRetry(ctx, field.RichTextUpload, video, slot, item, managed)
	if err != nil {
		return h.resourceError(r, err)
	}
	if err := retry(); err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string]bool{"accepted": true}).WithStatus(http.StatusAccepted).WithHeader("Cache-Control", "no-store")
}

func (h resourceHandler) richTextVideoRetry(
	ctx context.Context, binding *resource.RichTextAttachmentUpload, video *resource.Upload,
	slot resource.UploadTarget, item resource.RichTextImage, managed bool,
) (func() error, error) {
	if managed {
		retry, ok := video.Processing.(resource.FileProcessingRetry)
		if !ok || !item.Managed {
			return nil, resource.ErrNotFound
		}
		id, found := strings.CutPrefix(item.ID, binding.IDPrefix)
		if !found || id == "" {
			return nil, resource.ErrNotFound
		}
		target := resource.UploadTarget{Resource: binding.Resource, RecordID: id, Field: binding.FileField}
		targetMedia, ok := h.resources[target.Resource].(laravelmodel.MediaResource)
		if !ok {
			return nil, resource.ErrNotFound
		}
		if err := targetMedia.AuthorizeEditRow(ctx, target.RecordID); err != nil {
			return nil, err
		}
		return func() error { return retry.RetryFile(ctx, target, item.Key) }, nil
	}
	if retry, ok := video.InlineVideo.(resource.UploadProcessingRetry); ok {
		return func() error { return retry.RetryProcessing(ctx, slot, item.Key) }, nil
	}
	return nil, resource.ErrNotFound
}

func installRichTextVideoRoutes(module *panelweb.Module, h resourceHandler, path string, definition resource.Descriptor) {
	for _, field := range definition.Fields {
		if field.RichTextUpload == nil {
			continue
		}
		base := path + "/{id}/richtext-images/{field}"
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodPost, Path: base + "/video/status", Handler: h.richTextVideoStatus},
			panelweb.Route{Method: http.MethodPost, Path: base + "/video/confirm", Handler: h.confirmRichTextVideo},
			panelweb.Route{Method: http.MethodPost, Path: base + "/{image}/retry", Handler: h.retryRichTextVideo},
		)
		return
	}
}
