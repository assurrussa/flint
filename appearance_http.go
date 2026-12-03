package flint

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/resource"
)

const (
	appearancePath       = "/settings/appearance"
	modePath             = appearancePath + "/mode"
	appearanceID         = "flint.appearance"
	appearancePage       = "Flint/Settings/Appearance"
	personalThemeID      = "flint.theme"
	personalThemeSetting = "flint.settings.theme"
)

type appearanceView struct {
	appearance.Preference
	Project        appearance.Project `json:"project"`
	CanEditProject bool               `json:"canEditProject"`
}

// ProjectAppearance installs global palette settings. The supplied policy
// controls changes. All administrators with panel access can view the settings.
func ProjectAppearance(authorize func(*web.Request) error) Module {
	return Module{
		ID: appearanceID, Pages: []string{appearancePage},
		Migrations: []db.Migration{appearance.ProjectMigration, appearance.ThemeOverridesMigration},
		Routes: []Route{
			{Method: http.MethodGet, Path: appearancePath, Page: appearancePage, Destination: appearanceID, Handler: projectSettings},
			{Method: http.MethodPatch, Path: appearancePath, Handler: appearanceHandler{authorize: authorize}.save},
		},
		Navigation: []Navigation{{
			ID: appearanceID, Title: "Appearance", Titles: map[string]string{"ru": "Оформление"},
			Path: appearancePath, Parent: HomeDestination, Order: 1000,
		}},
		Settings: []Setting{{
			ID: appearanceID, Group: SettingAppearance, Component: "flint.settings.appearance",
			Title: "Project appearance", Titles: map[string]string{"ru": "Оформление проекта"}, Order: 10,
		}},
		Share: func(r *web.Request, state *PanelState) error {
			project, err := appearance.ReadProject(r)
			if err != nil {
				return err
			}
			state.appearance.Project = project
			state.appearance.CanEditProject = authorize != nil && authorize(r) == nil

			return nil
		},
	}
}

// PersonalTheme installs the independently persisted personal color mode.
func PersonalTheme() Module {
	return Module{
		ID: personalThemeID, Migrations: []db.Migration{appearance.ModeMigration},
		Routes: []Route{{Method: http.MethodPost, Path: modePath, Handler: saveMode}},
		Slots:  []Slot{{ID: personalThemeID, Position: SlotHeader, Order: 30}},
		Settings: []Setting{{
			ID: personalThemeSetting, Group: SettingInterface, Component: personalThemeSetting,
			Title: "Personal color mode", Titles: map[string]string{"ru": "Цветовая тема"}, Order: 10,
		}},
		Share: func(r *web.Request, state *PanelState) error {
			preference, err := appearance.ReadMode(r, auth.ID(r))
			if err != nil {
				return err
			}
			state.appearance.Preference = preference
			state.Props["themeUrl"] = panelPath + modePath

			return nil
		},
	}
}

type appearanceHandler struct {
	authorize func(*web.Request) error
}

func (h appearanceHandler) save(r *web.Request) *web.Response {
	err := resource.ErrForbidden
	if h.authorize != nil {
		err = h.authorize(r)
	}
	if err != nil {
		if errors.Is(err, resource.ErrForbidden) {
			return codedResponseError(r, http.StatusForbidden, "appearance_forbidden", "You cannot change the project appearance.")
		}

		return web.Fail(err)
	}

	input, invalid := readPanelJSON[appearance.Project](r)
	if invalid != nil {
		return invalid
	}

	project, changed, err := appearance.SaveProject(r, input)
	if err != nil {
		return appearanceError(r, err)
	}

	response := projectResponse{Project: project}
	if changed {
		response.Notification = panelNotice(r, "success", "Project appearance saved.")
	}
	return web.JSON(response)
}

type modeUpdate struct {
	Mode string `json:"mode"`
}

func saveMode(r *web.Request) *web.Response {
	userID := auth.ID(r)
	if userID == "" {
		return codedResponseError(r, http.StatusUnauthorized, "appearance_signin", "Sign in to save your appearance.")
	}

	input, invalid := readPanelJSON[modeUpdate](r)
	if invalid != nil {
		return invalid
	}

	saved, changed, err := appearance.SaveMode(r, userID, input.Mode)
	if err != nil {
		return appearanceError(r, err)
	}

	response := struct {
		appearance.Preference
		Notification *notification `json:"notification,omitempty"`
	}{Preference: saved}
	if changed {
		mode := map[string]string{"system": "System", "light": "Light", "dark": "Dark"}[saved.Mode]
		if noticeLocale(r) == "ru" {
			mode = translatedNotice(mode)
		}
		response.Notification = panelNotice(r, "success", "Color mode saved: {mode}.", "{mode}", mode)
	}
	return web.JSON(response)
}

type projectResponse struct {
	Project      appearance.Project `json:"project"`
	Notification *notification      `json:"notification,omitempty"`
}

type projectConflict struct {
	Project      appearance.Project `json:"project"`
	Message      string             `json:"message"`
	Code         string             `json:"code"`
	Notification *notification      `json:"notification"`
}

func appearanceError(r *web.Request, err error) *web.Response {
	var validation *appearance.ValidationError
	var conflict *appearance.ConflictError
	switch {
	case errors.As(err, &validation):
		return web.JSON(mutationError{
			Message: checkFieldsMessage, Code: checkFieldsCode,
			Errors: validation.Fields, ErrorCodes: appearanceErrorCodes(validation.Fields),
			Notification: panelNotice(r, "warning", checkFieldsMessage),
		}).WithStatus(http.StatusUnprocessableEntity)
	case errors.As(err, &conflict):
		return web.JSON(projectConflict{
			Project:      conflict.Current,
			Message:      "The project appearance changed since you opened it.",
			Code:         "appearance_changed",
			Notification: panelNotice(r, "warning", "The project appearance changed since you opened it."),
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
