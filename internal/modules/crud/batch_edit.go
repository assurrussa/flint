package crud

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	batchEditPreviewPath = "/batch-edit/preview"
	batchEditApplyPath   = "/batch-edit/apply"
)

// DescribeBatchEdit returns batch editing columns, authorized row baselines, and mutation URLs
// for a custom page displaying records of the registered resource.
func DescribeBatchEdit(
	r *web.Request, model laravelmodel.Compiled, refs []resource.RevisionedID,
) (*resource.BatchEditDescriptor, error) {
	if model == nil {
		return nil, resource.ErrNotFound
	}
	batch, ok := model.(laravelmodel.BatchEditable)
	if !ok || !batch.HasBatchEdit() {
		return nil, nil //nolint:nilnil // Batch editing is disabled for this resource.
	}
	h := resourceHandler{base: "/" + model.Definition().Key}
	previewURL, applyURL := h.batchEditURLs(r)
	if previewURL == "" || applyURL == "" {
		return nil, nil //nolint:nilnil // Mutations are unavailable in read-only views.
	}
	desc, err := batch.DescribeBatchEdit(r, refs)
	if err != nil || desc == nil {
		return desc, err
	}
	desc.PreviewURL = previewURL
	desc.ApplyURL = applyURL
	return desc, nil
}

func (h resourceHandler) batchEditable() (laravelmodel.BatchEditable, bool) {
	v, ok := h.resource.(laravelmodel.BatchEditable)
	return v, ok
}

func (h resourceHandler) batchEditURLs(r *web.Request) (previewURL, applyURL string) {
	collection := h.collectionURL(r)
	previewURL = panelweb.MutationURL(r.Context(), collection+batchEditPreviewPath)
	applyURL = panelweb.MutationURL(r.Context(), collection+batchEditApplyPath)
	return previewURL, applyURL
}

func (h resourceHandler) putBatchEdit(
	r *web.Request, props inertia.Props, records []resource.Record, query resource.Query,
) error {
	batch, ok := h.batchEditable()
	if !ok || !batch.HasBatchEdit() || query.Filters["trashed"] == "1" {
		return nil
	}
	previewURL, applyURL := h.batchEditURLs(r)
	if previewURL == "" || applyURL == "" {
		return nil
	}
	columns := batch.BatchEditColumns()
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		var err error
		columns, err = scoped.BatchEditColumnsFor(r)
		if err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				return nil
			}
			return err
		}
	}
	if len(columns) == 0 {
		return nil
	}
	rows := make(map[string]resource.BatchEditRow, len(records))
	for _, record := range records {
		if !record.CanUpdate || record.Revision == "" || len(record.BatchEditValues) == 0 {
			continue
		}
		rows[record.ID] = resource.BatchEditRow{
			ID:       record.ID,
			Revision: record.Revision,
			Values:   record.BatchEditValues,
		}
	}
	if len(rows) == 0 {
		return nil
	}
	props["batchEdit"] = &resource.BatchEditDescriptor{
		Columns:    columns,
		Rows:       rows,
		PreviewURL: previewURL,
		ApplyURL:   applyURL,
	}
	return nil
}

func (h resourceHandler) previewBatchEdit(r *web.Request) *web.Response {
	batch, ok := h.batchEditable()
	if !ok || !batch.HasBatchEdit() {
		return h.resourceError(r, resource.ErrNotFound)
	}
	command, invalid := panelweb.ReadJSON[struct {
		Records []resource.BatchEditRecordInput `json:"records"`
	}](r)
	if invalid != nil {
		return invalid
	}
	ctx := panelweb.WithNoticeLocale(r, panelweb.NoticeLocale(r))
	preview, err := batch.PreviewBatchEdit(ctx, command.Records)
	if err != nil {
		return h.batchEditError(r, err)
	}
	return web.JSON(preview)
}

func (h resourceHandler) applyBatchEdit(r *web.Request) *web.Response {
	batch, ok := h.batchEditable()
	if !ok || !batch.HasBatchEdit() {
		return h.resourceError(r, resource.ErrNotFound)
	}
	command, invalid := panelweb.ReadJSON[struct {
		Records      []resource.BatchEditRecordInput `json:"records"`
		Confirmation string                          `json:"confirmation"`
	}](r)
	if invalid != nil {
		return invalid
	}
	ctx := panelweb.WithNoticeLocale(r, panelweb.NoticeLocale(r))
	result, err := batch.ApplyBatchEdit(ctx, command.Records, command.Confirmation)
	if err != nil {
		return h.batchEditError(r, err)
	}
	return web.JSON(struct {
		Updated      int                    `json:"updated"`
		Revisions    map[string]string      `json:"revisions,omitempty"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Updated:      result.Updated,
		Revisions:    result.Revisions,
		Notification: panelweb.Notice(r, "success", "Updated records: {count}.", "{count}", strconv.Itoa(result.Updated)),
	})
}

func (h resourceHandler) batchEditError(r *web.Request, err error) *web.Response {
	var conflict *resource.BatchEditConflictError
	var validation *resource.BatchEditValidationError
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, resource.ErrInvalidConfirmation):
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_confirmation",
			"Review the changes again before saving.")
	case errors.Is(err, resource.ErrInvalidQuery):
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_batch_edit",
			"Check the submitted batch edit records and fields.")
	case errors.As(err, &conflict):
		notice := panelweb.Notice(r, "warning", "One or more records changed since they were opened.")
		return web.JSON(struct {
			Code         string                       `json:"code"`
			Message      string                       `json:"message"`
			Conflicts    []resource.BatchEditConflict `json:"conflicts"`
			Notification *panelweb.Notification       `json:"notification,omitempty"`
		}{
			Code:         "records_changed",
			Message:      notice.Message,
			Conflicts:    conflict.Conflicts,
			Notification: notice,
		}).WithStatus(http.StatusConflict)
	case errors.As(err, &validation):
		notice := panelweb.Notice(r, "warning", panelweb.CheckFieldsMessage)
		return web.JSON(struct {
			Code         string                       `json:"code"`
			Message      string                       `json:"message"`
			Errors       map[string]map[string]string `json:"errors"`
			Codes        map[string]map[string]string `json:"codes,omitempty"`
			Notification *panelweb.Notification       `json:"notification,omitempty"`
		}{
			Code:         panelweb.CheckFieldsCode,
			Message:      notice.Message,
			Errors:       validation.Rows,
			Codes:        validation.Codes,
			Notification: notice,
		}).WithStatus(http.StatusUnprocessableEntity)
	default:
		return h.resourceError(r, err)
	}
}
