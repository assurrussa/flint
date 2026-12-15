package crud

import (
	"errors"
	"net/http"
	"net/url"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

func sectionURLs(r *web.Request, target string, state *laravelmodel.SectionState) {
	for key, d := range state.Sections {
		d.SaveURL = panelweb.MutationURL(r.Context(), target+"/sections/"+url.PathEscape(key))
		state.Sections[key] = d
	}
}

// EditSection supplies the same descriptor to a custom page as to the stock editor.
func EditSection(r *web.Request, model laravelmodel.Compiled, id, key string) (resource.SectionDescriptor, error) {
	editable, ok := model.(laravelmodel.SectionEditable)
	if !ok || !editable.HasSections() {
		return resource.SectionDescriptor{}, resource.ErrNotFound
	}
	record, state, err := editable.EditSections(r, id)
	if err != nil {
		return resource.SectionDescriptor{}, err
	}
	if state == nil {
		return resource.SectionDescriptor{}, resource.ErrForbidden
	}
	target := panelweb.URL(panelweb.BasePath(r.Context()), "/"+model.Definition().Key+"/"+url.PathEscape(record.ID))
	sectionURLs(r, target, state)
	d, ok := state.Sections[key]
	if !ok {
		return resource.SectionDescriptor{}, resource.ErrNotFound
	}
	return d, nil
}

func (h resourceHandler) saveSection(r *web.Request) *web.Response {
	editable, ok := h.sections()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	input, invalid := panelweb.ReadJSON[laravelmodel.SectionInput](r)
	if invalid != nil {
		return invalid
	}
	id := r.PathValue("id")
	result, err := editable.SaveSection(r, id, r.PathValue("section"), input)
	if err != nil {
		conflict, ok := errors.AsType[*laravelmodel.SectionConflictError](err)
		if !ok || errors.Is(err, rbac.ErrUnavailable) {
			return h.resourceError(r, err)
		}
		sectionURLs(r, h.recordURL(r, id), conflict.Current)
		return web.JSON(struct {
			Code    string                     `json:"code"`
			Message string                     `json:"message"`
			State   *laravelmodel.SectionState `json:"sectionState"`
		}{"section_changed", "This section changed since you opened it.", conflict.Current}).WithStatus(http.StatusConflict)
	}
	if result.State != nil {
		sectionURLs(r, h.recordURL(r, id), result.State)
	}
	return web.JSON(result)
}
