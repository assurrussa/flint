// This local-only sign-in belongs to the sample, not the Flint package.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"html"
	"net"
	"net/http"
	"os"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

const previewSessionKey = "minimal.preview.operator"

func previewEnv() *config.Env {
	port := os.Getenv("FLINT_MINIMAL_PORT")
	if port == "" {
		port = "8000"
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key) // crypto/rand always fills the buffer or terminates the process.
	return config.NewEnv(map[string]string{
		"APP_ENV":        "local",
		"APP_NAME":       "Flint minimal",
		"APP_URL":        "http://127.0.0.1:" + port,
		"APP_KEY":        "base64:" + base64.StdEncoding.EncodeToString(key),
		"SERVER_HOST":    "127.0.0.1",
		"SERVER_PORT":    port,
		"SESSION_DRIVER": "memory",
		"LOG_CHANNEL":    "stderr",
	})
}

func loopbackOnly(m *laravel.Middleware, cfg *config.Config) {
	expectedHost := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Server.Port))
	m.Global.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || peer != "127.0.0.1" || r.Host != expectedHost {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	}))
}

func previewSignIn(router *routing.Router, password, panelHome string) {
	expected := sha256.Sum256([]byte(password))
	router.Get("/login", func(r *web.Request) *web.Response {
		return web.HTML(`<!doctype html><html lang="en"><title>Preview sign-in</title>
<h1>Local preview sign-in</h1><form action="/login" method="post">
<input type="hidden" name="_token" value="`+html.EscapeString(r.Session().Token())+`">
<label>Preview password <input type="password" name="password" required autofocus></label>
<button>Sign in</button></form>`).WithHeader("Cache-Control", "no-store")
	})
	router.Post("/login", func(r *web.Request) *web.Response {
		candidate := sha256.Sum256([]byte(r.FormValue("password")))
		if subtle.ConstantTimeCompare(candidate[:], expected[:]) != 1 {
			return web.Abort(http.StatusForbidden)
		}
		r.Session().Regenerate()
		r.Session().Put(previewSessionKey, true)
		return web.Redirect(panelHome).WithStatus(http.StatusSeeOther)
	})
}

func previewPrincipal(r *web.Request) (flint.Principal, bool, error) {
	admitted, _ := r.Session().Value[bool](previewSessionKey)
	return flint.Principal{Namespace: "preview", Subject: "operator"}, admitted, nil
}
