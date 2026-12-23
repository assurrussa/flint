// Package profile exposes personal account profile and delegated staff profile modules,
// typed field definitions, and fluent form-to-profile adapters.
package profile

import (
	"fmt"

	"github.com/assurrussa/flint/form"
	profilemod "github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/modules/staffprofiles"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// Text is a single-line text input (default).
	Text FieldKind = profilemod.KindText
	// Textarea is a multi-line text input.
	Textarea FieldKind = profilemod.KindTextarea
	// Select selects one value from declared Option choices.
	Select FieldKind = profilemod.KindSelect
	// Boolean is a boolean checkbox value.
	Boolean FieldKind = profilemod.KindBoolean
	// Date is a calendar date without a time of day (go.laravel.com/date.Date).
	Date FieldKind = profilemod.KindDate
)

// ErrStaffVersionConflict signals a CAS version mismatch during delegated staff profile saves.
var ErrStaffVersionConflict = staffprofiles.ErrVersionConflict

type (
	// Identity contains the public information displayed by Flint.
	Identity = profilemod.Identity
	// Role describes one visible assignment on Identity.
	Role = profilemod.Role
	// FieldKind selects the typed input control for a profile field.
	FieldKind = profilemod.FieldKind
	// Option declares one allowed choice for a Select field.
	Option = profilemod.Option
	// Field declares one typed input on a personal or delegated staff profile.
	Field = profilemod.Field
	// Section groups declared Field items under a heading and optional description.
	Section = profilemod.Section
	// Values holds typed profile values with exact omit / null / false / "" / date semantics.
	Values = profilemod.Values
	// Editor connects editable fields to the host's data for a verified principal.
	Editor = profilemod.Editor
	// Options configures the account menu and optional profile editor.
	Options = profilemod.Options

	// StaffOptions configures delegated staff profile viewing and editing over a host directory.
	StaffOptions = staffprofiles.Options
	// StaffFieldGrants declares which profile fields an actor can read and edit for one employee.
	StaffFieldGrants = staffprofiles.FieldGrants
	// StaffListQuery holds normalized search and pagination parameters for listing managed employees.
	StaffListQuery = staffprofiles.ListQuery
	// StaffListItem summarizes one employee in the delegated staff directory.
	StaffListItem = staffprofiles.ListItem
	// StaffListPage is one paginated response from the host employee directory.
	StaffListPage = staffprofiles.ListPage
	// StaffRecord carries the authorized values and CAS version of one target employee profile.
	StaffRecord = staffprofiles.Record
	// StaffSaveInput carries the expected CAS version and submitted authorized field values.
	StaffSaveInput = staffprofiles.SaveInput
	// StaffSaveResult reports the new CAS version and whether the save persisted a change.
	StaffSaveResult = staffprofiles.SaveResult
	// StaffUpdated is dispatched via go.laravel.com/event after a delegated profile update.
	StaffUpdated = staffprofiles.UpdatedEvent
)

// Module adds the account menu and a profile page. Without an editor it is read-only.
func Module(options Options) panelweb.Module { return profilemod.New(options) }

// StaffModule installs an isolated module for delegated editing of host-managed staff profiles.
// Credential and access fields are strictly denied; audit entries and events never store personal values.
func StaffModule(options StaffOptions) panelweb.Module {
	module := staffprofiles.New(options, staffprofiles.HostHooks{})
	panelweb.SetModuleFeature(&module, staffprofiles.Feature{Options: options})
	return module
}

// FieldFromForm converts a standalone [form.Field] into a typed [Field]
// so profile and staff-profile editors can reuse the fluent form constructors.
func FieldFromForm(f form.Field) (Field, error) {
	if f.IsReadOnly {
		return Field{}, fmt.Errorf("flint: read-only form field %q is not supported for profile editors", f.Key)
	}
	if f.SearchURL != "" || f.ChoiceMode != "" || f.MaxItems != 0 {
		return Field{}, fmt.Errorf(
			"flint: advanced choice options on form field %q are not supported for profile editors", f.Key,
		)
	}
	out := Field{
		Key:         f.Key,
		Label:       f.Label,
		Placeholder: f.PlaceholderText,
		Help:        f.HintText,
	}
	switch f.Kind {
	case resource.Text:
		switch f.InputType {
		case "", "email":
			out.Kind = Text
		case resource.Date:
			out.Kind = Date
		default:
			return Field{}, fmt.Errorf("flint: form input type %q is not supported for profile field %q", f.InputType, f.Key)
		}
	case resource.Textarea:
		out.Kind = Textarea
	case "checkbox":
		out.Kind = Boolean
	case resource.Select:
		out.Kind = Select
		out.Options = make([]Option, len(f.Choices))
		for i, ch := range f.Choices {
			out.Options[i] = Option{Value: ch.Value, Label: ch.Label}
		}
	default:
		return Field{}, fmt.Errorf("flint: form kind %q is not supported for profile field %q", f.Kind, f.Key)
	}
	return out, nil
}

// FieldsFromForm converts a list of [form.Field] declarations into typed [Field] definitions.
func FieldsFromForm(list ...form.Field) ([]Field, error) {
	result := make([]Field, 0, len(list))
	for _, f := range list {
		converted, err := FieldFromForm(f)
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

// SectionFromForm constructs a [Section] using fluent [form.Field] declarations.
func SectionFromForm(key, title string, list ...form.Field) (Section, error) {
	converted, err := FieldsFromForm(list...)
	if err != nil {
		return Section{}, err
	}
	return Section{
		Key:    key,
		Title:  title,
		Fields: converted,
	}, nil
}
