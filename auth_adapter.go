package flint

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

// ModelPolicy maps Flint resource operations to native Laravel Go auth abilities
// matching standard go.laravel.com/auth policies/* signatures (*T).
// Any nil policy method fails closed with [resource.ErrForbidden].
type ModelPolicy[U, T any] struct {
	ViewAny     func() auth.Ability[U]
	List        func() auth.Ability[U] // fallback alias for ViewAny
	View        func(*T) auth.Ability[U]
	Create      func() auth.Ability[U]
	Update      func(*T) auth.Ability[U]
	Delete      func(*T) auth.Ability[U]
	Restore     func(*T) auth.Ability[U]
	ForceDelete func(*T) auth.Ability[U]
	Export      func() auth.Ability[U]
	Import      func() auth.Ability[U]
}

// AuthorizeAbility adapts a Laravel Go [auth.Ability] or [auth.GuestAbility]
// to a Flint route, slot, navigation or dashboard widget authorization callback.
// A 404 [*auth.Denial] maps to [resource.ErrNotFound]; any other [*auth.Denial]
// maps to [resource.ErrForbidden]. A nil ability or missing or mismatched
// guard fails closed, including for guest abilities.
func AuthorizeAbility[U any, A ~func(context.Context, *U) error](ability A) func(*web.Request) error {
	if ability == nil {
		return func(*web.Request) error { return resource.ErrForbidden }
	}
	return func(r *web.Request) error {
		user, ok := guardUser[U](r)
		if !ok {
			return resource.ErrForbidden
		}
		return mapAuthError(auth.AuthorizeFor(r, user, ability))
	}
}

// Laravel Go panics on a missing guard or a different user type. Limit recovery
// to that lookup, leaving the policy itself outside. A real guest is (nil, true).
func guardUser[U any](ctx context.Context) (user *U, ok bool) {
	defer func() {
		if recover() != nil {
			user, ok = nil, false
		}
	}()
	return auth.User[U](ctx), true
}

// AuthorizeModel adapts a typed [ModelPolicy] to [Resource].Authorize.
// The context must carry the matching Laravel guard or [auth.WithUser].
// Use [AuthorizeModelFor] for principals without a guard, including workers.
func AuthorizeModel[U, T any](policy ModelPolicy[U, T]) func(context.Context, resource.Operation, *T) error {
	return func(ctx context.Context, op resource.Operation, row *T) error {
		ability, ok := policy.abilityFor(op, row)
		if !ok || ability == nil {
			return resource.ErrForbidden
		}
		user, ok := guardUser[U](ctx)
		if !ok {
			return resource.ErrForbidden
		}
		return mapAuthError(auth.AuthorizeFor(ctx, user, ability))
	}
}

// AuthorizeModelFor resolves a typed host actor for each policy check from
// the verified Flint principal. The host must validate the namespace, exact
// subject, membership and current account status. A missing principal, nil
// resolver or nil user fails closed. The Laravel guard is never a fallback.
func AuthorizeModelFor[U, T any](
	policy ModelPolicy[U, T], resolve func(context.Context, Principal) (*U, error),
) func(context.Context, resource.Operation, *T) error {
	return func(ctx context.Context, op resource.Operation, row *T) error {
		principal, ok := PrincipalFrom(ctx)
		if !ok || !principal.Valid() || resolve == nil {
			return resource.ErrForbidden
		}
		ability, ok := policy.abilityFor(op, row)
		if !ok || ability == nil {
			return resource.ErrForbidden
		}
		user, err := resolve(ctx, principal)
		if err != nil {
			return mapAuthError(err)
		}
		if user == nil {
			return resource.ErrForbidden
		}
		return mapAuthError(auth.AuthorizeFor(ctx, user, ability))
	}
}

func (p ModelPolicy[U, T]) abilityFor(op resource.Operation, row *T) (auth.Ability[U], bool) {
	switch op {
	case resource.List:
		if row != nil && p.View != nil {
			return p.View(row), true
		}
		if p.ViewAny != nil {
			return p.ViewAny(), true
		}
		if p.List != nil {
			return p.List(), true
		}
		return nil, false
	case resource.Create:
		if p.Create == nil {
			return nil, false
		}
		return p.Create(), true
	case resource.Export:
		if p.Export == nil {
			return nil, false
		}
		return p.Export(), true
	case resource.Import:
		if p.Import == nil {
			return nil, false
		}
		return p.Import(), true
	case resource.Update:
		if p.Update == nil || row == nil {
			return nil, false
		}
		return p.Update(row), true
	case resource.Delete:
		if p.Delete == nil || row == nil {
			return nil, false
		}
		return p.Delete(row), true
	case resource.Restore:
		if p.Restore == nil || row == nil {
			return nil, false
		}
		return p.Restore(row), true
	case resource.ForceDelete:
		if p.ForceDelete == nil || row == nil {
			return nil, false
		}
		return p.ForceDelete(row), true
	default:
		return nil, false
	}
}

// AuthorizeOperations builds a fail-closed [Resource].Authorize callback for
// Host Auth applications that do not install the RBAC access module. It checks
// that a valid Principal is bound, op is explicitly listed in ops, and every
// optional rule returns nil.
func AuthorizeOperations[T any](
	ops []resource.Operation, rules ...ResourceAuthRule[T],
) func(context.Context, resource.Operation, *T) error {
	allowed := slices.Clone(ops)
	return func(ctx context.Context, op resource.Operation, row *T) error {
		principal, ok := PrincipalFrom(ctx)
		if !ok || !principal.Valid() {
			return resource.ErrForbidden
		}
		if !slices.Contains(allowed, op) {
			return resource.ErrForbidden
		}
		for _, rule := range rules {
			if rule == nil {
				return resource.ErrForbidden
			}
			if err := rule(ctx, op, row); err != nil {
				return err
			}
		}
		return nil
	}
}

// Revision configures optimistic concurrency checks using a monotonic integer
// revision column on the model.
func Revision(column string) Concurrency {
	return Concurrency{RevisionColumn: column}
}

// SnapshotConcurrency configures optimistic concurrency checks by comparing
// editable columns and related IDs without requiring a revision column.
func SnapshotConcurrency() Concurrency {
	return Concurrency{Snapshot: true}
}

// LastWriteWins explicitly opts an editable resource out of optimistic locking.
func LastWriteWins() Concurrency {
	return Concurrency{LastWriteWins: true}
}

// ResourceAuthRule refines [AuthorizeRBAC] with an operation- or record-level check.
// Return nil to allow, [resource.ErrForbidden] to deny, or another error to fail closed.
type ResourceAuthRule[T any] func(ctx context.Context, op resource.Operation, row *T) error

// DenyOperationWhen denies op whenever predicate returns true for the target record.
// For collection-level calls where row is nil, it does not deny on its own.
func DenyOperationWhen[T any](op resource.Operation, predicate func(context.Context, T) bool) ResourceAuthRule[T] {
	return func(ctx context.Context, current resource.Operation, row *T) error {
		if current != op || row == nil {
			return nil
		}
		if predicate == nil || predicate(ctx, *row) {
			return resource.ErrForbidden
		}
		return nil
	}
}

// AllowOperationWhen narrows op so it is permitted only when predicate returns true
// for the target record. A nil predicate fails closed.
func AllowOperationWhen[T any](op resource.Operation, predicate func(context.Context, T) bool) ResourceAuthRule[T] {
	return func(ctx context.Context, current resource.Operation, row *T) error {
		if current != op || row == nil {
			return nil
		}
		if predicate == nil || !predicate(ctx, *row) {
			return resource.ErrForbidden
		}
		return nil
	}
}

// AuthorizeRBAC builds a fail-closed [Resource].Authorize callback backed by
// Flint's Access RBAC permissions (<resourceKey>.<operation>) plus optional
// per-record narrowing rules. Unknown operations and missing principals are denied.
func AuthorizeRBAC[T any](
	resourceKey string, rules ...ResourceAuthRule[T],
) func(context.Context, resource.Operation, *T) error {
	return func(ctx context.Context, op resource.Operation, row *T) error {
		if _, ok := PrincipalFrom(ctx); !ok {
			return resource.ErrForbidden
		}
		permission := ResourcePermission(resourceKey, op)
		if permission == "" {
			return resource.ErrForbidden
		}
		if !Can(ctx, permission) {
			return resource.ErrForbidden
		}
		for _, rule := range rules {
			if rule == nil {
				return resource.ErrForbidden
			}
			if err := rule(ctx, op, row); err != nil {
				return err
			}
		}
		return nil
	}
}

func mapAuthError(err error) error {
	var denial *auth.Denial
	if !errors.As(err, &denial) {
		return err
	}
	if failure := accesscheck.PolicyFailure(err, func(cause error) bool {
		var d *auth.Denial
		return errors.As(cause, &d)
	}); failure != nil {
		return failure
	}
	if denial != nil && denial.Status == http.StatusNotFound {
		return resource.ErrNotFound
	}
	return resource.ErrForbidden
}
