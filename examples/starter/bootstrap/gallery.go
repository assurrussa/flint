package bootstrap

import (
	"net/http"

	"github.com/assurrussa/flint"
)

// demoGallery uses the selected client's own controls and local sample data.
// It registers no models, storage or write routes.
func demoGallery() flint.Module {
	const id = "starter.ui-gallery"
	route := flint.Route{Method: http.MethodGet, Path: "/ui-gallery", Page: "Flint/UIGallery"}
	return flint.Module{
		ID: id,
		Routes: []flint.Route{route.WithNavigation(flint.Navigation{
			ID: id, Title: "Component gallery", Titles: map[string]string{"ru": "Галерея компонентов"}, Order: 950,
		})},
	}
}
