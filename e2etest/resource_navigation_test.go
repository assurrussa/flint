package e2etest_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func navigationResource(key string, placement resource.Navigation, access error) flint.Registration {
	def := connectionDefinition(key)
	def.Navigation = placement
	return flint.Model(def.WithOptions(flint.ModelOptions[connectionRecord]{
		Scope:     func(_ context.Context, q *model.Builder[connectionRecord]) *model.Builder[connectionRecord] { return q },
		Authorize: func(context.Context, resource.Operation, *connectionRecord) error { return access },
	}))
}

func TestResourceNavigation(t *testing.T) {
	const group = "host.catalog"
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			catalog := flint.Module{
				ID: group,
				Navigation: []flint.Navigation{{
					ID: group, Title: "Catalog", Group: true, Parent: flint.HomeDestination,
				}},
				Resources: []flint.Registration{
					navigationResource("sellers", resource.Navigation{Parent: group, Order: 20}, nil),
					navigationResource("products", resource.Navigation{Parent: group, Order: 10}, nil),
					navigationResource("photos", resource.Navigation{Parent: flint.ResourceDestination("products"), Hidden: true}, nil),
				},
			}
			cfg := flint.Config{Client: frontend, BasePath: "/panel", Authorize: authorizeStaff}
			panel := flint.New(cfg, flint.Sidebar(), flint.Breadcrumbs(), flint.Search(), flint.CRUD(), catalog)
			client := laraveltest.New(t, appearanceAppOptions(t, panel, "nav_"))
			execConnectionFixture(t, client.Context(), connectionRecordsDDL, "INSERT INTO connection_records VALUES (1, 'Desk', 1)")
			user := exampleUser("42")
			staff := client.ActingAs(&user)
			list := staff.Get("/panel/products").AssertOK().AssertInertia("Flint/Resources/Index").
				AssertProp("navigationGroups.0.id", group).AssertProp("navigation.1.parent", group).
				AssertProp("navigation.1.url", "/panel/products").AssertProp("navigation.2.url", "/panel/sellers").
				AssertProp("breadcrumbs.0.url", "/panel").AssertProp("breadcrumbs.1.title", "Catalog").
				AssertPropMissing("breadcrumbs.1.url").AssertProp("breadcrumbs.2.title", "products").
				AssertProp("activeUrl", "/panel/products").AssertPropMissing("resource.navigation").
				AssertPropMissing("resource.Navigation")
			for _, prop := range []string{"navigation", "searchItems"} {
				if items := list.Prop[[]flint.NavigationItem](prop); len(items) != 3 {
					t.Fatalf("expected only home and two visible resources in %s, got %+v", prop, items)
				}
			}
			staff.Get("/panel/photos").AssertOK().AssertInertia("Flint/Resources/Index").
				AssertProp("activeUrl", "/panel/products").AssertProp("breadcrumbs.3.title", "photos")
			for _, form := range []string{"/create", "/1/edit"} {
				staff.Get("/panel/photos"+form).AssertOK().AssertInertia("Flint/Resources/Form").
					AssertProp("activeUrl", "/panel/products").AssertProp("breadcrumbs.2.url", "/panel/products").
					AssertProp("breadcrumbs.3.url", "/panel/photos").AssertProp("resource.url", "/panel/photos")
			}
		})
	}
}

func TestResourceNavigationPolicies(t *testing.T) {
	t.Parallel()
	const group = "host.private"
	section := flint.Module{ID: group, Navigation: []flint.Navigation{{
		ID: group, Title: "Private", Group: true, Parent: flint.HomeDestination,
	}}}
	crud := flint.CRUD(
		navigationResource("private", resource.Navigation{Parent: group}, resource.ErrForbidden),
		navigationResource("reports", resource.Navigation{Parent: flint.ResourceDestination("private")}, nil),
		navigationResource("zebra", resource.Navigation{}, nil),
		navigationResource("alpha", resource.Navigation{}, nil),
	)
	panel := flint.New(panelConfig(), section, crud, flint.Breadcrumbs())
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "nav_"))
	execConnectionFixture(t, client.Context(), connectionRecordsDDL)
	client.Get("/admin/private").AssertStatus(http.StatusForbidden)
	client.Get("/admin/reports").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertPropMissing("navigationGroups").AssertProp("navigation.1.url", "/admin/reports").
		AssertPropMissing("navigation.1.parent").AssertProp("navigation.2.url", "/admin/zebra").
		AssertProp("navigation.2.parent", flint.HomeDestination).AssertProp("navigation.3.url", "/admin/alpha").
		AssertProp("breadcrumbs.2.title", "reports").AssertPropMissing("breadcrumbs.3")
}

func TestResourceNavigationRejectsInvalidParents(t *testing.T) {
	t.Parallel()
	for _, parent := range []string{"host.missing", flint.ResourceDestination("products")} {
		crud := flint.CRUD(navigationResource("products", resource.Navigation{Parent: parent}, nil))
		assertStartupError(t, flint.New(panelConfig(), crud), "unknown or circular parent")
	}
}
