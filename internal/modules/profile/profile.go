// Package profile contributes the account menu and the current user's profile.
package profile

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

const page = "Flint/Settings/Profile"

// Identity contains only the public information displayed by Flint.
type Identity struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Roles     []Role `json:"roles,omitempty"`
}

// Role describes one visible assignment.
type Role struct {
	Name  string `json:"name"`
	Scope string `json:"scope,omitempty"`
}

// Options connects the profile to the host identity and session.
type Options struct {
	UpdateName func(*web.Request) *web.Response
	Identity   func(*web.Request) (Identity, error)
	LogoutURL  string
	Editor     *Editor
}

type view struct {
	Identity
	ProfileURL  string `json:"profileUrl"`
	SettingsURL string `json:"settingsUrl,omitempty"`
	LogoutURL   string `json:"logoutUrl,omitempty"`
	SecurityURL string `json:"securityUrl,omitempty"`
	AccountURL  string `json:"accountUrl,omitempty"`
	EditURL     string `json:"editUrl,omitempty"`
}

// New uses the host's identity and optional editor.
func New(options Options) panelweb.Module {
	return newProfile(options, nil)
}

type accountLoader func(*web.Request) (adminauth.Account, error)

// NewIndependent keeps the built-in name field alongside application fields.
func NewIndependent(options Options, load accountLoader) panelweb.Module {
	return newProfile(options, load)
}

func newProfile(options Options, load accountLoader) panelweb.Module {
	routes := []panelweb.Route{{
		Method: http.MethodGet, Path: panelweb.ProfilePath, Page: page, Destination: panelweb.ProfileID,
	}}
	var save web.Handler = options.UpdateName
	var patch web.Handler
	var editorErr error
	if options.Editor != nil {
		editor := newEditor(*options.Editor, load)
		editorErr = editor.check(options.UpdateName != nil)
		routes[0].Handler, save, patch = editor.show, editor.save, editor.patchJSON
	}
	if save != nil {
		routes = append(routes, panelweb.Route{Method: http.MethodPost, Path: panelweb.ProfilePath, Handler: save})
	}
	if patch != nil {
		routes = append(routes, panelweb.Route{Method: http.MethodPatch, Path: panelweb.ProfilePath, Handler: patch})
	}
	return panelweb.Module{
		ID: panelweb.ProfileID,
		Validate: func() error {
			if options.Identity == nil {
				return errors.New("a profile identity callback is required")
			}
			if options.LogoutURL != "" && !panelweb.LocalURL(options.LogoutURL) {
				return errors.New("the logout URL must be a local absolute path")
			}

			return editorErr
		},
		Slots:  []panelweb.Slot{{ID: panelweb.ProfileID, Position: panelweb.SlotHeader, Order: 40}},
		Pages:  []string{page},
		Routes: routes,
		Navigation: []panelweb.Navigation{{
			ID: panelweb.ProfileID, Title: "Profile", Path: panelweb.ProfilePath,
			Parent: panelweb.HomeDestination, Order: 90, Hidden: true, Titles: map[string]string{"ru": "Профиль"},
		}},
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			identity, err := options.Identity(r)
			if err != nil {
				return err
			}
			logoutURL := options.LogoutURL
			var securityURL, accountURL, editURL string
			if panelweb.HasServerSession(r) {
				logoutURL = panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AdminLogoutPath)
				securityURL = panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AdminAccountPath)
				if options.UpdateName != nil || load != nil {
					accountURL = securityURL + "?section=account"
					securityURL += "?section=security"
					editURL = panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath)
				}
			}
			state.Props["profile"] = view{
				Identity:    identity,
				ProfileURL:  panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath),
				LogoutURL:   logoutURL,
				SecurityURL: securityURL, AccountURL: accountURL, EditURL: editURL,
				SettingsURL: panelweb.ProfileSettingsURL(r, state),
			}

			return nil
		},
	}
}
