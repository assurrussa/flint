package crud

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type quickCreateForm struct {
	Resource      string                       `json:"resource"`
	Title         string                       `json:"title"`
	Titles        map[string]string            `json:"titles,omitempty"`
	SubmitURL     string                       `json:"submitUrl"`
	Fields        []resource.Field             `json:"fields"`
	Choices       map[string][]resource.Choice `json:"choices,omitempty"`
	InitialValues map[string]any               `json:"initialValues,omitempty"`
}

func validateQuickCreates(resources map[string]laravelmodel.Compiled) error {
	for resKey, compiled := range resources {
		def := compiled.Definition()
		for _, f := range def.Fields {
			if f.QuickCreate == nil {
				continue
			}
			targetKey := f.QuickCreate.Resource
			target, ok := resources[targetKey]
			if !ok {
				return fmt.Errorf("resource %q field %q: quick create targets unknown resource %q", resKey, f.Key, targetKey)
			}
			targetDef := target.Definition()
			for _, key := range f.QuickCreate.Fields {
				idx := slices.IndexFunc(targetDef.Fields, func(tf resource.Field) bool { return tf.Key == key })
				if idx < 0 {
					return fmt.Errorf(
						"resource %q field %q: quick create references unknown field %q on %q",
						resKey, f.Key, key, targetKey,
					)
				}
				tf := targetDef.Fields[idx]
				if !tf.Create || tf.Upload != nil || tf.Gallery != nil || tf.RelationMany {
					return fmt.Errorf(
						"resource %q field %q: quick create field %q on %q must be a creatable scalar field",
						resKey, f.Key, key, targetKey,
					)
				}
			}
		}
	}
	return nil
}

func hasQuickCreateFields(fields []resource.Field) bool {
	for _, f := range fields {
		if f.QuickCreate != nil {
			return true
		}
	}
	return false
}

func (h resourceHandler) putQuickCreate(
	r *web.Request, props inertia.Props, definition resource.Descriptor, op resource.Operation,
) error {
	if props["submitUrl"] == nil || !accesscheck.AllowsMutation(r.Context()) {
		return nil
	}
	var forms map[string]quickCreateForm
	for _, field := range definition.Fields {
		if field.QuickCreate == nil {
			continue
		}
		if (op == resource.Create && !field.Create) || (op == resource.Update && !field.Update) {
			continue
		}
		target, ok := h.resources[field.QuickCreate.Resource]
		if !ok {
			continue
		}
		targetRecord, err := target.CreateForm(r, nil)
		if errors.Is(err, resource.ErrForbidden) {
			continue
		}
		if err != nil {
			return err
		}
		targetDef := target.Definition()
		th := handlerFor(target, h.resources, targetDef, "/"+targetDef.Key)
		localizedDef, err := th.formDescriptorFor(r, "", resource.Create)
		if err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				continue
			}
			return err
		}
		qcFields := selectQuickCreateFields(localizedDef.Fields, field.QuickCreate.Fields)
		if len(qcFields) == 0 {
			continue
		}
		submitURL := panelweb.MutationURL(r.Context(), h.collectionURL(r)+"/quick-create/"+url.PathEscape(field.Key))
		if submitURL == "" {
			continue
		}
		if forms == nil {
			forms = make(map[string]quickCreateForm)
		}
		forms[field.Key] = quickCreateForm{
			Resource:      localizedDef.Key,
			Title:         localizedDef.Title,
			Titles:        localizedDef.Titles,
			SubmitURL:     submitURL,
			Fields:        qcFields,
			Choices:       filterQuickCreateChoices(targetRecord.Choices, qcFields),
			InitialValues: filterQuickCreateInitialValues(targetRecord.Values, qcFields),
		}
	}
	if len(forms) > 0 {
		props["quickCreateForms"] = forms
	}
	return nil
}

func selectQuickCreateFields(all []resource.Field, requested []string) []resource.Field {
	if len(requested) > 0 {
		out := make([]resource.Field, 0, len(requested))
		for _, key := range requested {
			idx := slices.IndexFunc(all, func(f resource.Field) bool { return f.Key == key })
			if idx >= 0 && isQuickCreateField(all[idx]) {
				out = append(out, all[idx])
			}
		}
		return out
	}
	out := make([]resource.Field, 0, len(all))
	for _, f := range all {
		if isQuickCreateField(f) {
			out = append(out, f)
		}
	}
	return out
}

func isQuickCreateField(f resource.Field) bool {
	return f.Create && f.Upload == nil && f.Gallery == nil && !f.RelationMany
}

func filterQuickCreateChoices(
	choices map[string][]resource.Choice, fields []resource.Field,
) map[string][]resource.Choice {
	if len(choices) == 0 {
		return nil
	}
	out := make(map[string][]resource.Choice)
	for _, f := range fields {
		if items, ok := choices[f.Key]; ok {
			out[f.Key] = items
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func filterQuickCreateInitialValues(values map[string]any, fields []resource.Field) map[string]any {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]any)
	for _, f := range fields {
		if val, ok := values[f.Key]; ok {
			out[f.Key] = val
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (h resourceHandler) quickCreate(r *web.Request) *web.Response {
	if !accesscheck.AllowsMutation(r.Context()) {
		return h.resourceError(r, resource.ErrForbidden)
	}
	fieldKey := r.PathValue("field")
	def := h.resource.Definition()
	idx := slices.IndexFunc(def.Fields, func(f resource.Field) bool { return f.Key == fieldKey })
	if idx < 0 || def.Fields[idx].QuickCreate == nil {
		return h.resourceError(r, resource.ErrNotFound)
	}
	field := def.Fields[idx]

	canCreateParent := h.resource.Authorize(r, resource.Create) == nil
	canUpdateParent := h.resource.Authorize(r, resource.Update) == nil
	if !canCreateParent && !canUpdateParent {
		return h.resourceError(r, resource.ErrForbidden)
	}
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		canWriteCreate := canCreateParent && scoped.AuthorizeFieldAccess(r, "", field.Key, resource.Create) == nil
		canWriteUpdate := canUpdateParent && scoped.AuthorizeFieldAccess(r, "", field.Key, resource.Update) == nil
		if !canWriteCreate && !canWriteUpdate {
			return h.resourceError(r, resource.ErrForbidden)
		}
	}

	target, ok := h.resources[field.QuickCreate.Resource]
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	mutation, invalid := panelweb.ReadJSON[resource.Mutation](r)
	if invalid != nil {
		return invalid
	}
	if len(mutation.Uploads) > 0 || len(mutation.StoredFiles) > 0 {
		return panelweb.CodedResponseError(
			r, http.StatusBadRequest, "invalid_request", "File uploads are not supported in quick create.",
		)
	}
	targetDef := target.Definition()
	th := handlerFor(target, h.resources, targetDef, "/"+targetDef.Key)
	record, err := target.Create(r, mutation)
	if err != nil {
		return th.resourceError(r, err)
	}

	label := record.ID
	if host, ok := h.resource.(laravelmodel.QuickCreateHost); ok {
		if resolved, err := host.QuickCreateLabel(r, field.Key, record.ID); err == nil && resolved != "" {
			label = resolved
		}
	}
	if label == record.ID && targetDef.Presentation != nil && targetDef.Presentation.TitleField != "" {
		if v, ok := record.Values[targetDef.Presentation.TitleField].(string); ok && v != "" {
			label = v
		}
	}
	return web.JSON(map[string]any{
		"id":           record.ID,
		"label":        label,
		"notification": panelweb.Notice(r, "success", "Record created."),
	}).WithStatus(http.StatusCreated)
}
