package flint

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

// ModelPolicy maps Flint resource operations to native Laravel Go auth abilities.
// Any nil policy method fails closed with [resource.ErrForbidden].
type ModelPolicy[U, T any] struct {
	List    func() auth.Ability[U]
	Create  func() auth.Ability[U]
	Update  func(T) auth.Ability[U]
	Delete  func(T) auth.Ability[U]
	Restore func(T) auth.Ability[U]
	Export  func() auth.Ability[U]
	Import  func() auth.Ability[U]
}

// AuthorizeAbility adapts a Laravel Go [auth.Ability] or [auth.GuestAbility]
// to a Flint route, slot, navigation or dashboard widget authorization callback.
// A 404 [*auth.Denial] maps to [resource.ErrNotFound]; any other [*auth.Denial]
// maps to [resource.ErrForbidden]. A nil ability fails closed.
func AuthorizeAbility[U any, A ~func(context.Context, *U) error](ability A) func(*web.Request) error {
	if ability == nil {
		return func(*web.Request) error { return resource.ErrForbidden }
	}
	return func(r *web.Request) error {
		return mapAuthError(auth.Authorize[U](r, ability))
	}
}

// AuthorizeModel adapts a typed [ModelPolicy] to [ModelOptions].Authorize.
// Unconfigured operations and nil record pointers on record-level operations
// fail closed with [resource.ErrForbidden].
func AuthorizeModel[U, T any](policy ModelPolicy[U, T]) func(context.Context, resource.Operation, *T) error {
	return func(ctx context.Context, op resource.Operation, row *T) error {
		ability, ok := policy.abilityFor(op, row)
		if !ok || ability == nil {
			return resource.ErrForbidden
		}
		return mapAuthError(auth.Authorize[U](ctx, ability))
	}
}

func (p ModelPolicy[U, T]) abilityFor(op resource.Operation, row *T) (auth.Ability[U], bool) {
	switch op {
	case resource.List:
		if p.List == nil {
			return nil, false
		}
		return p.List(), true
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
		return p.Update(*row), true
	case resource.Delete:
		if p.Delete == nil || row == nil {
			return nil, false
		}
		return p.Delete(*row), true
	case resource.Restore:
		if p.Restore == nil || row == nil {
			return nil, false
		}
		return p.Restore(*row), true
	default:
		return nil, false
	}
}

func mapAuthError(err error) error {
	if err == nil {
		return nil
	}
	var denial *auth.Denial
	if errors.As(err, &denial) {
		if denial.Status == http.StatusNotFound {
			return resource.ErrNotFound
		}
		return resource.ErrForbidden
	}
	return err
}
