package flint

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/resource"
)

func (h *panelHandler) authorizeAppearance(r *web.Request) error {
	if h.config.AuthorizeAppearance == nil {
		return resource.ErrForbidden
	}

	return h.config.AuthorizeAppearance(r)
}

func (h *panelHandler) saveAppearance(r *web.Request) *web.Response {
	if err := h.authorizeAppearance(r); err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return responseError(http.StatusForbidden, "You cannot change the project appearance.")
		}

		return web.Fail(err)
	}

	input, invalid := readPanelJSON[appearance.Project](r)
	if invalid != nil {
		return invalid
	}

	project, err := appearance.SaveProject(r, input)
	if err != nil {
		return appearanceError(err)
	}

	return web.JSON(projectResponse{Project: project})
}

type modeUpdate struct {
	Mode string `json:"mode"`
}

func (h *panelHandler) saveMode(r *web.Request) *web.Response {
	userID := auth.ID(r)
	if userID == "" {
		return responseError(http.StatusUnauthorized, "Sign in to save your appearance.")
	}

	input, invalid := readPanelJSON[modeUpdate](r)
	if invalid != nil {
		return invalid
	}

	saved, err := appearance.SaveMode(r, userID, input.Mode)
	if err != nil {
		return appearanceError(err)
	}

	return web.JSON(saved)
}

type projectResponse struct {
	Project appearance.Project `json:"project"`
}

type projectConflict struct {
	Project appearance.Project `json:"project"`
	Message string             `json:"message"`
}

func appearanceError(err error) *web.Response {
	var validation *appearance.ValidationError
	var conflict *appearance.ConflictError
	switch {
	case errors.As(err, &validation):
		return web.JSON(mutationError{
			Message: "Check the submitted fields.",
			Errors:  validation.Fields,
		}).WithStatus(http.StatusUnprocessableEntity)
	case errors.As(err, &conflict):
		return web.JSON(projectConflict{
			Project: conflict.Current,
			Message: "The project appearance changed since you opened it.",
		}).WithStatus(http.StatusConflict)
	default:
		return web.Fail(err)
	}
}
