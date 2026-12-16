package flint

import (
	"context"
	"errors"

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
	"github.com/assurrussa/flint/internal/panelweb"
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

// LocaleSpec describes one selectable panel language.
type LocaleSpec = locale.Spec

// LocaleOptions configures supported panel languages and optional server-shared translations.
type LocaleOptions = locale.Options

// Locale adds the language switcher and account storage. Without options it
// installs English and Russian.
func Locale(options ...LocaleOptions) Module { return locale.New(options...) }

// ProfileIdentity contains the public information displayed by Flint.
type ProfileIdentity = profile.Identity

// ProfileFieldKind selects the typed input control for a profile field.
type ProfileFieldKind = profile.FieldKind

const (
	// ProfileText is a single-line text input (default).
	ProfileText ProfileFieldKind = profile.KindText
	// ProfileTextarea is a multi-line text input.
	ProfileTextarea ProfileFieldKind = profile.KindTextarea
	// ProfileSelect selects one value from declared ProfileOption choices.
	ProfileSelect ProfileFieldKind = profile.KindSelect
	// ProfileBoolean is a boolean checkbox value.
	ProfileBoolean ProfileFieldKind = profile.KindBoolean
	// ProfileDate is a calendar date without a time of day (go.laravel.com/date.Date).
	ProfileDate ProfileFieldKind = profile.KindDate
)

// ProfileOption declares one allowed choice for a ProfileSelect field.
type ProfileOption = profile.Option

// ProfileField declares one typed input on a personal or delegated staff profile.
type ProfileField = profile.Field

// ProfileSection groups declared ProfileField items under a heading and optional description.
type ProfileSection = profile.Section

// ProfileValues holds typed profile values with exact omit / null / false / "" / date semantics.
type ProfileValues = profile.Values

// ProfileEditor connects editable fields to the host's data for a verified principal.
type ProfileEditor = profile.Editor

// ProfileOptions configures the account menu and optional profile editor.
type ProfileOptions = profile.Options

// Profile adds the account menu and a profile page. Without an editor it is read-only.
func Profile(options ProfileOptions) Module { return profile.New(options) }

// ProjectAppearance installs shared palette settings with a transport-independent
// edit policy shared by browser requests and direct Go operations.
func ProjectAppearance(authorize func(context.Context, Principal) error) Module {
	module := projectappearance.New(authorize)
	panelweb.SetCompileHooks(&module, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid project appearance compile context")
		}
		if service, has := panelweb.ProjectAppearanceService(ctx.module); has {
			ctx.operations.appearance = &service
		}
		return nil
	}, nil)
	return module
}

// PersonalTheme installs the independently persisted personal color mode.
func PersonalTheme() Module { return personaltheme.New() }

// Settings installs the settings hub contributed by modules and the host.
func Settings() Module { return settings.New() }
