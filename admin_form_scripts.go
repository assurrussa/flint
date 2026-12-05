package flint

import (
	"embed"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

//go:embed ui/src/native/csrf-native.js ui/src/native/csrf-worker.js
var nativeFormScripts embed.FS

func registerAdminFormScripts(router *routing.Router) {
	for _, file := range []string{"csrf-native.js", "csrf-worker.js"} {
		body, err := nativeFormScripts.ReadFile("ui/src/native/" + file)
		if err != nil {
			panic(err) // The fixed files are checked by go:embed.
		}
		router.Get(panelPath+"/"+file, func(*web.Request) *web.Response {
			return web.Text(string(body)).WithHeader("Content-Type", "text/javascript; charset=utf-8").
				WithHeader("Cache-Control", "no-cache").WithHeader("X-Content-Type-Options", "nosniff")
		})
	}
}
