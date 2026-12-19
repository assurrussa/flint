package main

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func support() flint.Module {
	return flint.Module{
		ID: "office.support",
		Routes: flint.Routes{
			flint.Get("/support", help).Renders(flint.InfoPage).
				Menu("support", "Support").Icon("document"),
		},
	}
}

func help(r *web.Request) *web.Response {
	return flint.Info(r, "", "Contact the service desk for access changes.")
}
