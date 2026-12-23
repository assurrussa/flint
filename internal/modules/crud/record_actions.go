package crud

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

type actionDescription struct {
	resource.RecordActionInfo
	BulkURL string `json:"bulkUrl,omitempty"`
}

// DescribeAction supplies the same URLs to a custom page as to the resource list.
func DescribeAction(
	r *web.Request, model laravelmodel.Compiled, key string, rows []resource.RevisionedID,
) (*resource.ActionDescriptor, error) {
	actions, ok := model.(laravelmodel.ActionExecutable)
	if !ok {
		return nil, resource.ErrNotFound
	}
	d, err := actions.DescribeAction(r, key, rows)
	if err != nil || d == nil {
		return d, err
	}
	h := resourceHandler{base: "/" + model.Definition().Key}
	d.CollectionURL = h.collectionURL(r)
	for i, row := range d.Rows {
		if !row.Stale {
			d.Rows[i].URL = h.actionURL(r, row.ID, key)
		}
	}
	d.BulkURL = h.bulkActionURL(r, d.Action)
	h.attachActionChoicesURL(r, &d.Action)
	return d, nil
}

func (h resourceHandler) attachActionChoicesURL(r *web.Request, info *resource.RecordActionInfo) {
	if info.Form == nil || len(info.Form.ChoiceSearch) == 0 {
		return
	}
	form := *info.Form
	form.ChoicesURL = h.collectionURL(r) + "/actions/" + info.Key + "/choices"
	info.Form = &form
}

func (h resourceHandler) actionURL(r *web.Request, id, key string) string {
	return panelweb.MutationURL(r.Context(), h.recordURL(r, id)+"/actions/"+key)
}

func (h resourceHandler) bulkActionURL(r *web.Request, info resource.RecordActionInfo) string {
	if !info.Bulk {
		return ""
	}
	return panelweb.MutationURL(r.Context(), h.collectionURL(r)+"/bulk-actions/"+info.Key)
}

func (h resourceHandler) putActionLinks(r *web.Request, row *panelweb.ResourceListRow, record resource.Record) {
	for _, state := range record.RecordActions {
		url := h.actionURL(r, record.ID, state.Key)
		if url == "" {
			continue
		}
		row.RecordActions = append(row.RecordActions, panelweb.RecordActionLink{RecordActionState: state, URL: url})
		row.Revision = record.Revision
	}
}

// Share a form once per page. An action hidden by every row gets no metadata.
func (h resourceHandler) putRecordActions(r *web.Request, props inertia.Props, rows []panelweb.ResourceListRow) {
	actionsCap, ok := h.actions()
	if !ok || !actionsCap.HasActions() {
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
			info, ok := actionsCap.RecordActionInfo(link.Key)
			if !ok {
				continue
			}
			h.attachActionChoicesURL(r, &info)
			description := actionDescription{RecordActionInfo: info}
			if scroll {
				// Inertia merges only gridScroll.data on subsequent pages.
				// A policy can grant this action for the first time on any page.
				row.RecordActions[i].Description = &info
			}
			description.BulkURL = h.bulkActionURL(r, info)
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
	actions, ok := h.actions()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	if !actions.RecordActionActive(r.Context(), r.PathValue("action")) {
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
	actions, ok := h.actions()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	// JSON mutations skip the Inertia page that normally binds the locale.
	ctx := panelweb.WithNoticeLocale(r, panelweb.NoticeLocale(r))
	outcome, err := actions.ExecuteAction(ctx, input)
	if err != nil {
		if errors.Is(err, rbac.ErrUnavailable) {
			return h.resourceError(r, err)
		}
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
	if outcome.Effect != nil {
		return h.actionEffectResponse(r, *outcome.Effect)
	}
	if outcome.Changed == 0 {
		return mutationSuccess(r, h.collectionURL(r), "")
	}
	if input.Bulk {
		return mutationSuccess(r, h.collectionURL(r), "Selected records updated.")
	}
	return mutationSuccess(r, h.collectionURL(r), "Record updated.")
}

func (h resourceHandler) actionEffectResponse(r *web.Request, eff resource.ActionEffect) *web.Response {
	if eff.Download != nil && len(eff.Download.Data) > 0 && eff.Download.DataBase64 == "" {
		dl := *eff.Download
		dl.DataBase64 = base64.StdEncoding.EncodeToString(dl.Data)
		dl.Data = nil
		eff.Download = &dl
	}
	location := h.collectionURL(r)
	if eff.RedirectURL != "" {
		location = eff.RedirectURL
	}
	tone := eff.Tone
	if tone == "" {
		tone = "success"
	}
	payload := map[string]any{
		"location": location,
		"effect":   eff,
	}
	if eff.Notice != "" {
		payload["notification"] = panelweb.Notice(r, tone, eff.Notice)
	}
	return web.JSON(payload)
}

func (h resourceHandler) actionChoices(r *web.Request) *web.Response {
	actions, ok := h.actions()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	choices, err := actions.ActionChoices(r.Context(), r.PathValue("action"), r.URL.Query().Get("field"), r.URL.Query().Get("q"))
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(struct {
		Choices []resource.Choice `json:"choices"`
	}{Choices: choices})
}
