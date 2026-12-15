package flint

import (
	"context"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/breadcrumbs"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/locale"
	"github.com/assurrussa/flint/internal/modules/personaltheme"
	"github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/modules/projectappearance"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/modules/settings"
	"github.com/assurrussa/flint/internal/modules/sidebar"
	"github.com/assurrussa/flint/internal/modules/version"
)

// Dashboard supplies the standard landing page and its resource links.
func Dashboard() Module { return dashboard.New() }

// CRUD serves its model registrations and the Resources contributed by other
// modules. Install it once per panel when using model-backed resources.
func CRUD(registrations ...Registration) Module { return admincrud.New(registrations...) }

// Sidebar adds the navigation drawer and desktop sidebar.
func Sidebar() Module { return sidebar.New() }

// Breadcrumbs displays the authorized hierarchy of the current page.
func Breadcrumbs() Module { return breadcrumbs.New() }

// Search adds keyboard-accessible navigation search for authorized pages.
func Search() Module { return search.New() }

// Version displays the version of the installed Flint module.
func Version() Module { return version.New() }

// Locale adds the English and Russian language switcher and account storage.
func Locale() Module { return locale.New() }

// ProfileIdentity contains the public information displayed by Flint.
type ProfileIdentity = profile.Identity

// ProfileField declares a text input on the current user's profile.
type ProfileField = profile.Field

// ProfileEditor connects editable fields to the host's data for a verified principal.
type ProfileEditor = profile.Editor

// ProfileOptions configures the account menu and optional profile editor.
type ProfileOptions = profile.Options

// Profile adds the account menu and a profile page. Without an editor it is read-only.
func Profile(options ProfileOptions) Module { return profile.New(options) }

// ProjectAppearance installs shared palette settings and uses the supplied edit policy.
func ProjectAppearance(authorize func(*web.Request) error) Module {
	return projectappearance.New(authorize, nil)
}

// ProjectAppearanceWithPolicy installs shared palette settings with an edit
// policy that can run in the browser panel or in a direct Go operation.
func ProjectAppearanceWithPolicy(authorize func(context.Context, Principal) error) Module {
	return projectappearance.New(nil, authorize)
}

// PersonalTheme installs the independently persisted personal color mode.
func PersonalTheme() Module { return personaltheme.New() }

// Settings installs the settings hub contributed by modules and the host.
func Settings() Module { return settings.New() }
