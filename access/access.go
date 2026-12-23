// Package access exposes Flint's optional RBAC module, policies, runtime service,
// catalogue management types, and authorization constants.
package access

import (
	accessmod "github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/modules/rolepreview"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// Manage grants global administration of the access catalogue.
	Manage = accessmod.Manage
	// AppearanceUpdate grants edits to project-wide appearance.
	AppearanceUpdate = accessmod.AppearanceUpdate
	// Preview grants entry to the read-only role preview.
	Preview = rolepreview.AccessPreview
	// AddMember adds a participant to the panel.
	AddMember = accessmod.AddMember
	// RemoveMember removes panel membership.
	RemoveMember = accessmod.RemoveMember
	// CreateRole creates a role only when its ID does not already exist.
	CreateRole = accessmod.CreateRole
	// PutRole creates or edits a role, preserving inactive grants unless explicitly removed.
	PutRole = accessmod.PutRole
	// DeleteRole deletes a role.
	DeleteRole = accessmod.DeleteRole
	// AssignRole grants a role to a participant.
	AssignRole = accessmod.AssignRole
	// RevokeRole removes a role assignment.
	RevokeRole = accessmod.RevokeRole
	// Deny is the default, including a zero-value Decision.
	Deny = accessmod.Deny
	// All permits the entire panel for the requested key.
	All = accessmod.All
	// Scopes permits just the named scopes. An empty set grants nothing.
	Scopes = accessmod.Scopes
	// Check checks an operation against its supplied scopes.
	Check = accessmod.Check
	// QueryGrants asks for all scopes that may be used in a SQL predicate.
	QueryGrants = accessmod.QueryGrants
	// SocketSubscribe covers admission and renewal of a protected subscription.
	SocketSubscribe = accessmod.SocketSubscribe
	// SocketDeliver evaluates a particular event for an authorized subscription.
	SocketDeliver = accessmod.SocketDeliver
)

var (
	// ErrUnavailable means an access decision could not be made.
	ErrUnavailable = accessmod.ErrAccessUnavailable
	// ErrDenied means the participant lacks the requested access.
	ErrDenied = accessmod.ErrAccessDenied
	// ErrReadOnly means the authoritative source does not support writes.
	ErrReadOnly = accessmod.ErrAccessReadOnly
	// ErrConflict means the catalogue changed since it was read.
	ErrConflict = accessmod.ErrAccessConflict
	// ErrRoleExists means a create-only operation found the same role ID.
	ErrRoleExists = accessmod.ErrAccessRoleExists
	// ErrInvalid means the change is invalid.
	ErrInvalid = accessmod.ErrAccessInvalid
	// ErrLastManager means a change would remove the final manager.
	ErrLastManager = accessmod.ErrAccessLastManager
	// ErrLastSuperuser means a change would remove the final active superuser.
	ErrLastSuperuser = accessmod.ErrAccessLastSuperuser
)

type (
	// Service exposes RBAC runtime lifecycle, authorization checks and catalogue management for a panel.
	Service = accessmod.FacadeService
	// Config configures Flint RBAC, optional headless mode and the local administrator directory.
	Config = accessmod.Config
	// Policies opts in to independent panel admission and business policies.
	Policies = accessmod.Policies
	// BusinessPolicy provides the final grant for one operation.
	BusinessPolicy = accessmod.BusinessPolicy
	// Role groups permission keys, including stored inactive grants.
	Role = accessmod.Role
	// Assignment gives a participant a role in a scope.
	Assignment = accessmod.Assignment
	// ScopeRef identifies an application scope. Its zero value is panel-wide.
	ScopeRef = accessmod.ScopeRef
	// Snapshot is a complete, consistent generation from an access source.
	Snapshot = accessmod.Snapshot
	// SnapshotView lets a policy read one immutable generation of Flint's usual grants.
	SnapshotView = accessmod.SnapshotView
	// Change describes one change at an expected generation.
	Change = accessmod.Change
	// Source returns consistent generations for one panel installation.
	Source = accessmod.Source
	// Manager applies authoritative changes atomically, including the last-manager check.
	Manager = accessmod.Manager
	// Bus broadcasts committed generations to every subscribing process.
	Bus = accessmod.Bus
	// Status reports the local authorization runtime to host operations code.
	Status = accessmod.Status
	// Decision provides the grant and its optional freshness metadata.
	Decision = accessmod.PolicyDecision
	// Mode identifies the kind of an explicit business grant.
	Mode = accessmod.Mode
	// Intent distinguishes an operation from a request for query grants.
	Intent = accessmod.Intent
	// Request describes the operation and any verified target scopes.
	Request = accessmod.Request
	// AdmissionRequest identifies the authenticated participant seeking panel access.
	AdmissionRequest = accessmod.AdmissionRequest
	// AdmissionDecision grants panel admission.
	AdmissionDecision = accessmod.AdmissionDecision
	// Observation is the freshness of the sources used for an authorization.
	Observation = accessmod.Observation
	// Invalidation describes a published generation and the participants known to have changed.
	Invalidation = accessmod.Invalidation
	// SocketAccess carries trusted metadata from a socket adapter.
	SocketAccess = accessmod.SocketAccess
	// SocketAccessAction distinguishes subscription admission from event delivery.
	SocketAccessAction = accessmod.SocketAccessAction
	// AdministratorTrashed is dispatched after the built-in administrator directory
	// commits moving an account to the trash.
	AdministratorTrashed = accessmod.AdministratorTrashed
	// AdministratorRestored is dispatched after the built-in administrator directory
	// commits restoring an account.
	AdministratorRestored = accessmod.AdministratorRestored
)

// Module installs RBAC runtime, authorization checks and, unless Headless is set,
// the access management UI. Set Administrators to include the local administrator
// directory (requires adminauth.Module and the built-in Access store).
func Module(cfg ...Config) panelweb.Module {
	module, settings, err := accessmod.Module(cfg...)
	panelweb.SetModuleFeature(&module, accessmod.Feature{Config: settings, Err: err})
	return module
}
