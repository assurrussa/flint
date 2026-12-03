package flint

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

const (
	resourceProp  = "resource"
	recordProp    = "record"
	formComponent = "Flint/Resources/Form"
)

type resourceHandler struct {
	resource laravelmodel.Compiled
	base     string
}

type resourcePage struct {
	resource.Descriptor
	URL       string `json:"url"`
	CanCreate bool   `json:"canCreate"`
}

type listRow struct {
	ID        string         `json:"id"`
	Values    map[string]any `json:"values"`
	EditURL   string         `json:"editUrl,omitempty"`
	DeleteURL string         `json:"deleteUrl,omitempty"`
	Revision  string         `json:"revision,omitempty"`
}

func (h resourceHandler) index(r *web.Request) *web.Response {
	query, err := listQuery(r)
	if err != nil {
		if err := h.resource.Authorize(r, resource.List); err != nil {
			return h.resourceError(r, err)
		}

		return h.invalidListQuery(r)
	}

	page, err := h.resource.List(r, query)
	if errors.Is(err, resource.ErrInvalidQuery) {
		return h.invalidListQuery(r)
	}
	if err != nil {
		return h.resourceError(r, err)
	}

	definition := h.resource.Definition()
	rows := make([]listRow, 0, len(page.Records))
	for _, record := range page.Records {
		row := listRow{ID: record.ID, Values: record.Values}
		if record.CanUpdate {
			row.EditURL = h.recordURL(record.ID) + "/edit"
		}
		if record.CanDelete && (!definition.Versioned || record.Revision != "") {
			row.DeleteURL = h.recordURL(record.ID)
			row.Revision = record.Revision
		}

		rows = append(rows, row)
	}

	props := inertia.Props{
		resourceProp: resourcePage{Descriptor: definition, URL: h.base, CanCreate: page.CanCreate},
		"rows":       rows,
		"filters":    query.Filters,
		"page":       page.Page,
		"pageSize":   page.PageSize,
		"total":      page.Total,
	}
	deliverFormFeedback(r, props)
	if page.PageSize > 0 && page.Total >= 0 && page.Page > 0 && page.Page <= 1+max(0, page.Total-1)/page.PageSize {
		refreshNotice(r, props, "info", "Data refreshed.")
	}

	return inertia.Render("Flint/Resources/Index", props)
}

func (h resourceHandler) invalidListQuery(r *web.Request) *web.Response {
	const code = "invalid_filters"
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return codedResponseError(r, http.StatusBadRequest, code, "Check the filters and page number.")
	}

	props := inertia.Props{
		"status":   http.StatusBadRequest,
		"code":     code,
		"resetUrl": h.base,
	}
	refreshNotice(r, props, "error", "Check the filters and page number.")
	return inertia.Render("Flint/Error", props).WithStatus(http.StatusBadRequest)
}

func refreshNotice(r *web.Request, props inertia.Props, kind, message string) {
	if r.Header.Get("X-Inertia") == "" || r.Header.Get("X-Flint-Refresh") != "1" {
		return
	}
	notice := panelNotice(r, kind, message)
	if r.HasSession() {
		flashPanelNotice(r, notice)
	} else {
		props["refreshNotification"] = notice
	}
}

func listQuery(r *web.Request) (resource.Query, error) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return resource.Query{}, resource.ErrInvalidQuery
	}
	query := resource.Query{Page: 1, Filters: make(map[string]string)}
	if value := params.Get("page"); value != "" {
		page, err := strconv.Atoi(value)
		if err != nil || page < 1 {
			return resource.Query{}, resource.ErrInvalidQuery
		}

		query.Page = page
	}

	for name, values := range params {
		if key, ok := strings.CutPrefix(name, "filter."); ok {
			if len(values) != 1 {
				return resource.Query{}, resource.ErrInvalidQuery
			}

			query.Filters[key] = values[0]
		}
	}

	return query, nil
}

func (h resourceHandler) createForm(r *web.Request) *web.Response {
	if _, err := h.resource.Form(r, "", resource.Create); err != nil {
		return h.resourceError(r, err)
	}

	props := inertia.Props{
		resourceProp: resourcePage{Descriptor: h.resource.Definition(), URL: h.base, CanCreate: true},
		"mode":       "create",
		"submitUrl":  h.base,
	}
	deliverFormFeedback(r, props)
	return inertia.Render(formComponent, props)
}

func (h resourceHandler) editForm(r *web.Request) *web.Response {
	record, err := h.resource.Form(r, r.PathValue("id"), resource.Update)
	if err != nil {
		return h.resourceError(r, err)
	}

	props := inertia.Props{
		resourceProp: resourcePage{Descriptor: h.resource.Definition(), URL: h.base},
		recordProp:   record,
		"mode":       "edit",
		"submitUrl":  h.recordURL(record.ID),
	}
	if record.CanDelete {
		props["deleteUrl"] = h.recordURL(record.ID)
	}

	deliverFormFeedback(r, props)
	return inertia.Render(formComponent, props)
}

func (h resourceHandler) recordURL(id string) string {
	return h.base + "/" + url.PathEscape(id)
}

func (h resourceHandler) create(r *web.Request) *web.Response {
	mutation, err := readPanelJSON[resource.Mutation](r)
	if err != nil {
		return err
	}

	if _, err := h.resource.Create(r, mutation); err != nil {
		return h.resourceError(r, err)
	}

	return mutationSuccess(r, h.base, "Record created.")
}

func (h resourceHandler) update(r *web.Request) *web.Response {
	mutation, invalid := readPanelJSON[resource.Mutation](r)
	if invalid != nil {
		return invalid
	}

	outcome, err := h.resource.UpdateWithOutcome(r, r.PathValue("id"), mutation)
	if err != nil {
		return h.resourceError(r, err)
	}

	if outcome.Changed {
		return mutationSuccess(r, h.base, "Record updated.")
	}
	return mutationSuccess(r, h.base, "")
}

func (h resourceHandler) delete(r *web.Request) *web.Response {
	mutation, err := readPanelJSON[resource.Mutation](r)
	if err != nil {
		return err
	}

	if len(mutation.Values) != 0 {
		return codedResponseError(r, http.StatusBadRequest, "delete_values", "A delete request cannot contain field values.")
	}

	if err := h.resource.Delete(r, r.PathValue("id"), mutation.Revision); err != nil {
		return h.resourceError(r, err)
	}

	return mutationSuccess(r, h.base, "Record deleted.")
}

func readPanelJSON[T any](r *web.Request) (T, *web.Response) {
	var zero T
	const maxBody = 1 << 20
	body := &io.LimitedReader{R: r.Body, N: maxBody + 1}
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	var input *T
	var extra json.RawMessage
	err := decoder.Decode(&input)
	if err == nil && input != nil {
		err = decoder.Decode(&extra)
	}

	if body.N == 0 {
		return zero, codedResponseError(r, http.StatusRequestEntityTooLarge, "request_too_large", "The panel request is too large.")
	}

	if !errors.Is(err, io.EOF) || input == nil {
		return zero, codedResponseError(r, http.StatusBadRequest, "invalid_request", "Invalid panel request.")
	}

	return *input, nil
}

func mutationSuccess(r *web.Request, target, message string) *web.Response {
	var notice *notification
	if message != "" {
		notice = panelNotice(r, "success", message)
	}
	if isInertiaForm(r) {
		return redirectForm(r, target, formResult{Success: true}, notice)
	}
	return web.JSON(struct {
		Location     string        `json:"location"`
		Notification *notification `json:"notification,omitempty"`
	}{Location: target, Notification: notice})
}

type mutationError struct {
	Message      string            `json:"message"`
	Code         string            `json:"code,omitempty"`
	Errors       map[string]string `json:"errors,omitempty"`
	ErrorCodes   map[string]string `json:"errorCodes,omitempty"`
	Record       *resource.Record  `json:"record,omitempty"`
	Notification *notification     `json:"notification,omitempty"`
}

func responseError(r *web.Request, status int, message string) *web.Response {
	return codedResponseError(r, status, "", message)
}

func codedResponseError(r *web.Request, status int, code, message string) *web.Response {
	return web.JSON(mutationError{Message: message, Code: code, Notification: panelNotice(r, "error", message)}).WithStatus(status)
}

func (h resourceHandler) resourceError(r *web.Request, err error) *web.Response {
	var validation *resource.ValidationError
	var coded interface{ FieldErrorCodes() map[string]string }
	var conflict *resource.ConflictError
	switch {
	case errors.As(err, &validation):
		response := mutationError{
			Message: checkFieldsMessage,
			Code:    checkFieldsCode,
			Errors:  validation.Fields,
		}
		if errors.As(err, &coded) {
			response.ErrorCodes = coded.FieldErrorCodes()
		}
		return h.mutationFailure(r, http.StatusUnprocessableEntity, response, validationNotice(r, len(validation.Fields)))
	case errors.As(err, &conflict):
		response := mutationError{
			Message: "This record changed since you opened it.",
			Code:    "record_changed",
			Record:  &conflict.Current,
		}
		message := response.Message
		if r.Method == http.MethodDelete && !isInertiaForm(r) {
			message = "The record changed. Review it before deleting."
		}
		return h.mutationFailure(r, http.StatusConflict, response, panelNotice(r, "warning", message))
	case errors.Is(err, resource.ErrForbidden):
		return panelRejection(r, http.StatusForbidden, "Access denied.")
	case errors.Is(err, resource.ErrNotFound):
		return panelRejection(r, http.StatusNotFound, "The record is no longer available.")
	case errors.Is(err, resource.ErrInvalidQuery):
		return panelRejection(r, http.StatusBadRequest, "Check the filters and page number.")
	default:
		return web.Fail(err)
	}
}

func (h resourceHandler) mutationFailure(r *web.Request, status int, failure mutationError, notice *notification) *web.Response {
	if isInertiaForm(r) {
		target := h.base + "/create"
		if r.Method != http.MethodPost {
			target = h.recordURL(r.PathValue("id")) + "/edit"
		}
		return redirectForm(r, target, formResult{mutationError: &failure}, notice)
	}
	failure.Notification = notice
	return web.JSON(failure).WithStatus(status)
}

func validationNotice(r *web.Request, count int) *notification {
	switch count {
	case 0:
		return panelNotice(r, "warning", checkFieldsMessage)
	case 1:
		return panelNotice(r, "warning", "Check the highlighted field.")
	default:
		return panelNotice(r, "warning", "Check the highlighted fields ({count}).", "{count}", strconv.Itoa(count))
	}
}
