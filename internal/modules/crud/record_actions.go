package crud

import (
	"encoding/json"
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type actionDescription struct {
	resource.RecordActionInfo
	BulkURL string `json:"bulkUrl,omitempty"`
}

func (h resourceHandler) putActionLinks(r *web.Request, row *panelweb.ResourceListRow, record resource.Record) {
	for _, state := range record.RecordActions {
		url := panelweb.MutationURL(r.Context(), h.recordURL(r, record.ID)+"/actions/"+state.Key)
		if url == "" {
			continue
		}
		row.RecordActions = append(row.RecordActions, panelweb.RecordActionLink{RecordActionState: state, URL: url})
		row.Revision = record.Revision
	}
}

// Share a form once per page. An action hidden by every row gets no metadata.
func (h resourceHandler) putRecordActions(r *web.Request, props inertia.Props, rows []panelweb.ResourceListRow) {
	if !h.resource.HasActions() {
		return
	}
	var actions []actionDescription
	scroll := h.resource.Pagination().Style == datagrid.LoadMore
	seen := map[string]bool{}
	include := func(row panelweb.ResourceListRow) {
		for i, link := range row.RecordActions {
			if seen[link.Key] {
				continue
			}
			seen[link.Key] = true
			info, ok := h.resource.RecordActionInfo(link.Key)
			if !ok {
				continue
			}
			description := actionDescription{RecordActionInfo: info}
			if scroll {
				// Inertia merges only gridScroll.data on subsequent pages.
				// A policy can grant this action for the first time on any page.
				row.RecordActions[i].Description = &info
			}
			if info.Bulk {
				description.BulkURL = panelweb.MutationURL(r.Context(), h.collectionURL(r)+"/bulk-actions/"+link.Key)
			}
			actions = append(actions, description)
		}
	}
	for _, row := range rows {
		include(row)
	}
	if focused, ok := props["openRecord"].(panelweb.ResourceListRow); ok {
		include(focused)
	}
	if len(actions) > 0 {
		props["recordActions"] = actions
	}
}

func (h resourceHandler) runRecordAction(r *web.Request) *web.Response {
	command, invalid := panelweb.ReadJSON[struct {
		Revision  string                     `json:"revision"`
		Values    map[string]json.RawMessage `json:"values"`
		Confirmed bool                       `json:"confirmed"`
	}](r)
	if invalid != nil {
		return invalid
	}
	return h.executeAction(r, laravelmodel.ActionRequest{
		Key: r.PathValue("action"), Records: []resource.RevisionedID{{ID: r.PathValue("id"), Revision: command.Revision}},
		Raw: command.Values, Confirmed: command.Confirmed,
	})
}

func (h resourceHandler) runBulkAction(r *web.Request) *web.Response {
	if _, ok := h.resource.RecordActionInfo(r.PathValue("action")); !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	command, invalid := panelweb.ReadJSON[struct {
		Records   []resource.RevisionedID    `json:"records"`
		Values    map[string]json.RawMessage `json:"values"`
		Confirmed bool                       `json:"confirmed"`
	}](r)
	if invalid != nil {
		return invalid
	}
	return h.executeAction(r, laravelmodel.ActionRequest{
		Key: r.PathValue("action"), Records: command.Records, Raw: command.Values, Confirmed: command.Confirmed, Bulk: true,
	})
}

func (h resourceHandler) executeAction(r *web.Request, input laravelmodel.ActionRequest) *web.Response {
	// JSON mutations skip the Inertia page that normally binds the locale.
	ctx := panelweb.WithNoticeLocale(r, panelweb.NoticeLocale(r))
	outcome, err := h.resource.ExecuteAction(ctx, input)
	if err != nil {
		var conflict *resource.ConflictError
		if input.Bulk && errors.Is(err, resource.ErrInvalidQuery) {
			return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_selection", "Select valid records.")
		}
		if input.Bulk && (errors.As(err, &conflict) || errors.Is(err, resource.ErrNotFound)) {
			return panelweb.CodedResponseError(r, http.StatusConflict, "records_changed",
				"The selection changed. No records were updated.")
		}
		return h.resourceError(r, err)
	}
	if outcome.Changed == 0 {
		return mutationSuccess(r, h.collectionURL(r), "")
	}
	if input.Bulk {
		return mutationSuccess(r, h.collectionURL(r), "Selected records updated.")
	}
	return mutationSuccess(r, h.collectionURL(r), "Record updated.")
}
