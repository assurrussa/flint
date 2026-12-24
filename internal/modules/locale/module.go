// Package locale provides a built-in Flint module.
package locale

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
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

// Spec describes one selectable panel language.
type Spec = store.Spec

// Options configures supported panel languages and optional server-shared translations.
type Options = store.Options

// New adds the language switcher and account storage. When called without
// options it provides English and Russian.
func New(options ...Options) panelweb.Module {
	var raw Options
	var configErr error
	switch len(options) {
	case 0:
	case 1:
		raw = options[0]
	default:
		configErr = errors.New("flint: Locale accepts at most one Options value")
	}
	normalized, err := store.NormalizeOptions(raw)
	if configErr == nil {
		configErr = err
	}

	module := panelweb.Module{
		ID:         localeID,
		Slots:      []panelweb.Slot{{ID: localeID, Position: panelweb.SlotHeader, Order: 20}},
		Migrations: []db.Migration{store.Migration, store.WidenMigration},
		Routes:     []panelweb.Route{{Method: http.MethodPost, Path: localePath, Handler: saveLocaleHandler(normalized)}},
		Settings: []panelweb.Setting{{
			ID: localeSetting, Group: panelweb.SettingInterface, ShowReadOnly: true, Component: localeSetting,
			Title: "Language", Titles: map[string]string{"ru": "Язык"}, Order: 20,
		}},
		Validate:      func() error { return configErr },
		ShareReadOnly: true,
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			principal, _ := panel.PrincipalFrom(r)
			preference, readErr := store.ReadWithOptions(r, panel.PreferenceKey(principal), normalized)
			if readErr != nil {
				return readErr
			}
			state.Locale = preference.Locale
			state.LocaleRevision = preference.Revision
			state.Props["localeUrl"] = panelweb.MutationURL(r.Context(), panelweb.URL(panelweb.BasePath(r.Context()), localePath))
			state.Props["locales"] = normalized.Supported
			if len(normalized.Messages) > 0 {
				msgs := normalized.MessagesFor(preference.Locale)
				panelweb.StateData(state).LocaleMessages = msgs
				state.Props["localeMessages"] = inertia.Once(func(context.Context) (any, error) {
					return msgs, nil
				}).As("flint.localeMessages." + preference.Locale + "." + preference.Revision)
			}
			return nil
		},
	}
	panelweb.SetModuleFeature(&module, normalized)
	panelweb.SetRequiredTables(&module, map[string][]string{
		"user_locale": {"user_key", "locale", "revision"},
	})
	return module
}

func saveLocaleHandler(options store.Options) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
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
		if !options.Contains(input.Locale) {
			msg := "Choose a supported language."
			if options.IsDefaultOnly() {
				msg = "Choose English or Russian."
			}
			return panelweb.ResponseError(r, http.StatusUnprocessableEntity, msg)
		}
		saved, changed, err := store.SaveWithOptions(r, panel.PreferenceKey(principal), input.Locale, options)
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
			response.FeedbackMessages = panelweb.FeedbackMessagesWith(saved.Locale, options.MessagesFor(saved.Locale))
		}
		return web.JSON(response)
	}
}
