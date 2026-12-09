package crud

import (
	"net/http"
	"net/url"
	"path"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

type richTextImageOption struct {
	ID    string                     `json:"id"`
	Label string                     `json:"label"`
	URL   string                     `json:"url"`
	Kind  resource.RichTextMediaKind `json:"kind,omitempty"`
}

func (h resourceHandler) putRichTextImages(r *web.Request, props inertia.Props, record resource.Record) {
	if len(record.RichTextImages) == 0 || props["submitUrl"] == nil {
		return
	}
	choices := make(map[string][]richTextImageOption, len(record.RichTextImages))
	for field, items := range record.RichTextImages {
		choices[field] = h.richTextMediaOptions(r, record.ID, field, items)
	}
	props["richTextImages"] = choices
}

func (h resourceHandler) richTextMediaOptions(
	r *web.Request, id, field string, items []resource.RichTextImage,
) []richTextImageOption {
	options := make([]richTextImageOption, 0, len(items))
	base := h.recordURL(r, id) + "/richtext-images/" + url.PathEscape(field)
	for _, media := range items {
		options = append(options, richTextImageOption{
			ID: media.ID, Label: media.Label, URL: base + "/" + url.PathEscape(media.ID), Kind: media.Kind,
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
	return web.JSON(map[string]any{"items": h.richTextMediaOptions(r, id, field, items)}).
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
	response := web.DiskFile(storage.From(r).Disk(image.Disk), image.Key).
		WithHeader("Content-Disposition", "inline").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "private, no-store")
	if image.Kind == resource.RichTextVideo {
		mediaType := "video/mp4"
		if strings.EqualFold(path.Ext(image.Key), ".webm") {
			mediaType = "video/webm"
		}
		response = response.WithHeader("Content-Type", mediaType)
	}
	return response
}
