package crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (h relationHandler) form(r *web.Request) *web.Response {
	id := r.PathValue("id")
	record, err := h.manager.Form(r, h.parentID, id)
	if err != nil {
		return h.resourceError(r, err)
	}
	op := resource.Create
	if id != "" {
		op = resource.Update
	}
	definition, err := h.formDescriptorFor(db.Writer(r), record.ID, op)
	if err != nil {
		return h.resourceError(r, err)
	}
	if parentFields := h.manager.ParentFields(); len(parentFields) > 0 {
		definition.Fields = slices.DeleteFunc(definition.Fields, func(f resource.Field) bool {
			return slices.Contains(parentFields, f.Key)
		})
	}
	definition.Filters = nil
	target := h.tabURL + "/records"
	if id == "" {
		props := h.createProps(r, record, definition, target)
		if err := h.putReactive(r, props, record, h.manager); err != nil {
			return h.resourceError(r, err)
		}
		return relationJSON(props)
	}
	record.CanDelete = false
	props, err := h.editProps(r, record, definition, target+"/"+url.PathEscape(record.ID))
	if err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putReactive(r, props, record, h.manager); err != nil {
		return h.resourceError(r, err)
	}
	return relationJSON(props)
}

// Multipart preflight and resumable receipt resolution run before the final
// write. Both must authorize the child through the same parent as the write.
type relatedUploadTarget struct {
	laravelmodel.Compiled
	laravelmodel.MediaResource
	manager  laravelmodel.Manager
	parentID string
}

func (t relatedUploadTarget) Form(ctx context.Context, id string, _ resource.Operation) (resource.Record, error) {
	return t.manager.Form(ctx, t.parentID, id)
}

func (t relatedUploadTarget) PreflightUpload(
	ctx context.Context, id string, _ resource.Operation, mutation resource.Mutation,
) error {
	err := t.manager.PreflightUpload(ctx, t.parentID, id, mutation)
	return t.formError(err)
}

func (t relatedUploadTarget) formError(err error) error {
	var conflict *resource.ConflictError
	if errors.As(err, &conflict) {
		for _, key := range t.manager.ParentFields() {
			delete(conflict.Current.Values, key)
		}
		conflict.Current.CanDelete = false
	}
	return err
}

func (h relationHandler) save(r *web.Request) *web.Response {
	id := r.PathValue("id")
	op := resource.Create
	if id != "" {
		op = resource.Update
	}
	media, _ := h.media()
	target := relatedUploadTarget{
		Compiled: h.resource, MediaResource: media, manager: h.manager, parentID: h.parentID,
	}
	h.resource = target
	mutation, invalid := h.readFormMutation(r, op)
	if invalid != nil {
		return invalid
	}
	var err error
	message := "Record created."
	if op == resource.Create {
		_, err = h.manager.Create(r, h.parentID, mutation)
	} else {
		var outcome resource.UpdateOutcome
		outcome, err = h.manager.Update(r, h.parentID, id, mutation)
		message = ""
		if outcome.Changed {
			message = "Record updated."
		}
	}
	if err != nil {
		return h.resourceError(r, target.formError(err))
	}
	return relationSaved(r, message)
}

func (h relationHandler) attach(r *web.Request) *web.Response {
	request, invalid := panelweb.ReadJSON[struct {
		IDs   []string                   `json:"ids"`
		Pivot map[string]json.RawMessage `json:"pivot,omitempty"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if err := h.manager.AttachWithPivot(r, h.parentID, request.IDs, request.Pivot); err != nil {
		return h.resourceError(r, err)
	}
	return relationSaved(r, "Records attached.")
}

func (h relationHandler) updatePivot(r *web.Request) *web.Response {
	request, invalid := panelweb.ReadJSON[struct {
		Pivot map[string]json.RawMessage `json:"pivot"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if err := h.manager.UpdatePivot(r, h.parentID, r.PathValue("id"), request.Pivot); err != nil {
		return h.resourceError(r, err)
	}
	return relationSaved(r, "Relation updated.")
}

func (h relationHandler) detach(r *web.Request) *web.Response {
	if err := h.manager.Detach(r, h.parentID, r.PathValue("id")); err != nil {
		return h.resourceError(r, err)
	}
	return relationSaved(r, "Record detached.")
}

func relationSaved(r *web.Request, message string) *web.Response {
	response := map[string]any{"saved": true}
	if message != "" {
		response["notification"] = panelweb.Notice(r, "success", message)
	}
	return relationJSON(response)
}
