package crud

import (
	"errors"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) addRelatedLinks(r *web.Request, rows []panelweb.ResourceListRow, records []resource.Record) error {
	parent := h.resource.Definition().Key
	base := panelweb.BasePath(r.Context())
	for _, list := range h.related {
		if err := list.Child.Authorize(r, resource.List); err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				continue
			}
			return err
		}
		child := list.Child.Definition()
		for i, row := range rows {
			if records[i].Trashed {
				continue
			}
			rows[i].Links = append(rows[i].Links, panelweb.ResourceListLink{
				URL: panelweb.URL(base, relatedPath(parent, row.ID, list.Name)), Label: child.Title, Labels: child.Titles,
			})
		}
	}
	return nil
}
