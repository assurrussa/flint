package commands

import "text/template"

var resourceTestTemplate = template.Must(template.New("resource-test").Parse(`package {{.Package}}

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

// Keep this user outside the authorized group when you add your staff policy.
func Test{{.FuncName}}DeniesUnassignedStaff(t *testing.T) {
	panel := flint.New(flint.Config{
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
