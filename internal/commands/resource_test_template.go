package commands

import "text/template"

var resourceTestTemplate = template.Must(template.New("resource-test").Parse(`package {{.Package}}

import (
	"context"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

// Keep this user outside the authorized group when you add your staff policy.
func Test{{.FuncName}}DeniesUnassignedStaff(t *testing.T) {
	manifest := ` + "`" + `{"client":"react","contract":9,"pages":[` + "`" + ` +
		` + "`" + `"Flint/Root","Flint/Error","Flint/Resources/Index","Flint/Resources/Form"]}` + "`" + `
	assets := fstest.MapFS{
		"flint-manifest.json": &fstest.MapFile{Data: []byte(manifest)},
		"app.js":              &fstest.MapFile{Data: []byte("export {}\n")},
		"style.css":           &fstest.MapFile{Data: []byte("/* test */\n")},
	}
	panel := flint.New(flint.Config{
		ClientFS: assets,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "unassigned"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD({{.FuncName}}()))
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "QUEUE_CONNECTION": "sync",
	}))
	app.Get("/admin/{{.ResourceKey}}").AssertForbidden()
	app.PostJSON("/admin/{{.ResourceKey}}", map[string]any{"values": map[string]string{}}).AssertForbidden()
}
`))
