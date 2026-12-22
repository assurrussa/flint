package bootstrap

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	galleryPath    = "/ui-gallery"
	galleryGridKey = "sample-stock"
	choicesKey     = "choices"
)

// Fixed public examples let the gallery use the actual editor without
// granting read or write access to a resource.
func gallerySlug() map[string]any {
	field := fields.Slug("slug", "Slug", fields.Editable(),
		fields.SlugFrom("title", "uid", "code"), fields.SlugPrefix("/products/"))
	return map[string]any{
		"field": field,
		"sources": []flint.Field{
			fields.Text("title", "Title", fields.Labels(map[string]string{"ru": "Название"})),
			fields.Text("uid", "UID"),
			fields.Text("code", "Code", fields.Labels(map[string]string{"ru": "Код"})),
		},
		choicesKey: map[string]string{
			"title": field.Slug.Suggest("Desk Lamp"),
			"uid":   field.Slug.Suggest("1248"),
			"code":  field.Slug.Suggest("LMP-84"),
		},
	}
}

// The stock calculator authorizes both requests through the panel.
// It only changes the sample table in this browser, never the catalogue.
func demoGallery() flint.Module {
	const id = "starter.ui-gallery"
	route := flint.Route{Method: http.MethodGet, Path: galleryPath, Page: "Flint/UIGallery"}
	return flint.Module{
		ID: id,
		Share: func(r *web.Request, state *flint.PanelState) error {
			if state.Destination == id {
				state.Props["galleryGridKey"] = galleryGridKey
				state.Props["gallerySlug"] = gallerySlug()
				state.Props["gallerySearch"] = flint.PanelURL(r, galleryPath+"/choices")
				state.Props["galleryCommand"] = map[string]string{
					"preview": flint.PanelMutationURL(r, galleryPath+"/stock/preview"),
					"apply":   flint.PanelMutationURL(r, galleryPath+"/stock/apply"),
				}
			}
			return nil
		},
		Routes: []flint.Route{
			route.WithNavigation(flint.Navigation{
				ID: id, Title: "Component gallery", Titles: map[string]string{"ru": "Галерея компонентов"}, Order: 950,
			}),
			flint.Get(galleryPath+"/choices", galleryChoices),
			{Method: http.MethodPost, Path: galleryPath + "/stock/preview", Handler: galleryStock(false)},
			{Method: http.MethodPost, Path: galleryPath + "/stock/apply", Handler: galleryStock(true)},
		},
	}
}

// The search example has no access to the host's product catalog.
func galleryChoices(r *web.Request) *web.Response {
	term := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	items := make([]map[string]string, 0, 3)
	for _, label := range []string{"LT-002", "NB-018", "DM-105"} {
		if term != "" && strings.Contains(strings.ToLower(label), term) {
			items = append(items, map[string]string{"value": label, "label": label})
		}
	}
	return web.JSON(map[string]any{choicesKey: items})
}

var galleryRequestID = regexp.MustCompile("^[0-9a-f]{32}$")

func galleryStock(apply bool) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		var input struct {
			Quantity  int    `json:"quantity"`
			Version   string `json:"version"`
			RequestID string `json:"requestId"`
		}
		body := http.MaxBytesReader(nil, r.Body, 2048)
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			return web.Abort(http.StatusBadRequest)
		}
		if input.Quantity < 1 || input.Quantity > 100 {
			return web.JSON(map[string]any{"errors": map[string]string{demoQuantityKey: "Enter a quantity from 1 to 100."}}).
				WithStatus(http.StatusUnprocessableEntity)
		}
		const current = 24
		// A comparison value, not a credential. Both steps recompute the entire result.
		version := fmt.Sprintf("stock-%d-%d", current, input.Quantity)
		if !apply {
			return web.JSON(map[string]any{"version": version, "summary": fmt.Sprintf("LT-002 · %d → %d", current, input.Quantity)})
		}
		if !galleryRequestID.MatchString(input.RequestID) {
			return web.Abort(http.StatusBadRequest)
		}
		if input.Version != version {
			return web.JSON(map[string]bool{"applied": false}).WithStatus(http.StatusConflict)
		}
		return web.JSON(map[string]bool{"applied": true})
	}
}
