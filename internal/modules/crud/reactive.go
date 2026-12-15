package crud

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) installFormRoutes(module *panelweb.Module) {
	if editable, ok := h.sections(); ok && editable.HasSections() {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPatch, Path: h.base + "/{id}/sections/{section}", Handler: h.saveSection,
		})
	}
	if reactive, ok := h.reactive(); ok {
		if reactive.HasRepeaters() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodGet, Path: h.base + "/{id}/repeater", ReadOnlyView: true, Handler: h.detailGroups,
			})
		}
		if reactive.HasReactiveForm() {
			for _, suffix := range []string{"/create/preview", "/{id}/edit/preview"} {
				module.Routes = append(module.Routes, panelweb.Route{Method: http.MethodPost, Path: h.base + suffix, Handler: h.preview})
			}
		}
	}
}

func (h resourceHandler) detailGroups(r *web.Request) *web.Response {
	reactive, ok := h.reactive()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	form, err := reactive.DetailGroups(r, r.PathValue("id"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(map[string]any{"repeaters": form.Repeaters, "rows": form.Initial.Rows})
}

func (h resourceHandler) putReactive(r *web.Request, props inertia.Props, record resource.Record, m laravelmodel.Manager) error {
	reactive, ok := h.reactive()
	if !ok || !reactive.HasReactiveForm() || props["submitUrl"] == nil {
		return nil
	}
	var spec *resource.ReactiveForm
	var err error
	id := r.PathValue("id")
	if m == nil {
		spec, err = reactive.ReactiveForm(r, id, record)
	} else {
		spec, err = m.ReactiveForm(r, r.PathValue("parent"), id, record)
	}
	if err != nil {
		return err
	}
	spec.URL = panelweb.MutationURL(r.Context(), r.URL.EscapedPath()+"/preview")
	props["reactive"] = spec
	return nil
}

type draftRequest struct {
	resource.Mutation
	Search *resource.FormSearch `json:"search,omitempty"`
}

func (h resourceHandler) preview(r *web.Request) *web.Response {
	return h.readPreview(r, nil)
}

func (h relationHandler) preview(r *web.Request) *web.Response {
	return h.readPreview(r, h.manager)
}

func (h resourceHandler) readPreview(r *web.Request, m laravelmodel.Manager) *web.Response {
	input, invalid := panelweb.ReadJSON[draftRequest](r)
	if invalid != nil {
		return invalid
	}
	var preview resource.FormPreview
	var err error
	id := r.PathValue("id")
	if m == nil {
		reactive, ok := h.reactive()
		if !ok {
			return h.resourceError(r, resource.ErrNotFound)
		}
		preview, err = reactive.PreviewForm(r, id, input.Mutation, input.Search)
	} else {
		preview, err = m.PreviewForm(r, r.PathValue("parent"), id, input.Mutation, input.Search)
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(preview)
}
