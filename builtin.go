package flint

import (
	"context"
	"errors"
	"fmt"

	"github.com/assurrussa/flint/form"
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
	"github.com/assurrussa/flint/resource"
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

// ProfileRole describes one visible assignment on ProfileIdentity.
type ProfileRole = profile.Role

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

// ProfileFieldFromForm converts a standalone [form.Field] into a typed
// [ProfileField] so profile and staff-profile editors can reuse the fluent
// form package constructors (Text, Email, Textarea, Select, Checkbox, Date).
func ProfileFieldFromForm(f form.Field) (ProfileField, error) {
	if f.IsReadOnly {
		return ProfileField{}, fmt.Errorf("flint: read-only form field %q is not supported for profile editors", f.Key)
	}
	if f.SearchURL != "" || f.ChoiceMode != "" || f.MaxItems != 0 {
		return ProfileField{}, fmt.Errorf(
			"flint: advanced choice options on form field %q are not supported for profile editors", f.Key,
		)
	}
	out := ProfileField{
		Key:         f.Key,
		Label:       f.Label,
		Placeholder: f.PlaceholderText,
		Help:        f.HintText,
	}
	switch f.Kind {
	case resource.Text:
		switch f.InputType {
		case "", "email":
			out.Kind = ProfileText
		case resource.Date:
			out.Kind = ProfileDate
		default:
			return ProfileField{}, fmt.Errorf("flint: form input type %q is not supported for profile field %q", f.InputType, f.Key)
		}
	case resource.Textarea:
		out.Kind = ProfileTextarea
	case "checkbox":
		out.Kind = ProfileBoolean
	case resource.Select:
		out.Kind = ProfileSelect
		out.Options = make([]ProfileOption, len(f.Choices))
		for i, ch := range f.Choices {
			out.Options[i] = ProfileOption{Value: ch.Value, Label: ch.Label}
		}
	default:
		return ProfileField{}, fmt.Errorf("flint: form kind %q is not supported for profile field %q", f.Kind, f.Key)
	}
	return out, nil
}

// ProfileFieldsFromForm converts a list of [form.Field] declarations into typed
// [ProfileField] definitions.
func ProfileFieldsFromForm(list ...form.Field) ([]ProfileField, error) {
	result := make([]ProfileField, 0, len(list))
	for _, f := range list {
		converted, err := ProfileFieldFromForm(f)
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

// ProfileSectionFromForm constructs a [ProfileSection] using fluent [form.Field]
// declarations.
func ProfileSectionFromForm(key, title string, list ...form.Field) (ProfileSection, error) {
	converted, err := ProfileFieldsFromForm(list...)
	if err != nil {
		return ProfileSection{}, err
	}
	return ProfileSection{
		Key:    key,
		Title:  title,
		Fields: converted,
	}, nil
}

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
