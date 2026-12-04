package main_test

import (
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestStarterLoginFavicon(t *testing.T) {
	for _, frontend := range []string{"react", "vue"} {
		t.Run(frontend, func(t *testing.T) {
			options := bootstrap.Options(config.NewEnv(map[string]string{
				"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_ENV": "testing",
				"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory", "FLINT_CLIENT": frontend,
			}))
			client := laraveltest.New(t, options)
			client.Get("/login").AssertOK().AssertSee(`href="/favicon.ico"`)
			icon := client.Get("/favicon.ico").AssertOK().
				AssertHeader("Content-Type", "image/x-icon").AssertHeaderMissing("Set-Cookie")
			if !strings.HasPrefix(icon.Body, "\x00\x00\x01\x00") {
				t.Fatal("favicon response does not contain an ICO file")
			}
		})
	}
}
