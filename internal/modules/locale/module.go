// Package locale provides a built-in Flint module.
package locale

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	store "github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	localePath    = "/locale"
	localeID      = "flint.locale"
	localeSetting = "flint.settings.locale"
)

// New adds the English and Russian language switcher and account storage.
func New() panelweb.Module {
	return panelweb.Module{
		ID:         localeID,
		Slots:      []panelweb.Slot{{ID: localeID, Position: panelweb.SlotHeader, Order: 20}},
		Migrations: []db.Migration{store.Migration},
		Routes:     []panelweb.Route{{Method: http.MethodPost, Path: localePath, Handler: saveLocale}},
		Settings: []panelweb.Setting{{
			ID: localeSetting, Group: panelweb.SettingInterface, ShowReadOnly: true, Component: localeSetting,
			Title: "Language", Titles: map[string]string{"ru": "Язык"}, Order: 20,
		}},
		ShareReadOnly: true,
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			principal, _ := panel.PrincipalFrom(r)
			preference, err := store.Read(r, panel.PreferenceKey(principal))
			if err != nil {
				return err
			}
			state.Locale = preference.Locale
			state.LocaleRevision = preference.Revision
			if !panelweb.ReadOnly(r.Context()) {
				state.Props["localeUrl"] = panelweb.URL(panelweb.BasePath(r.Context()), localePath)
			}
			return nil
		},
	}
}

func saveLocale(r *web.Request) *web.Response {
	principal, ok := panel.PrincipalFrom(r)
	if !ok {
		return panelweb.PanelRejection(r, http.StatusUnauthorized, "Sign in to continue.")
	}
	input, invalid := panelweb.ReadJSON[struct {
		Locale string `json:"locale"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if !store.Valid(input.Locale) {
		return panelweb.ResponseError(r, http.StatusUnprocessableEntity, "Choose English or Russian.")
	}
	saved, changed, err := store.Save(r, panel.PreferenceKey(principal), input.Locale)
	if err != nil {
		return web.Fail(err)
	}

	response := struct {
		store.Preference
		FeedbackMessages map[string]*panelweb.Notification `json:"feedbackMessages,omitempty"`
		SyncWarning      *panelweb.Notification            `json:"syncWarning,omitempty"`
	}{Preference: saved}
	if r.Header.Get("X-Flint-Feedback-Catalog") == "inertia" {
		message := "Could not update the panel language."
		if changed {
			message = panelweb.LanguageSyncFailed
		}
		response.SyncWarning = panelweb.Notice(r, "warning", message)
	} else {
		response.FeedbackMessages = panelweb.FeedbackMessages(saved.Locale)
	}
	return web.JSON(response)
}
