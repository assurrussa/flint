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
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

func (h resourceHandler) putRichTextImages(r *web.Request, props inertia.Props, record resource.Record) {
	if len(record.RichTextImages) == 0 || props["submitUrl"] == nil {
		return
	}
	choices := make(map[string][]richTextImageOption, len(record.RichTextImages))
	for field, items := range record.RichTextImages {
		options := make([]richTextImageOption, 0, len(items))
		base := h.recordURL(r, record.ID) + "/richtext-images/" + url.PathEscape(field)
		for _, image := range items {
			options = append(options, richTextImageOption{ID: image.ID, Label: image.Label, URL: base + "/" + url.PathEscape(image.ID)})
		}
		choices[field] = options
	}
	props["richTextImages"] = choices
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
	return web.DiskFile(storage.From(r).Disk(image.Disk), image.Key).
		WithHeader("Content-Disposition", "inline").
		WithHeader("Cache-Control", "private, no-store")
}
