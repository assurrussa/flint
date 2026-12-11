package crud

import (
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

type richTextImageOption struct {
	ID         string                     `json:"id"`
	Label      string                     `json:"label"`
	URL        string                     `json:"url"`
	RetryURL   string                     `json:"retryUrl,omitempty"`
	Processing string                     `json:"processing,omitempty"`
	Kind       resource.RichTextMediaKind `json:"kind,omitempty"`
	Managed    bool                       `json:"managed,omitempty"`
}

func (h resourceHandler) putRichTextImages(r *web.Request, props inertia.Props, record resource.Record) {
	if len(record.RichTextImages) == 0 || props["submitUrl"] == nil {
		return
	}
	choices := make(map[string][]richTextImageOption, len(record.RichTextImages))
	videoChoices := make(map[string]string)
	for field, items := range record.RichTextImages {
		choices[field] = h.richTextMediaOptions(r, record.ID, field, items)
		declaration, video := richTextVideoField(h.resources, h.uploadTarget(record.ID, field))
		if video != nil && h.resources[declaration.RichTextUpload.Resource].Authorize(r, resource.List) == nil {
			videoChoices[field] = h.recordURL(r, record.ID) + "/richtext-images/" + url.PathEscape(field)
		}
	}
	props["richTextImages"] = choices
	if len(videoChoices) != 0 {
		props["richTextVideoChoices"] = videoChoices
	}
}

func (h resourceHandler) richTextMediaOptions(
	r *web.Request, id, field string, items []resource.RichTextImage,
) []richTextImageOption {
	options := make([]richTextImageOption, 0, len(items))
	base := h.recordURL(r, id) + "/richtext-images/" + url.PathEscape(field)
	for _, media := range items {
		options = append(options, richTextImageOption{
			ID: media.ID, Label: media.Label, URL: base + "/" + url.PathEscape(media.ID), Kind: media.Kind, Managed: media.Managed,
		})
	}
	return options
}

func (h resourceHandler) richTextImageOptions(r *web.Request) *web.Response {
	id, field := r.PathValue("id"), r.PathValue("field")
	var items []resource.RichTextImage
	var err error
	if mediaID := r.URL.Query().Get("id"); mediaID != "" {
		if !resource.ValidRichTextImageID(mediaID) {
			return web.Abort(http.StatusNotFound)
		}
		var item resource.RichTextImage
		item, err = h.resource.RichTextImage(r, id, field, mediaID)
		items = []resource.RichTextImage{item}
	} else {
		items, err = h.resource.RichTextImageOptions(r, id, field)
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	options := h.richTextMediaOptions(r, id, field, items)
	body := map[string]any{"items": options}
	slot := h.uploadTarget(id, field)
	for i, item := range items {
		if item.Kind != resource.RichTextVideo {
			continue
		}
		result, err := h.resource.ProcessedRichTextVideo(r, slot, item)
		if err != nil {
			// The public choice is the already authorized original. A failed status
			// read grants no access to a derivative and must not hide the original.
			options[i].Processing = "unavailable"
			continue
		}
		options[i].Processing = result.State
		if result.State == resource.ProcessingFailed {
			declaration, video := richTextVideoField(h.resources, slot)
			if video != nil {
				_, legacy := video.InlineVideo.(resource.UploadProcessingRetry)
				_, managed := video.Processing.(resource.FileProcessingRetry)
				if (managed || legacy) && AuthorizeRichTextVideo(r, h.resources, slot, declaration) == nil {
					options[i].RetryURL = options[i].URL + "/retry"
				}
			}
		}
	}
	if declaration, video := richTextVideoField(h.resources, slot); video != nil && r.URL.Query().Get("id") == "" {
		if err := AuthorizeRichTextVideo(r, h.resources, slot, declaration); err == nil {
			pending, err := video.InlineVideo.PendingAttachments(r, slot)
			if err != nil {
				return h.resourceError(r, err)
			}
			body["pending"] = pending
		}
	}
	return web.JSON(body).
		WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) richTextImage(r *web.Request) *web.Response {
	id := r.PathValue("image")
	if !resource.ValidRichTextImageID(id) {
		return web.Abort(http.StatusNotFound)
	}
	image, err := h.resource.RichTextImage(r, r.PathValue("id"), r.PathValue("field"), id)
	if err != nil {
		return h.resourceError(r, err)
	}
	if variant := r.URL.Query().Get("variant"); variant != "" && variant != primaryFileVariant {
		if variant != "compressed" {
			return web.Abort(http.StatusNotFound)
		}
		result, err := h.resource.ProcessedRichTextVideo(r, h.uploadTarget(r.PathValue("id"), r.PathValue("field")), image)
		if err != nil {
			return h.resourceError(r, err)
		}
		if result.State != resource.ProcessingReady {
			return web.Abort(http.StatusNotFound)
		}
		image.Key = result.Key
	}
	response := web.DiskFile(storage.From(r).Disk(image.Disk), image.Key).
		WithHeader("Content-Disposition", "inline").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "private, no-store")
	if image.Kind == resource.RichTextVideo {
		response = response.WithHeader("Content-Type", resource.RichTextMediaMIME(image.Key))
	}
	return response
}
