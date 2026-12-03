package flint

import (
	"errors"
	"net/http"
	"runtime/debug"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/buildversion"
	"github.com/assurrussa/flint/internal/locale"
)

const (
	localePath    = "/locale"
	localeID      = "flint.locale"
	localeSetting = "flint.settings.locale"
	profileID     = "flint.profile"
	profilePath   = "/settings/profile"
	versionID     = "flint.version"
)

// Sidebar adds the navigation drawer and desktop sidebar.
func Sidebar() Module {
	return Module{
		ID:    "flint.sidebar",
		Slots: []Slot{{ID: "flint.sidebar", Position: SlotSidebar, Order: 10}},
	}
}

// Breadcrumbs displays the authorized hierarchy of the current page.
func Breadcrumbs() Module {
	return Module{
		ID:    "flint.breadcrumbs",
		Slots: []Slot{{ID: "flint.breadcrumbs", Position: SlotBreadcrumbs, Order: 10}},
		Share: func(_ *web.Request, state *PanelState) error {
			if len(state.Breadcrumbs) != 0 {
				state.Props["breadcrumbs"] = state.Breadcrumbs
			}
			return nil
		},
	}
}

// Search adds keyboard-accessible navigation search for authorized pages.
func Search() Module {
	return Module{
		ID:    "flint.search",
		Slots: []Slot{{ID: "flint.search", Position: SlotHeader, Order: 10}},
		Share: func(_ *web.Request, state *PanelState) error {
			state.Props["searchItems"] = state.searchItems
			return nil
		},
	}
}

// Version displays the version of the installed Flint module.
func Version() Module {
	info, _ := debug.ReadBuildInfo()
	version := buildversion.Flint(info)

	return Module{
		ID:    versionID,
		Slots: []Slot{{ID: versionID, Position: SlotFooter, Order: 10}},
		Share: func(_ *web.Request, state *PanelState) error {
			state.Props["flintVersion"] = version
			return nil
		},
	}
}

// Locale adds the English and Russian language switcher and account storage.
func Locale() Module {
	return Module{
		ID:         localeID,
		Slots:      []Slot{{ID: localeID, Position: SlotHeader, Order: 20}},
		Migrations: []db.Migration{locale.Migration},
		Routes:     []Route{{Method: http.MethodPost, Path: localePath, Handler: saveLocale}},
		Settings: []Setting{{
			ID: localeSetting, Group: SettingInterface, Component: localeSetting,
			Title: "Language", Titles: map[string]string{"ru": "Язык"}, Order: 20,
		}},
		Share: func(r *web.Request, state *PanelState) error {
			preference, err := locale.Read(r, auth.ID(r))
			if err != nil {
				return err
			}
			state.Locale = preference.Locale
			state.LocaleRevision = preference.Revision
			state.Props["localeUrl"] = panelPath + localePath
			return nil
		},
	}
}

func saveLocale(r *web.Request) *web.Response {
	userID := auth.ID(r)
	if userID == "" {
		return panelRejection(r, http.StatusUnauthorized, "Sign in to continue.")
	}
	input, invalid := readPanelJSON[struct {
		Locale string `json:"locale"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if !locale.Valid(input.Locale) {
		return responseError(r, http.StatusUnprocessableEntity, "Choose English or Russian.")
	}
	saved, changed, err := locale.Save(r, userID, input.Locale)
	if err != nil {
		return web.Fail(err)
	}

	response := struct {
		locale.Preference
		Notification     *notification            `json:"notification,omitempty"`
		FeedbackMessages map[string]*notification `json:"feedbackMessages,omitempty"`
		SyncWarning      *notification            `json:"syncWarning,omitempty"`
	}{Preference: saved}
	if changed {
		response.Notification = localizedNotice(saved.Locale, "success", "Language saved.")
	}
	if r.Header.Get("X-Flint-Feedback-Catalog") == "inertia" {
		message := "Could not update the panel language."
		if changed {
			message = languageSyncFailed
		}
		response.SyncWarning = panelNotice(r, "warning", message)
	} else {
		response.FeedbackMessages = feedbackMessages(saved.Locale)
	}
	return web.JSON(response)
}

// ProfileIdentity contains only the public information displayed by Flint.
type ProfileIdentity struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

// ProfileOptions connects the read-only profile to the host identity and session.
type ProfileOptions struct {
	Identity  func(*web.Request) (ProfileIdentity, error)
	LogoutURL string
}

type profileView struct {
	ProfileIdentity
	ProfileURL  string `json:"profileUrl"`
	SettingsURL string `json:"settingsUrl,omitempty"`
	LogoutURL   string `json:"logoutUrl,omitempty"`
}

// Profile adds the account menu and a read-only profile page.
func Profile(options ProfileOptions) Module {
	const page = "Flint/Settings/Profile"

	return Module{
		ID: profileID,
		Validate: func() error {
			if options.Identity == nil {
				return errors.New("a profile identity callback is required")
			}
			if options.LogoutURL != "" && !localURL(options.LogoutURL) {
				return errors.New("the logout URL must be a local absolute path")
			}
			return nil
		},
		Slots:  []Slot{{ID: profileID, Position: SlotHeader, Order: 40}},
		Pages:  []string{page},
		Routes: []Route{{Method: http.MethodGet, Path: profilePath, Page: page, Destination: profileID}},
		Navigation: []Navigation{{
			ID: profileID, Title: "Profile", Path: profilePath, Parent: HomeDestination, Order: 90, Hidden: true,
			Titles: map[string]string{"ru": "Профиль"},
		}},
		Share: func(r *web.Request, state *PanelState) error {
			identity, err := options.Identity(r)
			if err != nil {
				return err
			}
			view := profileView{
				ProfileIdentity: identity,
				ProfileURL:      panelPath + profilePath,
				LogoutURL:       options.LogoutURL,
			}
			view.SettingsURL = profileSettingsURL(state)
			state.Props["profile"] = view
			return nil
		},
	}
}
