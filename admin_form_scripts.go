package flint

import (
	"embed"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

//go:embed ui/src/native/csrf-native.js ui/src/native/csrf-worker.js ui/src/native/session-history.js
var nativeFormScripts embed.FS

func registerAdminFormScripts(router *routing.Router, base string) {
	const nativeScript = "csrf-native.js"
	sessionHistory, err := nativeFormScripts.ReadFile("ui/src/native/session-history.js")
	if err != nil {
		panic(err) // The fixed files are checked by go:embed.
	}
	for _, file := range []string{nativeScript, "csrf-worker.js"} {
		body, err := nativeFormScripts.ReadFile("ui/src/native/" + file)
		if err != nil {
			panic(err) // The fixed files are checked by go:embed.
		}
		script := string(body)
		if file == nativeScript {
			// Run the session boundary check synchronously before Inertia boots.
			script = "(() => {\n" + string(sessionHistory) + "\n" + script + "\n})();\n"
		}
		router.Get(panelweb.URL(base, "/"+file), func(*web.Request) *web.Response {
			return web.Text(script).WithHeader("Content-Type", "text/javascript; charset=utf-8").
				WithHeader("Cache-Control", "no-cache").WithHeader("X-Content-Type-Options", "nosniff")
		})
	}
}
