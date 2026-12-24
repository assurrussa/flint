package bootstrap

import (
	"context"
	"errors"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/config"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/resource"
)

const (
	historyView    = "catalog.history.view"
	historyRestore = "catalog.history.restore"
)

func catalogueJournal(access *flintaccess.Config) *audit.Journal {
	access.Permissions = append(access.Permissions, historyView, historyRestore)
	return audit.New(audit.Config{Authorize: func(ctx context.Context, entry audit.Entry) error {
		// This starter has a single global catalogue. A host with tenants must
		// authorize the event's original scope as well as today's resource.
		if entry.Scope != "" {
			return audit.ErrForbidden
		}
		if err := flint.From(ctx).Access().Check(ctx, historyView); err != nil {
			if errors.Is(err, resource.ErrForbidden) {
				return audit.ErrForbidden
			}
			return err
		}
		return nil
	}})
}

func viewHistory[T any](ctx context.Context, _ T) error {
	return flint.From(ctx).Access().Check(ctx, historyView)
}

func restoreHistory[T any](ctx context.Context, _ T) error {
	return flint.From(ctx).Access().Check(ctx, historyRestore)
}

func catalogueHistory(
	env *config.Env, panel *flint.Config, access *flintaccess.Config, enabled bool,
) ([]flint.Module, []db.Migration) {
	if !enabled || !env.Bool("FLINT_DEMO_AUDIT", true) {
		return nil, nil
	}
	panel.Journal = catalogueJournal(access)
	return []flint.Module{history.AuditModule()}, panel.Journal.Migrations()
}
