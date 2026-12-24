package flint

import (
	"errors"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/modules/staffprofiles"
	"github.com/assurrussa/flint/internal/panelweb"
)

// StaffProfileOptions configures delegated staff profile viewing and editing over a host directory.
type StaffProfileOptions = staffprofiles.Options

// StaffFieldGrants declares which profile fields an actor can read and edit for one employee.
type StaffFieldGrants = staffprofiles.FieldGrants

// StaffListQuery holds normalized search and pagination parameters for listing managed employees.
type StaffListQuery = staffprofiles.ListQuery

// StaffListItem summarizes one employee in the delegated staff directory.
type StaffListItem = staffprofiles.ListItem

// StaffListPage is one paginated response from the host employee directory.
type StaffListPage = staffprofiles.ListPage

// StaffRecord carries the authorized values and CAS version of one target employee profile.
type StaffRecord = staffprofiles.Record

// StaffSaveInput carries the expected CAS version and submitted authorized field values.
type StaffSaveInput = staffprofiles.SaveInput

// StaffSaveResult reports the new CAS version and whether the save persisted a change.
type StaffSaveResult = staffprofiles.SaveResult

// StaffProfileUpdated is dispatched via go.laravel.com/event after a delegated profile update.
// It contains only Actor, TargetID, and ChangedKeys — never personal field values.
type StaffProfileUpdated = staffprofiles.UpdatedEvent

// ErrStaffVersionConflict signals a CAS version mismatch during delegated staff profile saves.
var ErrStaffVersionConflict = staffprofiles.ErrVersionConflict

// StaffProfiles installs an isolated module for delegated editing of host-managed staff profiles.
// Credential and access fields are strictly denied; audit entries and events never store personal values.
func StaffProfiles(options StaffProfileOptions) Module {
	var (
		boundPanel        *Panel
		hasAdminDirectory bool
	)
	hooks := staffprofiles.HostHooks{
		Journal: func() *audit.Journal {
			if boundPanel == nil {
				return nil
			}
			return boundPanel.config.Journal
		},
		AdminDirectoryURL: func(r *web.Request) string {
			if boundPanel == nil || !hasAdminDirectory {
				return ""
			}
			if err := boundPanel.Access().CanManage(r.Context()); err != nil {
				return ""
			}
			return panelweb.URL(panelweb.BasePath(r.Context()), accessAdministratorsPath)
		},
		BindCompile: func(module *panelweb.Module, validate func() error) {
			panelweb.SetCompileHooks(module, func(raw any) error {
				ctx, ok := raw.(*compileContext)
				if !ok {
					return errors.New("flint: invalid staff profiles compile context")
				}
				if err := validate(); err != nil {
					return err
				}
				boundPanel = ctx.panel
				for _, m := range ctx.modules {
					for _, nav := range m.Navigation {
						if nav.ID == accessAdministratorsID && nav.Path == accessAdministratorsPath {
							hasAdminDirectory = true
						}
					}
				}
				return nil
			}, nil)
		},
	}
	return staffprofiles.New(options, hooks)
}
