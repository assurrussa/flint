package crud

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type detailAttachmentOption struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	URL          string `json:"url"`
	Kind         string `json:"kind,omitempty"`
	OpenInNewTab bool   `json:"openInNewTab,omitempty"`
}

func (h resourceHandler) hasDetailAttachments(r *web.Request) bool {
	scoped, hasPolicy := h.fieldScoped()
	hasPolicy = hasPolicy && scoped.HasFieldPolicy()
	for _, field := range h.detailFields {
		if hasPolicy && scoped.AuthorizeFieldAccess(r, "", field.Key, resource.List) != nil {
			continue
		}
		target := h.resources[field.RichTextUpload.Resource]
		if target.Authorize(r, resource.List) == nil {
			return true
		}
	}
	for _, field := range h.galleryFields {
		if hasPolicy && scoped.AuthorizeFieldAccess(r, "", field.Key, resource.List) != nil {
			continue
		}
		target := h.resources[field.Gallery.Resource]
		if target.Authorize(r, resource.List) == nil {
			return true
		}
	}
	return false
}

func (h resourceHandler) detailAttachments(r *web.Request) *web.Response {
	mediaCap, ok := h.media()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	parentID := r.PathValue("id")
	if err := mediaCap.AuthorizeDetailRow(r, parentID); err != nil {
		return h.resourceError(r, err)
	}
	items := make([]detailAttachmentOption, 0)
	seen := make(map[[2]string]bool)
	var err error
	items, err = h.appendDetailRichTextAttachments(r, parentID, items, seen)
	if err != nil {
		return h.resourceError(r, err)
	}
	items, err = h.appendDetailGalleryAttachments(r, parentID, items, seen)
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(map[string]any{"items": items}).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) appendDetailRichTextAttachments(
	r *web.Request, parentID string, items []detailAttachmentOption, seen map[[2]string]bool,
) ([]detailAttachmentOption, error) {
	scoped, hasPolicy := h.fieldScoped()
	hasPolicy = hasPolicy && scoped.HasFieldPolicy()
	for _, field := range h.detailFields {
		if hasPolicy {
			err := scoped.AuthorizeFieldAccess(r, parentID, field.Key, resource.List)
			if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		binding := field.RichTextUpload
		target, ok := h.resources[binding.Resource].(laravelmodel.MediaResource)
		if !ok {
			continue
		}
		found, err := target.DetailAttachments(r, parentID, *binding, "", 0)
		switch {
		case errors.Is(err, resource.ErrForbidden), errors.Is(err, resource.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		for _, item := range found {
			key := [2]string{binding.Resource, item.ID}
			if seen[key] {
				continue
			}
			seen[key] = true
			kind := detailAttachmentKind(item)
			items = append(items, detailAttachmentOption{
				ID: field.Key + ":" + item.ID, Label: item.Label, Kind: kind,
				URL:          h.recordURL(r, parentID) + "/detail-attachments/" + url.PathEscape(field.Key) + "/" + url.PathEscape(item.ID),
				OpenInNewTab: kind == "" && binding.OpenDetailImagesInNewTab,
			})
		}
	}
	return items, nil
}

func (h resourceHandler) appendDetailGalleryAttachments(
	r *web.Request, parentID string, items []detailAttachmentOption, seen map[[2]string]bool,
) ([]detailAttachmentOption, error) {
	capRes, ok := h.galleryCap()
	if !ok {
		return items, nil
	}
	for _, field := range h.galleryFields {
		state, err := capRes.LoadGallery(r.Context(), parentID, field.Key)
		switch {
		case errors.Is(err, resource.ErrForbidden), errors.Is(err, resource.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		for _, item := range state.Items {
			key := [2]string{field.Gallery.Resource, item.ID}
			if seen[key] {
				continue
			}
			seen[key] = true
			kind := item.Kind
			if kind == "image" {
				kind = ""
			}
			items = append(items, detailAttachmentOption{
				ID:    field.Key + ":" + item.ID,
				Label: item.Label,
				Kind:  kind,
				URL:   h.recordURL(r, parentID) + "/detail-attachments/" + url.PathEscape(field.Key) + "/" + url.PathEscape(item.ID),
			})
		}
	}
	return items, nil
}

func detailAttachmentKind(item laravelmodel.DetailAttachment) string {
	if strings.HasPrefix(item.MIME, "video/") {
		return "video"
	}
	if strings.HasPrefix(item.MIME, "image/") {
		return ""
	}
	return "file"
}

func (h resourceHandler) detailAttachment(r *web.Request) *web.Response {
	mediaCap, ok := h.media()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	parentID, id := r.PathValue("id"), r.PathValue("attachment")
	if err := mediaCap.AuthorizeDetailRow(r, parentID); err != nil {
		return h.resourceError(r, err)
	}
	if resp := h.serveRichTextDetailAttachment(r, parentID, id); resp != nil {
		return resp
	}
	if resp := h.serveGalleryDetailAttachment(r, parentID, id); resp != nil {
		return resp
	}
	return web.Abort(http.StatusNotFound)
}

func (h resourceHandler) serveRichTextDetailAttachment(r *web.Request, parentID, id string) *web.Response {
	for _, field := range h.detailFields {
		if field.Key != r.PathValue("field") {
			continue
		}
		if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
			if err := scoped.AuthorizeFieldAccess(r, parentID, field.Key, resource.List); err != nil {
				return h.resourceError(r, err)
			}
		}
		binding := field.RichTextUpload
		target, ok := h.resources[binding.Resource].(laravelmodel.MediaResource)
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		items, err := target.DetailAttachments(r, parentID, *binding, id, 1)
		if err != nil {
			return h.resourceError(r, err)
		}
		if len(items) != 1 {
			return web.Abort(http.StatusNotFound)
		}
		return serveDetailAttachmentItem(r, items[0], false)
	}
	return nil
}

func (h resourceHandler) serveGalleryDetailAttachment(r *web.Request, parentID, id string) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return nil
	}
	for _, field := range h.galleryFields {
		if field.Key != r.PathValue("field") {
			continue
		}
		item, err := capRes.GalleryItemFile(r.Context(), parentID, field.Key, id)
		if err != nil {
			return h.resourceError(r, err)
		}
		return serveDetailAttachmentItem(r, item, true)
	}
	return nil
}

func serveDetailAttachmentItem(r *web.Request, item laravelmodel.DetailAttachment, noSniff bool) *web.Response {
	disk := storage.From(r).Disk(item.Disk)
	var response *web.Response
	if item.MIME == "" {
		response = web.DiskDownload(disk, item.Key, item.Label)
	} else {
		response = web.DiskFile(disk, item.Key).
			WithHeader("Content-Type", item.MIME).
			WithHeader("Content-Disposition", "inline")
	}
	response = response.WithHeader("Cache-Control", "private, no-store")
	if noSniff {
		response = response.WithHeader("X-Content-Type-Options", "nosniff")
	}
	return response
}
