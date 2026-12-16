package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"example.test/flint-consumer/policies"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	trainingDeskID = "training.desk"
	trainingGrid   = "training-schedule"
	trainingPath   = "/training-desk"
)

func trainingDeskPage() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: trainingDeskID, Path: trainingPath, Title: "Training desk", Component: "TrainingDesk",
		Authorize: policies.ProjectAppearance, Load: loadTrainingDesk,
		API: []flint.Route{
			{Method: http.MethodPost, Path: trainingPath + "/{id}/preview", Handler: previewPublication},
			{Method: http.MethodPost, Path: trainingPath + "/{id}/publish", Handler: publishSession},
		},
	})
}

func loadTrainingDesk(r *web.Request) (any, error) {
	page, err := flint.From(r).ListRecords(r, "training-sessions", resource.Query{Page: 1})
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(page.Records))
	for _, row := range page.Records {
		status := "Draft"
		if row.Values["published"] == true {
			status = "Published"
		}
		rows = append(rows, map[string]any{
			"id": row.ID, "href": flint.PanelURL(r, trainingPath) + "?session=" + url.QueryEscape(row.ID),
			"values": map[string]any{"title": row.Values["title"], "room": row.Values["room"], "status": status},
		})
	}
	data := map[string]any{"gridKey": trainingGrid, "rows": rows}
	id := r.URL.Query().Get("session")
	if id == "" {
		return data, nil
	}
	heading, err := flint.EditSection(r, "training-sessions", id, "heading")
	if err != nil {
		return nil, err
	}
	venue, err := flint.EditSection(r, "training-sessions", id, "venue")
	if err != nil {
		return nil, err
	}
	base := trainingPath + "/" + url.PathEscape(id)
	data["target"] = map[string]any{
		"id": id, "heading": heading, "venue": venue,
		"preview": flint.PanelMutationURL(r, base+"/preview"),
		"publish": flint.PanelMutationURL(r, base+"/publish"),
	}
	return data, nil
}

// Preview the committed session. Each section has its own snapshot, while
// publication must match the entire record the user saw at confirmation.
func previewPublication(r *web.Request) *web.Response {
	row, err := flint.From(r).ReadRecordForUpdate(r, "training-sessions", r.PathValue("id"))
	if err != nil {
		return publicationError(err)
	}
	summary := fmt.Sprintf("Publish %s?", row.Values["title"])
	return web.JSON(map[string]string{"version": row.Snapshot, "summary": summary})
}

func publishSession(r *web.Request) *web.Response {
	var input struct {
		Version string `json:"version"`
	}
	if err := r.JSONInto(&input); err != nil {
		return web.Fail(err)
	}
	_, err := flint.From(r).UpdateRecord(r, "training-sessions", r.PathValue("id"), resource.UpdateCommand{
		Snapshot: input.Version, Values: map[string]any{"published": true},
	})
	if err != nil {
		return publicationError(err)
	}
	return web.JSON(map[string]bool{"applied": true})
}

func publicationError(err error) *web.Response {
	if _, ok := errors.AsType[*resource.ConflictError](err); ok {
		return web.JSON(map[string]string{"message": "Session changed. Preview again."}).WithStatus(http.StatusConflict)
	}
	if _, ok := errors.AsType[*resource.ValidationError](err); ok {
		return web.JSON(map[string]string{"message": "Check the session."}).WithStatus(http.StatusUnprocessableEntity)
	}
	switch {
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	default:
		return web.Fail(err)
	}
}
