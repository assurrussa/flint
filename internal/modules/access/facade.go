package access

import (
	"context"
	"time"
)

// Feature carries module configuration captured by [Module] before panel compilation.
type Feature struct {
	Config Config
	Err    error
}

// FacadeService exposes RBAC runtime lifecycle, authorization checks and catalogue management for a panel.
type FacadeService struct {
	resolve func() *Service
}

// NewFacadeService binds panel-owned access resolution to a value facade.
func NewFacadeService(resolve func() *Service) FacadeService {
	return FacadeService{resolve: resolve}
}

func (s FacadeService) svc() *Service {
	if s.resolve == nil {
		return &Service{}
	}
	return s.resolve()
}

// Start starts the local snapshot and subscription using the application's
// context. Pass a context canceled at shutdown and call Stop before app.Close.
func (s FacadeService) Start(ctx context.Context) error { return s.svc().StartAccess(ctx) }

// Stop cancels and joins Flint's background work.
func (s FacadeService) Stop() { s.svc().StopAccess() }

// Ready reports whether this registered panel can authorize ordinary operations.
// A panel with RBAC disabled requires no access snapshot.
func (s FacadeService) Ready() bool { return s.svc().AccessReady() }

// WaitReady waits for a usable access snapshot after Start.
// Temporary load failures are retried by the background runtime. Waiting ends
// at cancellation or shutdown, and works without a worker when RBAC is disabled.
func (s FacadeService) WaitReady(ctx context.Context) error { return s.svc().WaitAccessReady(ctx) }

// Status gives the host diagnostics independently of RBAC admission.
func (s FacadeService) Status() Status { return s.svc().AccessStatus() }

// Watch observes coalesced local publications. On each signal, read
// the current membership for the host's connections. Cancel ctx to unsubscribe.
func (s FacadeService) Watch(ctx context.Context) <-chan struct{} { return s.svc().WatchAccess(ctx) }

// Membership reads the current local membership for a verified identity.
// Intended for transports that own open connections. Session validity is checked by the host.
func (s FacadeService) Membership(principal Principal) (bool, error) {
	return s.svc().AccessMembership(principal)
}

// NotifyChange schedules a local reload and publishes a committed generation.
// Call it after a change committed outside Flint's management API.
func (s FacadeService) NotifyChange(ctx context.Context, generation uint64) error {
	return s.svc().NotifyAccessChange(ctx, generation)
}

// Check checks a host operation under the same admission and scope rules as Flint.
func (s FacadeService) Check(ctx context.Context, permission string, scopes ...ScopeRef) error {
	return s.svc().CheckAccess(ctx, permission, scopes...)
}

// Evaluate checks a registered operation and returns its authorization
// freshness. The caller supplies the verified principal in the Laravel app
// context. Use Socket only for trusted socket metadata verified by an adapter.
func (s FacadeService) Evaluate(ctx context.Context, request Request) (Observation, error) {
	return s.svc().EvaluateAccess(ctx, request)
}

// CanManage checks cached eligibility for displaying the access navigation.
func (s FacadeService) CanManage(ctx context.Context) error { return s.svc().CanManageAccess(ctx) }

// Permissions returns all the permission keys registered for this panel.
func (s FacadeService) Permissions() []string { return s.svc().AccessPermissions() }

// Writable reports whether the configured authoritative source accepts changes.
func (s FacadeService) Writable() bool { return s.svc().AccessWritable() }

// Read reads the authoritative catalogue and checks the manager in the same generation.
func (s FacadeService) Read(ctx context.Context) (Snapshot, error) { return s.svc().ReadAccess(ctx) }

// Change applies a change with a fresh authoritative check and publishes
// its committed generation. Publish failure is recorded by the runtime.
func (s FacadeService) Change(ctx context.Context, change Change) (uint64, error) {
	return s.svc().ChangeAccess(ctx, change)
}

// CreateRole inserts a new role at expectedGeneration. It rejects existing IDs
// and requires a verified manager.
func (s FacadeService) CreateRole(ctx context.Context, expectedGeneration uint64, role Role) (uint64, error) {
	return s.svc().CreateRole(ctx, expectedGeneration, role)
}

// AssignRole grants a role to an existing participant at expectedGeneration.
// It retains the assignment's scope and the checks performed by Change.
func (s FacadeService) AssignRole(
	ctx context.Context, expectedGeneration uint64, assignment Assignment,
) (uint64, error) {
	return s.svc().AssignRole(ctx, expectedGeneration, assignment)
}

// WatchChanges observes locally published generations. The first,
// missed, or ambiguous change reconciles the whole installation. Cancel ctx to stop.
func (s FacadeService) WatchChanges(ctx context.Context) <-chan Invalidation {
	return s.svc().WatchAccessChanges(ctx)
}

// ValidateRevocationDelay checks the maximum window between successful
// RCU observations, plus the reserve required by a transport to renew a lease.
func (s FacadeService) ValidateRevocationDelay(delay, reserve time.Duration) error {
	return s.svc().ValidateAccessRevocationDelay(delay, reserve)
}
