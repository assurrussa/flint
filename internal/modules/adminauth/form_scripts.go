package adminauth

import (
	"io/fs"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

func RegisterFormScripts(router *routing.Router, base string, scripts fs.FS) {
	const nativeScript = "csrf-native.js"
	sessionHistory, err := fs.ReadFile(scripts, "ui/src/native/session-history.js")
	if err != nil {
		panic(err) // The fixed files are checked by go:embed.
	}
	for _, file := range []string{nativeScript, "csrf-worker.js"} {
		body, err := fs.ReadFile(scripts, "ui/src/native/"+file)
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
