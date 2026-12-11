// Package reports demonstrates a Laravel cache driver and a Flint page
// that can be installed independently in an existing host.
package reports

import (
	"context"
	"net/http"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

// Cache registers a process-local store that Laravel can select with CACHE_STORE=reports.
type Cache struct{}

func (Cache) Register(app *laravel.Registrar) error {
	app.CacheStore("reports", cache.NewMemoryStore())
	return nil
}

const summaryKey = "reports:shared-summary"

// Module shows a report shared by all admitted staff. Load must return the same
// information for every viewer because the result is cached under one key.
func Module(load func(context.Context) (string, error)) flint.Module {
	const id = "host.reports"
	summary := func(r *web.Request) *web.Response {
		body, err := cache.Remember(r, summaryKey, time.Minute, load)
		if err != nil {
			return web.Fail(err)
		}
		return flint.Info(r, "Reports", body)
	}
	route := flint.Route{Method: http.MethodGet, Path: "/reports", Page: flint.InfoPage, Handler: summary}
	return flint.Module{
		ID:     id,
		Routes: []flint.Route{route.WithNavigation(flint.Navigation{ID: id, Title: "Reports"})},
	}
}
