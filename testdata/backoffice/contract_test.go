package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"example.test/backoffice"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	flintreact "github.com/assurrussa/flint-assets/react"
	flintvue "github.com/assurrussa/flint-assets/vue"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

type account string

func (a account) AuthIdentifier() string  { return string(a) }
func (account) AuthPassword() string      { return "" }
func (account) AuthRememberToken() string { return "" }

// scripts/test-backoffice.sh compiles this test twice in each host. The second
// executable receives only the database left behind by the first.
func TestUpgrade(t *testing.T) {
	stage := os.Getenv("BACKOFFICE_STAGE")
	if stage != "install" && stage != "upgrade" {
		t.Fatal("run scripts/test-backoffice.sh")
	}
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			if stage == "install" {
				exercise(t, client, defaultBase, true, true)
				return
			}
			for _, base := range []string{"/", "/office", "/ops"} {
				t.Run("at"+base, func(t *testing.T) { exercise(t, client, base, false, true) })
			}
			if hasField {
				t.Run("without-local-fields", func(t *testing.T) { exercise(t, client, defaultBase, false, false) })
				t.Run("restored-local-fields", func(t *testing.T) { exercise(t, client, defaultBase, false, true) })
			}
			for name, outage := range map[string]error{
				"owner-directory-down":    errors.New("directory unavailable"),
				"owner-check-unavailable": errors.Join(access.ErrDenied, access.ErrUnavailable),
			} {
				t.Run(name, func(t *testing.T) {
					// The owner is also a stored member. A directory failure must never
					// fall through to the ordinary membership check.
					panel := flint.New(flint.Config{Client: client, ClientFS: clientFS(client)}, backoffice.Staff(func(context.Context, flint.Principal) error { return outage }))
					opts := laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel}}
					app := openPanel(t, opts, panel, client, false)
					owner := flint.WithPrincipal(app.Context(), flint.Principal{Namespace: "laravel", Subject: ownerID})
					if _, err := panel.Access().Read(owner); !errors.Is(err, outage) {
						t.Fatalf("owner lookup error = %v", err)
					}
				})
			}
		})
	}
}

func openPanel(t *testing.T, opts laravel.Options, panel *flint.Panel, client flint.Client, fresh bool) *laraveltest.Client {
	t.Helper()
	app := laraveltest.New(t, opts, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + string(client) + ".sqlite", "SESSION_DRIVER": "memory",
	}))
	app.Command("migrate --force").AssertSuccessful()
	if fresh {
		app.Command("flint:admin:access:bootstrap laravel " + readerID).AssertFailed()
		app.Command("flint:admin:access:bootstrap laravel " + ownerID).AssertSuccessful()
	}
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	return app
}

func clientFS(client flint.Client) fs.FS {
	if client == flint.Vue {
		return flintvue.FS()
	}
	return flintreact.FS()
}

func exercise(t *testing.T, client flint.Client, base string, fresh, local bool) {
	opts, panel := application(base, client, local)
	app := openPanel(t, opts, panel, client, fresh)
	checkAccess(t, panel, app.Context(), fresh)

	path := strings.TrimRight(base, "/")
	items := path + "/items"
	if panel.URL("/items") != items {
		t.Fatalf("items URL: %s", panel.URL("/items"))
	}
	app = app.WithoutRedirects()
	app.Get(sitePath).AssertOK().AssertSee("Site " + sitePath)
	app.Get(loginPath).AssertOK().AssertSee("Login " + loginPath)
	app.Get(items).AssertRedirect(loginPath)
	outsider, reader, owner := account("999"), account(readerID), account(ownerID)
	app.ActingAs(&outsider).Get(items).AssertStatus(403)
	viewer := app.ActingAs(&reader)
	staff := app.ActingAs(&owner)
	if fresh {
		saveLayout(viewer, path, "spacious")
		saveLayout(staff, path, "compact")
		staff.PostJSON(path+"/locale", map[string]string{"locale": "ru"}).AssertOK()
		staff.Get(path + "/guide").AssertStatus(404)
	}
	viewer.Get(items).AssertOK().AssertProp("locale", "en").
		AssertProp("workspace.entries.grid:items.value.layout.density", "spacious")
	viewer.Get(items + "/1/edit").AssertStatus(403)
	viewer.PatchJSON(items+"/1", update("Blocked")).AssertStatus(403)
	if !fresh {
		viewer.Get(path+"/guide").AssertOK().AssertProp("info.title", "Guide")
	}
	checkItems(t, staff, base, fresh, local)
}

func saveLayout(app *laraveltest.Client, path, density string) {
	app.PostJSON(path+"/settings/workspace", map[string]any{
		"key": "grid:items", "revision": "0", "value": map[string]any{"layout": map[string]string{"density": density}},
	}).AssertOK()
}

func checkItems(t *testing.T, app *laraveltest.Client, base string, fresh, local bool) {
	path := strings.TrimRight(base, "/")
	items := path + "/items"
	list := app.Get(items).AssertOK().AssertProp("total", 1).AssertProp("activeUrl", items).
		AssertProp("workspace.entries.grid:items.value.layout.density", "compact").
		AssertProp("locale", "ru").AssertProp("homeUrl", sitePath)
	if hasField && local {
		list.AssertProp("rows.0.values.warehouse", "8")
	} else {
		list.AssertPropMissing("rows.0.values.warehouse")
	}
	for _, prop := range []string{"navigation", "searchItems"} {
		urls := list.Prop[[]flint.NavigationItem](prop)
		links := []string{items, path + "/settings"}
		if !fresh {
			links = append(links, path+"/guide")
		}
		for _, url := range links {
			if !slices.ContainsFunc(urls, func(link flint.NavigationItem) bool { return link.URL == url }) {
				t.Errorf("%s lacks %s: %v", prop, url, urls)
			}
		}
	}
	app.Get(path + "/settings").AssertRedirect(path + "/settings/interface")
	app.Get(path+"/settings/interface").AssertOK().AssertProp("panelBasePath", base)
	if !fresh {
		app.Get(path+"/guide").AssertOK().AssertInertia("Flint/Info").
			AssertProp("info.title", "Справка").AssertProp("info.back.url", base)
		app.Get(items+"?filter.search=missing").AssertOK().AssertProp("total", 0)
		app.Get(items+"?filter.search="+itemName).AssertOK().AssertProp("total", 1)
	}
	if !canEdit {
		list.AssertProp("rows.0.values.name", itemName).AssertPropMissing("rows.0.editUrl")
		app.Get(items + "/1/edit").AssertStatus(403)
		app.PatchJSON(items+"/1", update("Blocked")).AssertStatus(403)
		return
	}
	app.Get(items + "/2/edit").AssertStatus(404)
	list.AssertProp("rows.0.editUrl", items+"/1/edit")
	edit := app.Get(items+"/1/edit?page=2").AssertOK().AssertProp("backUrl", items+"?page=2").
		AssertProp("breadcrumbs.1.url", items).AssertProp("submitUrl", items+"/1")
	if fresh {
		list.AssertProp("rows.0.values.name", itemName)
		edit.AssertProp("record.revision", initialRevision)
		app.PatchJSON(items+"/1", update("Desk plus")).AssertOK()
	}
	app.PatchJSON(items+"/1", update("Stale")).AssertStatus(409)
	app.Get(items+"/1/edit").AssertOK().AssertProp("record.values.name", "Desk plus").AssertProp("record.revision", "2")
}

func update(name string) map[string]any {
	return map[string]any{"revision": initialRevision, "values": map[string]string{"name": name}}
}

func checkAccess(t *testing.T, panel *flint.Panel, ctx context.Context, fresh bool) {
	t.Helper()
	editor := flint.Principal{Namespace: "laravel", Subject: ownerID}
	reader := flint.Principal{Namespace: "laravel", Subject: readerID}
	owner := flint.WithPrincipal(ctx, editor)
	roles := []access.Role{
		{ID: "editor", Name: "Editor", Permissions: []string{flint.ResourcePermission("items", resource.List), flint.ResourcePermission("items", resource.Update), access.AppearanceUpdate}},
		{ID: "reader", Name: "Reader", Permissions: []string{flint.ResourcePermission("items", resource.List)}},
	}
	assignments := []access.Assignment{{Principal: editor, RoleID: "editor"}, {Principal: reader, RoleID: "reader"}}
	state, err := panel.Access().Read(owner)
	if err != nil {
		t.Fatal(err)
	}
	if fresh {
		gen, err := panel.Access().Change(owner, access.Change{ExpectedGeneration: state.Generation, Operation: access.AddMember, Principal: reader})
		if err != nil {
			t.Fatal(err)
		}
		for i, role := range roles {
			gen, err = panel.Access().CreateRole(owner, gen, role)
			if err != nil {
				t.Fatal(err)
			}
			gen, err = panel.Access().AssignRole(owner, gen, assignments[i])
			if err != nil {
				t.Fatal(err)
			}
		}
		waitAccess(t, panel, gen)
	} else {
		for _, assignment := range assignments {
			if !slices.Contains(state.Assignments, assignment) {
				t.Fatalf("lost assignment: %v", assignment)
			}
		}
	}
	project, err := panel.Appearance().Read(owner)
	if err != nil {
		t.Fatal(err)
	}
	if fresh {
		project.Palette = "graphite"
		saved, err := panel.Appearance().Save(owner, project)
		if err != nil || !saved.Changed {
			t.Fatalf("saving palette: %v, %v", saved, err)
		}
	} else if project.Palette != "graphite" {
		t.Fatalf("lost palette: %s", project.Palette)
	}
}

func waitAccess(t *testing.T, panel *flint.Panel, generation uint64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for change := range panel.Access().WatchChanges(ctx) {
		if change.Generation >= generation {
			return
		}
	}
	t.Fatalf("access generation %d not applied: %+v", generation, panel.Access().Status())
}
