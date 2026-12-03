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

	"github.com/assurrussa/flint/resource"
)

const (
	resourceProp  = "resource"
	recordProp    = "record"
	formComponent = "Flint/Resources/Form"
)

type resourceHandler struct {
	resource resource.Compiled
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
			return resourceError(err)
		}

		return h.invalidListQuery(r)
	}

	page, err := h.resource.List(r, query)
	if errors.Is(err, resource.ErrInvalidQuery) {
		return h.invalidListQuery(r)
	}
	if err != nil {
		return resourceError(err)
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

	return inertia.Render("Flint/Resources/Index", inertia.Props{
		resourceProp: resourcePage{Descriptor: definition, URL: h.base, CanCreate: page.CanCreate},
		"rows":       rows,
		"filters":    query.Filters,
		"page":       page.Page,
		"pageSize":   page.PageSize,
		"total":      page.Total,
	})
}

func (h resourceHandler) invalidListQuery(r *web.Request) *web.Response {
	const code = "invalid_filters"
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return codedResponseError(http.StatusBadRequest, code, "Check the filters and page number.")
	}

	return inertia.Render("Flint/Error", inertia.Props{
		"status":   http.StatusBadRequest,
		"code":     code,
		"resetUrl": h.base,
	}).WithStatus(http.StatusBadRequest)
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
		return resourceError(err)
	}

	return inertia.Render(formComponent, inertia.Props{
		resourceProp: resourcePage{Descriptor: h.resource.Definition(), URL: h.base, CanCreate: true},
		"mode":       "create",
		"submitUrl":  h.base,
	})
}

func (h resourceHandler) editForm(r *web.Request) *web.Response {
	record, err := h.resource.Form(r, r.PathValue("id"), resource.Update)
	if err != nil {
		return resourceError(err)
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
		return resourceError(err)
	}

	return mutationSuccess(h.base)
}

func (h resourceHandler) update(r *web.Request) *web.Response {
	mutation, err := readPanelJSON[resource.Mutation](r)
	if err != nil {
		return err
	}

	if _, err := h.resource.Update(r, r.PathValue("id"), mutation); err != nil {
		return resourceError(err)
	}

	return mutationSuccess(h.base)
}

func (h resourceHandler) delete(r *web.Request) *web.Response {
	mutation, err := readPanelJSON[resource.Mutation](r)
	if err != nil {
		return err
	}

	if len(mutation.Values) != 0 {
		return codedResponseError(http.StatusBadRequest, "delete_values", "A delete request cannot contain field values.")
	}

	if err := h.resource.Delete(r, r.PathValue("id"), mutation.Revision); err != nil {
		return resourceError(err)
	}

	return mutationSuccess(h.base)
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
		return zero, codedResponseError(http.StatusRequestEntityTooLarge, "request_too_large", "The panel request is too large.")
	}

	if !errors.Is(err, io.EOF) || input == nil {
		return zero, codedResponseError(http.StatusBadRequest, "invalid_request", "Invalid panel request.")
	}

	return *input, nil
}

func mutationSuccess(target string) *web.Response {
	return web.JSON(map[string]string{"location": target})
}

type mutationError struct {
	Message    string            `json:"message"`
	Code       string            `json:"code,omitempty"`
	Errors     map[string]string `json:"errors,omitempty"`
	ErrorCodes map[string]string `json:"errorCodes,omitempty"`
	Record     *resource.Record  `json:"record,omitempty"`
}

func responseError(status int, message string) *web.Response {
	return web.JSON(mutationError{Message: message}).WithStatus(status)
}

func codedResponseError(status int, code, message string) *web.Response {
	return web.JSON(mutationError{Message: message, Code: code}).WithStatus(status)
}

func resourceError(err error) *web.Response {
	var validation *resource.ValidationError
	var coded interface{ FieldErrorCodes() map[string]string }
	var conflict *resource.ConflictError
	switch {
	case errors.As(err, &validation):
		response := mutationError{
			Message: "Check the submitted fields.",
			Code:    "check_fields",
			Errors:  validation.Fields,
		}
		if errors.As(err, &coded) {
			response.ErrorCodes = coded.FieldErrorCodes()
		}
		return web.JSON(response).WithStatus(http.StatusUnprocessableEntity)
	case errors.As(err, &conflict):
		return web.JSON(mutationError{
			Message: "This record changed since you opened it.",
			Code:    "record_changed",
			Record:  &conflict.Current,
		}).WithStatus(http.StatusConflict)
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, resource.ErrInvalidQuery):
		return web.Abort(http.StatusBadRequest)
	default:
		return web.Fail(err)
	}
}
