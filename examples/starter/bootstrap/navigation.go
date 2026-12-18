package bootstrap

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
)

func demoNavigation(independent bool) flint.Module {
	return flint.NavigationBadges(func(r *web.Request, id string) flint.NavigationBadge {
		switch id {
		case flint.ResourceDestination("demo-products"):
			badge := flint.NavigationBadge{Icon: "package", Tone: "primary"}
			// Only the host's read-only catalog grants every viewer the
			// same active rows. Independent installations use role scopes.
			if !independent {
				query := (models.DemoProduct{}).Active(model.Query[models.DemoProduct]())
				if count, err := query.Count(r.Context()); err == nil {
					badge.Count = count
				}
			}
			return badge
		case flint.ResourceDestination("demo-sellers"), flint.ResourceDestination("demo-stores"):
			return flint.NavigationBadge{Icon: "store"}
		case "posts", flint.ResourceDestination(demoMessageKey), flint.ResourceDestination(demoOrdersKey),
			flint.ResourceDestination(demoCollectionsKey):
			return flint.NavigationBadge{Icon: "document"}
		case flint.ResourceDestination(demoAttachmentKey):
			return flint.NavigationBadge{
				Icon: "folder", Text: "New", Texts: map[string]string{"ru": "Новое"}, Tone: "success",
			}
		default:
			return flint.NavigationBadge{}
		}
	})
}
