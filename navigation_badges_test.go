package flint_test

import (
	"net/http"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func TestNavigationBadges(t *testing.T) {
	const reportID = "host.report"
	var seen []string
	decorations := flint.NavigationBadges(func(r *web.Request, id string) flint.NavigationBadge {
		seen = append(seen, id)
		if r.Header.Get("X-Report-Help") != "" && id == reportID {
			return flint.NavigationBadge{Tooltip: "Report help"}
		}
		if r.Header.Get("X-Report-Read") != "" {
			return flint.NavigationBadge{}
		}
		switch id {
		case flint.HomeDestination:
			return flint.NavigationBadge{Texts: map[string]string{"ru": "Новое"}}
		case reportID:
			return flint.NavigationBadge{Icon: "document", Count: 14, Tone: "primary"}
		}
		return flint.NavigationBadge{}
	})
	denied, reports := protectedNavigation()
	panel := flint.New(panelConfig(), flint.Sidebar(), denied, reports, decorations)
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
	page := client.Get("/admin/report/details").AssertOK().AssertInertia("Host/Report")
	if !slices.Equal(seen, []string{flint.HomeDestination, reportID}) {
		t.Fatalf("resolver should see only authorized sidebar destinations, got %v", seen)
	}
	const prop = "navigationBadges"
	badges := page.Prop[map[string]flint.NavigationBadge](prop)
	if len(badges) != 2 || badges[reportID].Count != 14 || badges[reportID].Icon != "document" ||
		badges[flint.HomeDestination].Texts["ru"] != "Новое" {
		t.Fatalf("unexpected navigation badges: %+v", badges)
	}
	help := client.WithHeader("X-Report-Help", "1").Get("/admin/report/details").AssertOK()
	if got := help.Prop[map[string]flint.NavigationBadge](prop)[reportID]; got.Tooltip != "Report help" || got.Count != 0 {
		t.Fatalf("expected a tooltip without any visual badge, got %+v", got)
	}
	version := client.WithHeader("X-Inertia", "true").Get("/admin").
		AssertStatus(http.StatusConflict).Header.Get("X-Inertia-Version")
	partial := client.WithHeader("X-Report-Read", "1").
		WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
		WithHeader("X-Inertia-Partial-Component", "Host/Report").
		WithHeader("X-Inertia-Partial-Data", prop).
		Get("/admin/report/details").AssertOK().AssertInertia("Host/Report")
	if current := partial.Prop[map[string]flint.NavigationBadge](prop); current == nil || len(current) != 0 {
		t.Fatalf("a partial reload must clear previous badges, got %+v", current)
	}
}
