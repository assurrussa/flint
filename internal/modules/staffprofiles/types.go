// Package staffprofiles implements delegated editing of host-managed staff profiles.
// It is intentionally isolated from personal profile editing and from access/credential storage.
package staffprofiles

import (
	"context"
	"errors"

	"github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/panel"
)

const (
	// DefaultID is the default module and navigation identifier for delegated staff profiles.
	DefaultID = "flint.staff-profiles"
	// DefaultPath is the default panel-relative path for delegated staff profiles.
	DefaultPath = "/staff"
	// Page is the Inertia page component name rendered for delegated staff profiles.
	Page = "Flint/StaffProfiles"
)

// ErrVersionConflict signals that the target staff profile version changed since it was loaded.
var ErrVersionConflict = errors.New("staff profile version conflict")

// Field declares one editable/readable host staff profile field.
type Field = profile.Field

// Section groups staff profile fields under a localized heading and optional description.
type Section = profile.Section

// Values carries typed staff profile values with exact omit / null / false / "" / date semantics.
type Values = profile.Values

// FieldGrants specifies which declared fields the actor may read and edit for one target employee.
type FieldGrants struct {
	Readable []string
	Editable []string
}

// ListQuery carries normalized search and pagination parameters for listing managed employees.
type ListQuery struct {
	Search   string
	Page     int
	PageSize int
}

// ListItem summarizes one visible employee in the delegated staff directory.
type ListItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle,omitempty"`
	Values   Values `json:"values,omitempty"`
	Editable bool   `json:"editable"`
}

// ListPage is one paginated slice of employees visible to the current actor.
type ListPage struct {
	Items    []ListItem `json:"items"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
	Total    int        `json:"total"`
}

// Record holds the authorized values and CAS version of one target employee profile.
type Record struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle,omitempty"`
	Values   Values `json:"values"`
}

// SaveInput carries the optimistic CAS version and submitted authorized typed field values.
type SaveInput struct {
	ExpectedVersion string
	Values          Values
}

// SaveResult reports the resulting version and whether the host persisted a change.
type SaveResult struct {
	Version string
	Changed bool
}

// UpdatedEvent is dispatched via go.laravel.com/event after a delegated profile update commits.
// It strictly omits personal field values to keep audit/event streams PII-free.
type UpdatedEvent struct {
	ModuleID    string
	Actor       panel.Principal
	TargetID    string
	ChangedKeys []string
}

// Options configures the delegated staff profile module over a host-owned employee directory.
type Options struct {
	ID       string
	Path     string
	Title    string
	Titles   map[string]string
	Parent   string
	Order    int
	Hidden   bool
	PageSize int
	Fields   []Field
	Sections []Section

	// CanAccess optionally gates entry to the staff list page and sidebar item.
	CanAccess func(ctx context.Context, actor panel.Principal) error
	// List returns the scoped, searched, paginated employees visible to actor.
	List func(ctx context.Context, actor panel.Principal, query ListQuery) (ListPage, error)
	// Authorize computes per-employee readable and editable field grants for actor.
	// Return resource.ErrForbidden or resource.ErrNotFound when the employee is outside scope.
	Authorize func(ctx context.Context, actor panel.Principal, targetID string) (FieldGrants, error)
	// Load loads the current employee record for the explicitly granted readable fields.
	Load func(ctx context.Context, actor panel.Principal, targetID string, allowedFields []string) (Record, error)
	// Validate optionally validates and normalizes submitted values in place, returning field error messages.
	Validate func(ctx context.Context, actor panel.Principal, targetID string, values Values) (map[string]string, error)
	// Save persists only the submitted authorized keys using CAS against ExpectedVersion.
	// Return ErrVersionConflict when the stored version no longer matches ExpectedVersion.
	Save func(ctx context.Context, actor panel.Principal, targetID string, input SaveInput) (SaveResult, error)
}
