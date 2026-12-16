package staffprofiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/event"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type loadedProfilePayload struct {
	Record   Record   `json:"record"`
	Readable []string `json:"readable"`
	Editable []string `json:"editable"`
	SaveURL  string   `json:"saveUrl,omitempty"`
}

func (h *handler) principal(ctx context.Context) (panel.Principal, error) {
	p, ok := panel.PrincipalFrom(ctx)
	if !ok || !p.Valid() {
		return panel.Principal{}, resource.ErrForbidden
	}
	return p, nil
}

func (h *handler) authorizeEntry(r *web.Request) error {
	actor, err := h.principal(r.Context())
	if err != nil {
		return err
	}
	if h.opts.CanAccess != nil {
		return h.opts.CanAccess(r.Context(), actor)
	}
	return nil
}

func (h *handler) collectionURL(r *web.Request) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), h.path)
}

func (h *handler) recordURL(r *web.Request, id string) string {
	return h.collectionURL(r) + "/" + id
}

func (h *handler) index(r *web.Request) *web.Response {
	actor, err := h.principal(r.Context())
	if err != nil {
		return h.handleError(r, err)
	}
	query, err := h.parseListQuery(r)
	if err != nil {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_query", "Check the search and page number.")
	}
	page, err := h.opts.List(r.Context(), actor, query)
	if err != nil {
		return h.handleError(r, err)
	}
	canMutate := accesscheck.AllowsMutation(r.Context())
	sanitized := make([]ListItem, 0, len(page.Items))
	for _, item := range page.Items {
		if !validTargetID(item.ID) {
			continue
		}
		clean := ListItem{
			ID:       item.ID,
			Name:     item.Name,
			Subtitle: item.Subtitle,
			Values:   h.filterDeclaredValues(item.Values),
			Editable: item.Editable && canMutate,
		}
		sanitized = append(sanitized, clean)
	}
	if page.Page <= 0 {
		page.Page = query.Page
	}
	if page.PageSize <= 0 {
		page.PageSize = query.PageSize
	}
	page.Items = sanitized

	props := inertia.Props{
		"staff":    page,
		"search":   query.Search,
		"fields":   h.fields,
		"title":    h.title,
		"titles":   h.titles,
		"listUrl":  h.collectionURL(r),
		"writable": canMutate,
	}
	if len(h.sections) > 0 {
		props["sections"] = h.sections
	}
	if h.hooks.AdminDirectoryURL != nil {
		if dirURL := h.hooks.AdminDirectoryURL(r); dirURL != "" {
			props["adminDirectoryUrl"] = dirURL
		}
	}
	return inertia.Render(Page, props)
}

func (h *handler) load(r *web.Request) *web.Response {
	actor, err := h.principal(r.Context())
	if err != nil {
		return h.handleError(r, err)
	}
	targetID := r.PathValue("id")
	if !validTargetID(targetID) {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_target", "Invalid employee identifier.")
	}
	payload, err := h.loadAuthorized(r, actor, targetID)
	if err != nil {
		return h.handleError(r, err)
	}
	return web.JSON(payload)
}

func (h *handler) loadAuthorized(r *web.Request, actor panel.Principal, targetID string) (loadedProfilePayload, error) {
	grants, err := h.opts.Authorize(r.Context(), actor, targetID)
	if err != nil {
		return loadedProfilePayload{}, err
	}
	readable, editable := h.resolveGrants(r.Context(), grants)
	if len(readable) == 0 && len(editable) == 0 {
		return loadedProfilePayload{}, resource.ErrForbidden
	}
	rec, err := h.opts.Load(r.Context(), actor, targetID, slices.Clone(readable))
	if err != nil {
		return loadedProfilePayload{}, err
	}
	rec.ID = targetID
	rec.Values = h.filterAllowedValues(rec.Values, readable)

	saveURL := ""
	if len(editable) > 0 {
		saveURL = panelweb.MutationURL(r.Context(), h.recordURL(r, targetID))
	}
	return loadedProfilePayload{
		Record:   rec,
		Readable: readable,
		Editable: editable,
		SaveURL:  saveURL,
	}, nil
}

func (h *handler) save(r *web.Request) *web.Response {
	if !accesscheck.AllowsMutation(r.Context()) {
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	}
	actor, err := h.principal(r.Context())
	if err != nil {
		return h.handleError(r, err)
	}
	targetID := r.PathValue("id")
	if !validTargetID(targetID) {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_target", "Invalid employee identifier.")
	}

	cmd, invalid := panelweb.ReadJSON[struct {
		ExpectedVersion string                     `json:"expectedVersion"`
		Values          map[string]json.RawMessage `json:"values"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if strings.TrimSpace(cmd.ExpectedVersion) == "" || len(cmd.Values) == 0 {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_profile_update",
			"Provide the expected version and at least one field to update.")
	}

	// Enforce credential denylist and declared field allowlist BEFORE calling host callbacks.
	if resp := h.validateSubmittedKeys(r, cmd.Values); resp != nil {
		return resp
	}

	// Re-authorize target and field grants fresh on every PATCH!
	grants, err := h.opts.Authorize(r.Context(), actor, targetID)
	if err != nil {
		return h.handleError(r, err)
	}
	_, editable := h.resolveGrants(r.Context(), grants)
	if len(editable) == 0 {
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	}
	editableFields := make(map[string]Field, len(editable))
	for _, k := range editable {
		editableFields[k] = h.fieldByID[k]
	}
	for key := range cmd.Values {
		if _, allowed := editableFields[key]; !allowed {
			return panelweb.CodedResponseError(r, http.StatusForbidden, "field_forbidden",
				"You do not have permission to edit one or more submitted fields.")
		}
	}

	submitted, decodeProblems, decodeErr := profile.DecodeJSONPatch(cmd.Values, editableFields)
	if decodeErr != nil {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_profile_update",
			"Provide valid typed field values.")
	}

	problems, err := h.validateSubmittedValues(r.Context(), actor, targetID, submitted, decodeProblems)
	if err != nil {
		return h.handleError(r, err)
	}
	if len(problems) > 0 {
		return h.validationResponse(r, problems)
	}

	saveRes, err := h.opts.Save(r.Context(), actor, targetID, SaveInput{
		ExpectedVersion: cmd.ExpectedVersion,
		Values:          submitted.Clone(),
	})
	if err != nil {
		return h.handleSaveError(r, actor, targetID, err)
	}

	changedKeys := slices.Sorted(maps.Keys(submitted))
	if saveRes.Changed {
		if err := h.recordAudit(r.Context(), actor, targetID, saveRes.Version, changedKeys); err != nil {
			slog.ErrorContext(r.Context(), "flint: failed to append staff profile audit entry", "target", targetID, "error", err)
		}
		safeDispatchUpdated(r.Context(), UpdatedEvent{
			ModuleID:    h.id,
			Actor:       actor,
			TargetID:    targetID,
			ChangedKeys: changedKeys,
		})
	}

	fresh, loadErr := h.loadAuthorized(r, actor, targetID)
	if loadErr != nil {
		// Commit succeeded even if target left scope; return minimal safe acknowledgement.
		notice := panelweb.Notice(r, "success", "Staff profile updated.")
		return web.JSON(struct {
			Changed      bool                   `json:"changed"`
			Version      string                 `json:"version,omitempty"`
			Notification *panelweb.Notification `json:"notification,omitempty"`
		}{Changed: saveRes.Changed, Version: saveRes.Version, Notification: notice})
	}
	var notice *panelweb.Notification
	if saveRes.Changed {
		notice = panelweb.Notice(r, "success", "Staff profile updated.")
	}
	return web.JSON(struct {
		Changed      bool                   `json:"changed"`
		Record       Record                 `json:"record"`
		Readable     []string               `json:"readable"`
		Editable     []string               `json:"editable"`
		SaveURL      string                 `json:"saveUrl,omitempty"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Changed:      saveRes.Changed,
		Record:       fresh.Record,
		Readable:     fresh.Readable,
		Editable:     fresh.Editable,
		SaveURL:      fresh.SaveURL,
		Notification: notice,
	})
}

func (h *handler) validateSubmittedKeys(r *web.Request, values map[string]json.RawMessage) *web.Response {
	unknown := make(map[string]string)
	for key := range values {
		if IsReservedField(key) {
			return panelweb.CodedResponseError(r, http.StatusForbidden, "reserved_field",
				"Credential and access fields cannot be edited here.")
		}
		if _, declared := h.fieldByID[key]; !declared {
			unknown[key] = "Unknown field."
		}
	}
	if len(unknown) > 0 {
		return h.validationResponse(r, unknown)
	}
	return nil
}

func (h *handler) validateSubmittedValues(
	ctx context.Context, actor panel.Principal, targetID string, submitted Values, decodeProblems map[string]string,
) (map[string]string, error) {
	problems := maps.Clone(decodeProblems)
	if problems == nil {
		problems = make(map[string]string)
	}
	if h.opts.Validate != nil && len(submitted) > 0 {
		beforeKeys := slices.Sorted(maps.Keys(submitted))
		messages, err := h.opts.Validate(ctx, actor, targetID, submitted)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(beforeKeys, slices.Sorted(maps.Keys(submitted))) {
			return nil, errors.New("flint: staff profile validation modified submitted keys")
		}
		for key, msg := range messages {
			if _, declared := h.fieldByID[key]; !declared || strings.TrimSpace(msg) == "" {
				return nil, fmt.Errorf("flint: invalid staff profile validation error key %q", key)
			}
			problems[key] = msg
		}
	}
	for key := range submitted {
		field := h.fieldByID[key]
		if !field.Required || problems[key] != "" {
			continue
		}
		if isMissingRequiredStaffValue(field, submitted) {
			problems[key] = "This field is required."
		}
	}
	return problems, nil
}

func isMissingRequiredStaffValue(field Field, values Values) bool {
	if values.IsNull(field.Key) {
		return true
	}
	switch field.EffectiveKind() {
	case profile.KindBoolean:
		b, ok := values.Bool(field.Key)
		return !ok || !b
	case profile.KindDate:
		_, ok := values.Date(field.Key)
		return !ok
	default:
		s, ok := values.String(field.Key)
		return !ok || strings.TrimSpace(s) == ""
	}
}

func (h *handler) validationResponse(r *web.Request, problems map[string]string) *web.Response {
	notice := panelweb.Notice(r, "warning", panelweb.CheckFieldsMessage)
	return web.JSON(struct {
		Code         string                 `json:"code"`
		Message      string                 `json:"message"`
		Errors       map[string]string      `json:"errors"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Code:         panelweb.CheckFieldsCode,
		Message:      notice.Message,
		Errors:       problems,
		Notification: notice,
	}).WithStatus(http.StatusUnprocessableEntity)
}

func (h *handler) handleSaveError(r *web.Request, actor panel.Principal, targetID string, err error) *web.Response {
	var conflict *resource.ConflictError
	if errors.Is(err, ErrVersionConflict) || errors.As(err, &conflict) {
		notice := panelweb.Notice(r, "warning", "This staff profile changed since you opened it.")
		var current *Record
		if fresh, loadErr := h.loadAuthorized(r, actor, targetID); loadErr == nil {
			current = &fresh.Record
		}
		return web.JSON(struct {
			Code         string                 `json:"code"`
			Message      string                 `json:"message"`
			Current      *Record                `json:"current,omitempty"`
			Notification *panelweb.Notification `json:"notification,omitempty"`
		}{
			Code:         "record_changed",
			Message:      notice.Message,
			Current:      current,
			Notification: notice,
		}).WithStatus(http.StatusConflict)
	}
	return h.handleError(r, err)
}

func (h *handler) handleError(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, resource.ErrForbidden):
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	case errors.Is(err, resource.ErrNotFound):
		return panelweb.PanelRejection(r, http.StatusNotFound, "The record is no longer available.")
	case errors.Is(err, resource.ErrInvalidQuery):
		return panelweb.PanelRejection(r, http.StatusBadRequest, "Check the search and page number.")
	default:
		return web.Fail(err)
	}
}

func (h *handler) resolveGrants(ctx context.Context, grants FieldGrants) (readable, editable []string) {
	readSet := make(map[string]bool, len(grants.Readable)+len(grants.Editable))
	editSet := make(map[string]bool, len(grants.Editable))
	canMutate := accesscheck.AllowsMutation(ctx)
	for _, key := range grants.Readable {
		if _, ok := h.fieldByID[key]; ok && !IsReservedField(key) {
			readSet[key] = true
		}
	}
	for _, key := range grants.Editable {
		if _, ok := h.fieldByID[key]; ok && !IsReservedField(key) {
			readSet[key] = true
			if canMutate {
				editSet[key] = true
			}
		}
	}
	for _, f := range h.fields {
		if readSet[f.Key] {
			readable = append(readable, f.Key)
		}
		if editSet[f.Key] {
			editable = append(editable, f.Key)
		}
	}
	return readable, editable
}

func (h *handler) filterDeclaredValues(values Values) Values {
	if len(values) == 0 {
		return nil
	}
	out := make(Values, len(h.fields))
	for _, f := range h.fields {
		if v, ok := values[f.Key]; ok && !IsReservedField(f.Key) {
			out[f.Key] = profile.NormalizeWireValue(f, v)
		}
	}
	return out
}

func (h *handler) filterAllowedValues(values Values, allowed []string) Values {
	out := make(Values, len(allowed))
	for _, key := range allowed {
		if !IsReservedField(key) {
			field := h.fieldByID[key]
			out[key] = profile.NormalizeWireValue(field, values[key])
		}
	}
	return out
}

func (h *handler) parseListQuery(r *web.Request) (ListQuery, error) {
	q := ListQuery{
		Search:   strings.TrimSpace(r.URL.Query().Get("search")),
		Page:     1,
		PageSize: h.pageSize,
	}
	if len(q.Search) > 200 || !utf8.ValidString(q.Search) {
		return ListQuery{}, resource.ErrInvalidQuery
	}
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100000 {
			return ListQuery{}, resource.ErrInvalidQuery
		}
		q.Page = n
	}
	if raw := r.URL.Query().Get("perPage"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxPageSize {
			return ListQuery{}, resource.ErrInvalidQuery
		}
		q.PageSize = n
	}
	return q, nil
}

// recordAudit writes a strictly PII-free entry to Config.Journal: only Actor, TargetID, and ChangedKeys.
func (h *handler) recordAudit(
	ctx context.Context, principal panel.Principal, targetID, version string, changedKeys []string,
) error {
	if h.hooks.Journal == nil {
		return nil
	}
	j := h.hooks.Journal()
	if j == nil {
		return nil
	}
	actor := audit.Actor{Namespace: principal.Namespace, Subject: principal.Subject, Kind: "user"}
	if principal.Namespace == panel.AdminNamespace {
		actor.Kind = "admin"
	}
	return j.Append(ctx, audit.Entry{
		Kind:     "staff_profile.updated",
		Resource: h.id,
		RecordID: targetID,
		Action:   "update",
		Source:   audit.Panel,
		Outcome:  audit.Success,
		Revision: version,
		Actor:    actor,
		Metadata: map[string]any{"changed_keys": strings.Join(changedKeys, ",")},
	})
}

func safeDispatchUpdated(ctx context.Context, ev UpdatedEvent) {
	defer func() { _ = recover() }()
	if err := event.Dispatch(ctx, ev); err != nil {
		slog.ErrorContext(ctx, "flint: staff profile updated listener failed", "target", ev.TargetID, "error", err)
	}
}
