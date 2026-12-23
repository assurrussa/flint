package crud

import (
	"encoding/json"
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
		host, hasHost := compiled.(laravelmodel.QuickCreateHost)
		for _, f := range def.Fields {
			if f.QuickCreate == nil {
				continue
			}
			targetKey := f.QuickCreate.Resource
			target, ok := resources[targetKey]
			if !ok {
				return fmt.Errorf("resource %q field %q: quick create targets unknown resource %q", resKey, f.Key, targetKey)
			}
			if hasHost {
				relType, ok := host.QuickCreateTarget(f.Key)
				if !ok || relType != target.ModelType() {
					return fmt.Errorf(
						"resource %q field %q: quick create requires an editable BelongsTo relation targeting %q",
						resKey, f.Key, targetKey,
					)
				}
			}
			if err := validateQuickCreateFieldList(resKey, f.Key, targetKey, f.QuickCreate.Fields, target.Definition()); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateQuickCreateFieldList(
	resKey, fieldKey, targetKey string, requested []string, targetDef resource.Descriptor,
) error {
	seen := make(map[string]bool, len(requested))
	for _, key := range requested {
		if seen[key] {
			return fmt.Errorf("resource %q field %q: duplicate quick create field %q", resKey, fieldKey, key)
		}
		seen[key] = true
		idx := slices.IndexFunc(targetDef.Fields, func(tf resource.Field) bool { return tf.Key == key })
		if idx < 0 {
			return fmt.Errorf(
				"resource %q field %q: quick create references unknown field %q on %q",
				resKey, fieldKey, key, targetKey,
			)
		}
		if !isQuickCreateField(targetDef.Fields[idx]) {
			return fmt.Errorf(
				"resource %q field %q: quick create field %q on %q must be a creatable scalar field",
				resKey, fieldKey, key, targetKey,
			)
		}
	}
	if len(seen) > 0 {
		for _, tf := range targetDef.Fields {
			if tf.Create && tf.Required && tf.Initial == nil && !seen[tf.Key] {
				return fmt.Errorf(
					"resource %q field %q: quick create on %q omits required field %q",
					resKey, fieldKey, targetKey, tf.Key,
				)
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
	r *web.Request, props inertia.Props, definition resource.Descriptor, op resource.Operation, parentID string,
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
		rawURL := h.collectionURL(r) + "/quick-create/" + url.PathEscape(field.Key)
		if parentID != "" {
			rawURL += "?parent=" + url.QueryEscape(parentID)
		}
		submitURL := panelweb.MutationURL(r.Context(), rawURL)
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

	parentID := r.URL.Query().Get("parent")
	canCreateParent := field.Create && h.resource.Authorize(r, resource.Create) == nil
	canUpdateParent := field.Update && h.authorizeQuickCreateUpdate(r, parentID)
	if !canCreateParent && !canUpdateParent {
		return h.resourceError(r, resource.ErrForbidden)
	}
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		canWriteCreate := canCreateParent && scoped.AuthorizeFieldAccess(r, "", field.Key, resource.Create) == nil
		canWriteUpdate := canUpdateParent && scoped.AuthorizeFieldAccess(r, parentID, field.Key, resource.Update) == nil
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
	if hasNonScalarQuickCreateFields(mutation) {
		return panelweb.CodedResponseError(
			r, http.StatusBadRequest, "invalid_request", "Only scalar fields are supported in quick create.",
		)
	}
	targetDef := target.Definition()
	allowedFields := selectQuickCreateFields(targetDef.Fields, field.QuickCreate.Fields)
	if err := validateQuickCreateMutation(mutation.Values, allowedFields); err != nil {
		return h.resourceError(r, err)
	}
	th := handlerFor(target, h.resources, targetDef, "/"+targetDef.Key)
	record, err := target.Create(r, mutation)
	if err != nil {
		return th.resourceError(r, err)
	}
	label := h.resolveQuickCreateLabel(r, field.Key, targetDef, record)
	return web.JSON(map[string]any{
		"id":           record.ID,
		"label":        label,
		"notification": panelweb.Notice(r, "success", "Record created."),
	}).WithStatus(http.StatusCreated)
}

func hasNonScalarQuickCreateFields(m resource.Mutation) bool {
	return len(m.Uploads) > 0 || len(m.StoredFiles) > 0 ||
		len(m.PivotValues) > 0 || len(m.Repeaters) > 0 ||
		len(m.Removed) > 0 || len(m.Expected) > 0 ||
		m.Snapshot != "" || m.Revision != "" || m.WizardRevision != ""
}

func (h resourceHandler) resolveQuickCreateLabel(
	r *web.Request, fieldKey string, targetDef resource.Descriptor, record resource.Record,
) string {
	if host, ok := h.resource.(laravelmodel.QuickCreateHost); ok {
		if resolved, err := host.QuickCreateLabel(r, fieldKey, record.ID); err == nil && resolved != "" {
			return resolved
		}
		return record.ID
	}
	if targetDef.Presentation != nil && targetDef.Presentation.TitleField != "" {
		if v, ok := record.Values[targetDef.Presentation.TitleField].(string); ok && v != "" {
			return v
		}
	}
	return record.ID
}

func (h resourceHandler) authorizeQuickCreateUpdate(r *web.Request, parentID string) bool {
	if parentID != "" {
		_, err := h.resource.Form(r, parentID, resource.Update)
		return err == nil
	}
	return h.resource.Authorize(r, resource.Update) == nil
}

func validateQuickCreateMutation(values map[string]json.RawMessage, allowed []resource.Field) error {
	allowedKeys := make(map[string]bool, len(allowed))
	for _, f := range allowed {
		allowedKeys[f.Key] = true
	}
	for key := range values {
		if !allowedKeys[key] {
			return &resource.ValidationError{
				Fields: map[string]string{"_form": "Unknown field."},
			}
		}
	}
	return nil
}
