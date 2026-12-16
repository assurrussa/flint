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
	for _, field := range h.detailFields {
		target := h.resources[field.RichTextUpload.Resource]
		if target.Authorize(r, resource.List) == nil {
			return true
		}
	}
	for _, field := range h.galleryFields {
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
	for _, field := range h.detailFields {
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
			return h.resourceError(r, err)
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
	if capRes, ok := h.galleryCap(); ok {
		for _, field := range h.galleryFields {
			state, err := capRes.LoadGallery(r.Context(), parentID, field.Key)
			switch {
			case errors.Is(err, resource.ErrForbidden), errors.Is(err, resource.ErrNotFound):
				continue
			case err != nil:
				return h.resourceError(r, err)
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
	}
	return web.JSON(map[string]any{"items": items}).WithHeader("Cache-Control", "private, no-store")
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
	for _, field := range h.detailFields {
		if field.Key != r.PathValue("field") {
			continue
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
		item := items[0]
		disk := storage.From(r).Disk(item.Disk)
		var response *web.Response
		if item.MIME == "" {
			response = web.DiskDownload(disk, item.Key, item.Label)
		} else {
			response = web.DiskFile(disk, item.Key).
				WithHeader("Content-Type", item.MIME).
				WithHeader("Content-Disposition", "inline")
		}
		return response.WithHeader("Cache-Control", "private, no-store")
	}
	if capRes, ok := h.galleryCap(); ok {
		for _, field := range h.galleryFields {
			if field.Key != r.PathValue("field") {
				continue
			}
			item, err := capRes.GalleryItemFile(r.Context(), parentID, field.Key, id)
			if err != nil {
				return h.resourceError(r, err)
			}
			disk := storage.From(r).Disk(item.Disk)
			var response *web.Response
			if item.MIME == "" {
				response = web.DiskDownload(disk, item.Key, item.Label)
			} else {
				response = web.DiskFile(disk, item.Key).
					WithHeader("Content-Type", item.MIME).
					WithHeader("Content-Disposition", "inline")
			}
			return response.WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
		}
	}
	return web.Abort(http.StatusNotFound)
}
