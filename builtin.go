package flint

import (
	"context"
	"errors"

	"github.com/assurrussa/flint/internal/modules/breadcrumbs"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/locale"
	"github.com/assurrussa/flint/internal/modules/personaltheme"
	"github.com/assurrussa/flint/internal/modules/projectappearance"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/modules/settings"
	"github.com/assurrussa/flint/internal/modules/sidebar"
	"github.com/assurrussa/flint/internal/modules/version"
	"github.com/assurrussa/flint/internal/panelweb"
)

const panelwebAppearanceID = panelweb.AppearanceID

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
