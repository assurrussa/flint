package main

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/resource"
)

func reports() flint.Module {
	return flint.Module{
		ID: "office.reports",
		Navigation: []flint.Navigation{
			flint.MenuGroup("reports", "Reports"),
		},
		Routes: flint.Prefix("/sales",
			flint.Get("/", sales).Name("office.sales").Renders(flint.InfoPage).
				Menu("sales", "Sales").Under("reports").Icon("document"),
			flint.Get("/today", today).Renders(flint.InfoPage).
				Child("sales", "sales.today", "Today"),
			flint.Get("/period", period).API(),
		).Policy(viewSales),
		Widgets: []flint.DashboardWidget{
			dashboard.Actions("shortcuts", "Quick links").Items(
				dashboard.Link("sales", "Sales"),
			),
		},
	}
}

func sales(r *web.Request) *web.Response {
	return flint.Info(r, "", "Sales reports are available to managers.")
}

func today(r *web.Request) *web.Response {
	return flint.Info(r, "", "Today's reporting period is open.")
}

func period(_ *web.Request) *web.Response {
	return web.JSON(map[string]string{"period": "today"})
}

func viewSales(r *web.Request) error {
	principal, ok := flint.PrincipalFrom(r)
	if !ok {
		return resource.ErrForbidden
	}
	return verifyManager(r.Context(), principal)
}
