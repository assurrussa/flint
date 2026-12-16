package access

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/redis"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacredis"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

type (
	Principal = panel.Principal
	// ScopeRef identifies an application scope. Its zero value is panel-wide.
	ScopeRef = rbac.ScopeRef
	// Role groups permission keys, including stored inactive grants.
	Role = rbac.Role
	// Assignment gives a participant a role in a scope.
	Assignment = rbac.Assignment
	// Snapshot is a complete, consistent generation from an access source.
	Snapshot = rbac.Snapshot
	// Change describes one change at an expected generation.
	Change = rbac.Change
	// Source returns consistent generations for one panel installation.
	Source = rbac.Source
	// Manager applies authoritative changes atomically, including the last-manager check.
	Manager = rbac.Manager
	// Bus broadcasts committed generations to every subscribing process.
	Bus = rbaccache.Bus
	// Status reports the local authorization runtime to host operations code.
	Status = rbaccache.Status
)

const (
	// Manage grants global administration of the access catalogue.
	Manage = rbac.AccessManage
	// AppearanceUpdate grants edits to project-wide appearance.
	AppearanceUpdate = accesscheck.AppearanceUpdate
	// AddMember adds a participant to the panel.
	AddMember = rbac.AddMember
	// RemoveMember removes panel membership.
	RemoveMember = rbac.RemoveMember
	// CreateRole creates a role only when its ID does not already exist.
	CreateRole = rbac.CreateRole
	// PutRole creates or edits a role, preserving inactive grants unless explicitly removed.
	PutRole = rbac.PutRole
	// DeleteRole deletes a role.
	DeleteRole = rbac.DeleteRole
	// AssignRole grants a role to a participant.
	AssignRole = rbac.AssignRole
	// RevokeRole removes a role assignment.
	RevokeRole = rbac.RevokeRole
)

var (
	// ErrAccessUnavailable means an access decision could not be made.
	ErrAccessUnavailable = rbac.ErrUnavailable
	// ErrAccessDenied means the participant lacks the requested access.
	ErrAccessDenied = rbac.ErrDenied
	// ErrAccessReadOnly means the authoritative source does not support writes.
	ErrAccessReadOnly = rbac.ErrReadOnly
	// ErrAccessConflict means the catalogue changed since it was read.
	ErrAccessConflict = rbac.ErrConflict
	// ErrAccessRoleExists means a create-only operation found the same role ID.
	ErrAccessRoleExists = rbac.ErrRoleExists
	// ErrAccessInvalid means the change is invalid.
	ErrAccessInvalid = rbac.ErrInvalid
	// ErrAccessLastManager means a change would remove the final manager.
	ErrAccessLastManager = rbac.ErrLastManager
	// ErrAccessLastSuperuser means a change would remove the final active superuser.
	ErrAccessLastSuperuser = rbac.ErrLastSuperuser
)

// Policy returns the host's authoritative scopes for a delegated key.
// An empty result denies the permission. A zero ScopeRef grants the whole panel.
type Policy func(ctx context.Context, principal Principal) ([]ScopeRef, error)

// Config configures Flint RBAC, optional headless mode and the local
// administrator directory. Pass it to [Access].
type Config struct {
	// Headless installs RBAC storage, runtime and permission checks without the
	// Access management UI pages. Cannot be combined with Administrators.
	Headless bool
	// Administrators adds the local administrator directory to the Access UI.
	// Requires IndependentAuth and the built-in Access database store.
	Administrators bool
	// VerifyBootstrapTarget verifies that an operator-supplied identity names a
	// current account the host already admits to the panel, independently of this grant.
	// A custom admission policy must be reflected in this check. Return an
	// error to deny the grant. Required for host identities and custom admission;
	// default independent Flint accounts are checked by the access store.
	VerifyBootstrapTarget func(context.Context, Principal) error
	// Source defaults to Flint's database store.
	Source Source
	// Permissions declares additional permission keys for host operations.
	Permissions []string
	// Delegated binds registered business keys to host policies.
	Delegated map[string]Policy
	// Policies optionally replaces admission and business decisions.
	Policies *Policies
	// RefreshInterval defaults to 30 seconds. A zero MaxAge retains the last successful snapshot.
	RefreshInterval time.Duration
	MaxAge          time.Duration
	// Bus is an optional host broadcast adapter. RedisConnection instead uses a named Laravel connection.
	Bus             Bus
	RedisConnection string
	// InstallationID namespaces a Redis channel. Set the same ID on replicas and distinct IDs
	// for installations sharing a Redis server. By default it uses environment and table prefix.
	InstallationID string
}

// ResourcePermission returns the stable key for a registered resource operation.
func ResourcePermission(key string, operation resource.Operation) string {
	return accesscheck.ResourcePermission(key, string(operation))
}

// State belongs to exactly one installation and is never copied after publication.
type State struct {
	// Current checks the registration again after admission, including after host middleware.
	Current                       func() bool
	mu                            sync.Mutex
	access                        atomic.Pointer[Runtime]
	permissions, ownerPermissions map[string]bool
}

// Service binds a single registration to the host's admission and operation hooks.
type Service struct {
	State                        *State
	App                          *config.Config
	Prefix                       string
	Config                       *Config
	Independent, LegacyAdmission bool
	Invitations                  bool
	HostPolicy                   func(context.Context, Principal) error
	OperationContext             func(context.Context, *SocketAccess) (context.Context, Observation, error)
}

type Runtime struct {
	source   Source
	cache    *rbaccache.Cache
	lifetime <-chan struct{}
}

func (p *Service) newAccessSource(ctx context.Context) Source {
	if p.Config.Source != nil {
		return p.Config.Source
	}
	if p.Independent {
		return rbacsql.NewWithIndependentOwners(p.Prefix, db.From(ctx))
	}
	return rbacsql.New(p.Prefix, db.From(ctx))
}

func (p *Service) AccessBus(ctx context.Context, prefix string) (Bus, error) {
	cfg := p.Config
	if cfg.RedisConnection == "" {
		return cfg.Bus, nil
	}
	client, err := redis.Manager(ctx).Client(cfg.RedisConnection)
	if err != nil {
		return nil, err
	}
	id := cfg.InstallationID
	if id == "" {
		id = string(config.From(ctx).App.Env) + ":" + prefix
	}
	return rbacredis.New(client, id)
}

func (p *Service) startAccess(ctx context.Context) (*Runtime, error) {
	cfg := p.Config
	bus, err := p.AccessBus(ctx, p.Prefix)
	if err != nil {
		return nil, err
	}
	source := p.newAccessSource(ctx)
	cache, err := rbaccache.Start(ctx, source, rbaccache.Options{
		RefreshInterval: cfg.RefreshInterval, MaxAge: cfg.MaxAge, Bus: bus,
	})
	if err != nil {
		return nil, err
	}
	return &Runtime{source: source, cache: cache, lifetime: ctx.Done()}, nil
}

func (p *Service) registered(ctx context.Context) bool {
	return p.State != nil && p.App == config.From(ctx) && (p.State.Current == nil || p.State.Current())
}

// StartAccess starts the local snapshot and subscription using the application's
// context. Pass a context canceled at shutdown and call StopAccess before app.Close.
func (p *Service) StartAccess(ctx context.Context) error {
	ops := p.State
	if !p.registered(ctx) {
		return panel.ErrPanelNotRegistered
	}
	if p.Config == nil {
		return panel.ErrOperationUnavailable
	}
	if db.InTransaction(ctx) {
		return ErrAccessInvalid
	}
	ops.mu.Lock()
	defer ops.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if running := ops.access.Load(); running != nil {
		select {
		case <-running.lifetime:
			running.cache.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
		default:
			return nil
		}
	}
	runtime, err := p.startAccess(ctx)
	if err != nil {
		return err
	}
	ops.access.Store(runtime)
	return nil
}

// StopAccess cancels and joins Flint's background work.
func (p *Service) StopAccess() {
	if ops := p.State; ops != nil {
		ops.mu.Lock()
		defer ops.mu.Unlock()
		if runtime := ops.access.Swap(nil); runtime != nil {
			runtime.cache.Close()
		}
	}
}

// AccessReady reports whether this registered panel can authorize ordinary operations.
// A panel with RBAC disabled requires no access snapshot.
func (p *Service) AccessReady() bool {
	ops := p.State
	if ops == nil {
		return false
	}
	if p.Config == nil {
		return true
	}
	_, err := p.accessIndex()
	return err == nil
}

// WaitAccessReady waits for a usable access snapshot after StartAccess.
// Temporary load failures are retried by the background runtime. Waiting ends
// at cancellation or shutdown, and works without a worker when RBAC is disabled.
func (p *Service) WaitAccessReady(ctx context.Context) error {
	ops := p.State
	if ops == nil {
		return panel.ErrPanelNotRegistered
	}
	if p.Config == nil {
		return nil
	}
	if runtime := ops.access.Load(); runtime != nil {
		return runtime.cache.WaitReady(ctx)
	}
	return ErrAccessUnavailable
}

// Status gives the host diagnostics independently of RBAC admission.
func (p *Service) AccessStatus() Status {
	if runtime := p.Runtime(); runtime != nil {
		return runtime.cache.Status()
	}
	return Status{}
}

// WatchAccess observes coalesced local publications. On each signal, read
// the current membership for the host's connections. Cancel ctx to unsubscribe.
func (p *Service) WatchAccess(ctx context.Context) <-chan struct{} {
	if runtime := p.Runtime(); runtime != nil {
		return runtime.cache.Watch(ctx)
	}
	stopped := make(chan struct{})
	close(stopped)
	return stopped
}

// AccessMembership reads the current local membership for a verified identity.
// Intended for transports that own open connections. Session validity is checked by the host.
func (p *Service) AccessMembership(principal Principal) (bool, error) {
	index, err := p.accessIndex()
	if err != nil {
		return false, err
	}
	return index.Member(principal), nil
}

// NotifyAccessChange schedules a local reload and publishes a committed generation.
// Call it after a change committed outside Flint's management API.
func (p *Service) NotifyAccessChange(ctx context.Context, generation uint64) error {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.ErrForbidden
	}
	if runtime := p.Runtime(); runtime != nil {
		return runtime.cache.PublishChange(ctx, generation)
	}
	return ErrAccessUnavailable
}

func (p *Service) Runtime() *Runtime {
	if ops := p.State; ops != nil {
		return ops.access.Load()
	}
	return nil
}

func (runtime *Runtime) Initialized() bool {
	if runtime == nil {
		return false
	}
	select {
	case <-runtime.lifetime:
		return false
	default:
		return runtime.cache.Initialized()
	}
}

func (p *Service) accessIndex() (*rbac.Index, error) {
	if runtime := p.Runtime(); runtime != nil {
		return runtime.cache.Current()
	}
	return nil, ErrAccessUnavailable
}

func (p *Service) BindAccess(ctx context.Context, principal Principal) (context.Context, error) {
	if p.Config == nil {
		return ctx, nil
	}
	decision, err := p.AccessFor(ctx, principal, nil)
	if err != nil {
		return ctx, err
	}
	return accesscheck.Bind(ctx, decision), nil
}

func (p *Service) AccessFor(ctx context.Context, principal Principal, socket *SocketAccess) (Decision, error) {
	cfg := p.Config
	decision := Decision{
		owner: p.State, principal: principal, view: p.snapshotView(principal), socket: socket,
		policies: cfg.Policies, delegated: cfg.Delegated,
	}
	decision.admission = decision.view.observation
	if !p.AllowsAutonomousColdStart() && !p.Runtime().Initialized() {
		return decision, ErrAccessUnavailable
	}
	admission, err := p.authorizeAdmission(ctx, decision.view, socket)
	decision.admission = admission.observation
	decision.admissionUsedSnapshot = admission.usedSnapshot
	return decision, err
}

func (runtime *Runtime) Load(ctx context.Context) (Snapshot, error) { return runtime.source.Load(ctx) }

func (runtime *Runtime) PublishChange(ctx context.Context, generation uint64) error {
	return runtime.cache.PublishChange(ctx, generation)
}
