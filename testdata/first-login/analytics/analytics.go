package main

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func analyticsPage(canView func(*web.Request) error) flint.Module {
	return flint.Page(flint.PageOptions{
		ID: "analytics", Path: "/analytics",
		Title: "Analytics", Component: "Analytics", Authorize: canView,
		Load: func(r *web.Request) (any, error) {
			return map[string]any{
				"daily":      visits(r),
				"metricsUrl": flint.PanelURL(r, "/analytics/metrics"),
			}, nil
		},
		API: []flint.Route{{
			Method: http.MethodGet, Path: "/analytics/metrics",
			Handler: func(r *web.Request) *web.Response {
				return web.JSON(visits(r))
			},
		}},
	})
}

func visits(_ *web.Request) []int {
	return []int{42, 56, 39}
}
