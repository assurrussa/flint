package crud

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/tags"
)

func (h resourceHandler) installFormRoutes(module *panelweb.Module) {
	if target, ok := h.resource.(laravelmodel.TagResource); ok && target.HasTags() {
		for _, suffix := range []string{"/create/tags", "/{id}/edit/tags"} {
			module.Routes = append(module.Routes, panelweb.Route{Method: http.MethodPost, Path: h.base + suffix, Handler: h.createTag})
		}
	}
	if editable, ok := h.sections(); ok && editable.HasSections() {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPatch, Path: h.base + "/{id}/sections/{section}", Handler: h.saveSection,
		})
		if editable.HasSectionChoices() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodPost, Path: h.base + "/{id}/sections/{section}/choices", Handler: h.sectionChoices,
			})
		}
	}
	if reactive, ok := h.reactive(); ok {
		if reactive.HasRepeaters() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodGet, Path: h.base + "/{id}/repeater", ReadOnlyView: true, Handler: h.detailGroups,
			})
		}
		if reactive.HasFormPreview() {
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
	if !ok || !reactive.HasFormPreview() || props["submitUrl"] == nil {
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
	if target, ok := h.resource.(laravelmodel.TagResource); ok && m == nil && target.HasTags() {
		modes, err := target.TagModes(r, id)
		if err != nil {
			return err
		}
		putTagModes(r, props, modes)
	}
	props["reactive"] = spec
	return nil
}

type draftRequest struct {
	resource.Mutation
	Search *resource.FormSearch `json:"search,omitempty"`
}

func (h resourceHandler) createTag(r *web.Request) *web.Response {
	target, ok := h.resource.(laravelmodel.TagResource)
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	input, invalid := panelweb.ReadJSON[tags.Request](r)
	if invalid != nil {
		return invalid
	}
	choice, err := target.CreateTag(r, r.PathValue("id"), input)
	if err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(choice)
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

const tagModeKey = "mode"

func putTagModes(r *web.Request, props inertia.Props, modes map[string]tags.Mode) {
	if len(modes) > 0 {
		config := make(map[string]map[string]string, len(modes))
		for key, mode := range modes {
			control := map[string]string{tagModeKey: string(mode), "field": key}
			if mode != tags.OnSave {
				control["url"] = panelweb.MutationURL(r.Context(), r.URL.EscapedPath()+"/tags")
			}
			if mode == tags.Temporary {
				control["draft"] = tags.NewDraft()
			}
			config[key] = control
		}
		props["tagCreation"] = config
	}
}
