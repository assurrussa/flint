package bootstrap

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

const (
	galleryPath    = "/ui-gallery"
	galleryGridKey = "sample-stock"
)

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
			{Method: http.MethodPost, Path: galleryPath + "/stock/preview", Handler: galleryStock(false)},
			{Method: http.MethodPost, Path: galleryPath + "/stock/apply", Handler: galleryStock(true)},
		},
	}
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
