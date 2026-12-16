package accesscheck

import (
	"context"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// IndependentOwner requires an unrestricted independent account and a fresh
// system-role grant from the request's existing generation.
func IndependentOwner(ctx context.Context) error {
	d, ok := From(ctx).(interface {
		Principal() panel.Principal
		Superuser() (bool, error)
	})
	if !ok || !AllowsMutation(ctx) || d.Principal().Namespace != panel.AdminNamespace {
		return resource.ErrForbidden
	}
	owner, err := d.Superuser()
	if err != nil {
		return err
	}
	if !owner {
		return resource.ErrForbidden
	}
	return nil
}
