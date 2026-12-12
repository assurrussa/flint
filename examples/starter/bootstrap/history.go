package bootstrap

import (
	"context"
	"errors"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	historyView    = "catalog.history.view"
	historyRestore = "catalog.history.restore"
)

func catalogueJournal(panel *flint.Config) *audit.Journal {
	panel.Access.Permissions = append(panel.Access.Permissions, historyView, historyRestore)
	return audit.New(audit.Config{Authorize: func(ctx context.Context, entry audit.Entry) error {
		// This starter has a single global catalogue. A host with tenants must
		// authorize the event's original scope as well as today's resource.
		if entry.Scope != "" {
			return audit.ErrForbidden
		}
		if err := flint.From(ctx).CheckAccess(ctx, historyView); err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				return audit.ErrForbidden
			}
			return err
		}
		return nil
	}})
}

func viewHistory[T any](ctx context.Context, _ T) error {
	return flint.From(ctx).CheckAccess(ctx, historyView)
}

func restoreHistory[T any](ctx context.Context, _ T) error {
	return flint.From(ctx).CheckAccess(ctx, historyRestore)
}

func catalogueHistory(
	env *config.Env, panel *flint.Config, modules []flint.Module, enabled bool,
) ([]flint.Module, []db.Migration) {
	if !enabled || !env.Bool("FLINT_DEMO_AUDIT", true) {
		return modules, nil
	}
	panel.Journal = catalogueJournal(panel)
	return append(modules, flint.AuditLog()), panel.Journal.Migrations()
}
