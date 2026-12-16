package crud

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) putTitleAction(r *web.Request, props inertia.Props, query resource.Query, canCreate bool) error {
	if !accesscheck.AllowsMutation(r.Context()) {
		return nil
	}
	list := resource.ListContext{Filters: query.Filters}
	if canCreate {
		list.CreateURL = panelweb.ListLocation(h.collectionURL(r)+"/create", query)
	}
	action, err := h.resource.ListTitleAction(r.Context(), list)
	if err != nil || (action.URL == "" && action.Label == "" && len(action.Labels) == 0) {
		return err
	}
	if strings.TrimSpace(action.Label) == "" || (action.URL != "" && !panelweb.LocalURL(action.URL)) {
		return errors.New("resource list action requires a label and an optional local URL")
	}
	props["titleAction"] = action
	return nil
}
