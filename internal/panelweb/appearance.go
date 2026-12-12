package panelweb

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
)

type projectConflict struct {
	Project      appearance.Project `json:"project"`
	Message      string             `json:"message"`
	Code         string             `json:"code"`
	Notification *Notification      `json:"notification"`
}

func AppearanceError(r *web.Request, err error) *web.Response {
	var validation *appearance.ValidationError
	var conflict *appearance.ConflictError
	switch {
	case errors.As(err, &validation):
		return web.JSON(MutationError{
			Message: CheckFieldsMessage, Code: CheckFieldsCode,
			Errors: validation.Fields, ErrorCodes: appearanceErrorCodes(validation.Fields),
			Notification: Notice(r, "warning", CheckFieldsMessage),
		}).WithStatus(http.StatusUnprocessableEntity)
	case errors.As(err, &conflict):
		return web.JSON(projectConflict{
			Project:      conflict.Current,
			Message:      "The project appearance changed since you opened it.",
			Code:         "appearance_changed",
			Notification: Notice(r, "warning", "The project appearance changed since you opened it."),
		}).WithStatus(http.StatusConflict)
	default:
		return web.Fail(err)
	}
}

func appearanceErrorCodes(fields map[string]string) map[string]string {
	codes := make(map[string]string, len(fields))
	for key := range fields {
		field := key[strings.LastIndexByte(key, '.')+1:]
		switch field {
		case "start", "end", "accent", "link":
			codes[key] = "invalid_color"
		case "intensity":
			codes[key] = "invalid_background_intensity"
		case "fill":
			codes[key] = "invalid_fill"
			if key != field {
				codes[key] = "invalid_background_fill"
			}
		default:
			codes[key] = "invalid_" + key
		}
	}

	return codes
}

// SetProjectAppearanceService binds the operations provided by the project appearance module.
func SetProjectAppearanceService(module *Module, service project.Service) {
	module.projectAppearance = &service
}

// ProjectAppearanceService returns the operations of a built-in appearance module.
func ProjectAppearanceService(module Module) (project.Service, bool) {
	if module.projectAppearance == nil {
		return project.Service{}, false
	}

	return *module.projectAppearance, true
}
