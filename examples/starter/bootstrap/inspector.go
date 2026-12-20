package bootstrap

import (
	"errors"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/inspector"
)

const (
	inspectPages   = "inspector.view"
	inspectQueries = "inspector.debug"
)

func starterInspector(env *config.Env, panel *flint.Config, modules []flint.Module) ([]flint.Module, error) {
	mode := env.String("FLINT_SQL_INSPECTOR", disabledMode)
	if mode == disabledMode {
		return modules, nil
	}
	environment := env.String("APP_ENV", "production")
	local := environment == localEnvironment || environment == "development"
	cfg := inspector.Config{
		Enabled: true,
		Authorize: func(r *web.Request, _ inspector.Scope) inspector.Access {
			if !flint.Can(r, inspectPages) {
				return inspector.Access{}
			}
			if flint.Can(r, inspectQueries) {
				return inspector.Access{Max: inspector.Debug, ProductionDebug: true}
			}
			return inspector.Access{Max: inspector.Detailed}
		},
	}
	switch mode {
	case automaticMode:
		cfg.Development = local
		if local {
			cfg.Resources = map[string]inspector.Settings{
				productsResource: {Mode: inspector.Detailed, HideHeader: true},
				sellersResource:  {Mode: inspector.Basic, HideFooter: true},
			}
		}
	case "orders":
		cfg.Pages = map[string]inspector.Settings{
			"/demo-orders": {Mode: inspector.Debug, Slow: 50 * time.Millisecond},
		}
	default:
		return modules, errors.New("FLINT_SQL_INSPECTOR must be off, auto or orders")
	}
	panel.Inspector = inspector.New(cfg)
	if panel.Inspector == nil {
		return modules, nil
	}
	return append(modules, flint.Module{ID: "starter.inspector", Permissions: []string{inspectPages, inspectQueries}}), nil
}
