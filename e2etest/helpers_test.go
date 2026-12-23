package e2etest_test

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

// Product is a sample host model reused across full-stack E2E tests.
type Product struct {
	ID        int64
	Name      string
	Price     int64
	Active    bool
	Revision  int64
	DeletedAt *time.Time
}

type exampleUser string

func (u exampleUser) AuthIdentifier() string  { return string(u) }
func (exampleUser) AuthPassword() string      { return "" }
func (exampleUser) AuthRememberToken() string { return "" }

type abilityUser struct {
	ID      string
	CanView bool
	CanEdit bool
	Hidden  bool
}

func (u abilityUser) AuthIdentifier() string  { return u.ID }
func (abilityUser) AuthPassword() string      { return "" }
func (abilityUser) AuthRememberToken() string { return "" }

type abilityRecord struct {
	ID       int64
	Title    string
	Secret   bool
	Revision int64
}

func authorizeStaff(_ context.Context, actor flint.Principal) error {
	if actor.Namespace == "laravel" && actor.Subject == "42" {
		return nil
	}
	return resource.ErrForbidden
}

func protectedNavigation() (menu, report flint.Module) {
	denied := func(*web.Request) error { return resource.ErrForbidden }
	menu = flint.Module{
		ID: "host.private", Pages: []string{"Host/Private"},
		Routes: []flint.Route{{
			Method: http.MethodGet, Path: "/private", Page: "Host/Private",
			Destination: "host.private", Authorize: denied,
		}},
		Navigation: []flint.Navigation{{ID: "host.private", Path: "/private", Title: "Private", Parent: "flint.home"}},
	}
	report = flint.Module{
		ID: "host.report", Pages: []string{"Host/Report"},
		Routes: []flint.Route{
			{Method: http.MethodGet, Path: "/report", Page: "Host/Report", Destination: "host.report"},
			{Method: http.MethodGet, Path: "/report/details", Page: "Host/Report", Destination: "host.report.details"},
		},
		Navigation: []flint.Navigation{
			{ID: "host.report", Path: "/report", Title: "Report", Parent: "host.private"},
			{ID: "host.report.details", Title: "Details", Parent: "host.report", Hidden: true},
		},
	}

	return menu, report
}

func testRoute(*web.Request) *web.Response { return web.HTML("") }

func assertStartupError(t *testing.T, panel *flint.Panel, want string) {
	t.Helper()
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}), Packages: []laravel.Package{panel},
	})
	if app != nil {
		t.Cleanup(func() { _ = app.Close() })
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("startup returned %v, want error containing %q", err, want)
	}
}

func panelConfig() flint.Config {
	return flint.Config{
		ClientFS: testClient(9),
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "test", Subject: "operator"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
}

func testClient(contract int) fs.FS {
	manifest := fmt.Sprintf(`{
		"client": "react", "contract": %d, "components": [],
		"pages": ["Flint/Root", "Flint/Error", "Flint/Dashboard", "Flint/Resources/Index", "Flint/Resources/Form",
			"Flint/Settings/Appearance", "Flint/Settings/Index", "Flint/Settings/Profile",
			"Host/Dashboard", "Host/Private", "Host/Report"],
		"slots": ["flint.breadcrumbs", "flint.inbox", "flint.operations", "flint.search", "flint.sidebar",
			"flint.theme", "flint.locale", "flint.profile", "flint.settings.appearance", "flint.settings.locale",
			"flint.settings.theme", "host.first", "host.last"]
	}`, contract)

	return fstest.MapFS{
		"app.js":              {Data: []byte("// stub\n")},
		"style.css":           {Data: []byte("/* stub */\n")},
		"flint-manifest.json": {Data: []byte(manifest)},
	}
}
